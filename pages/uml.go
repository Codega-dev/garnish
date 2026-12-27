package pages

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/dslimport"
	"example.com/garnish/app/server/schemaadmin"
	"github.com/ricochet2200/ariadne/layered"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/uml"
)

// schemaImport carries the result of an async schema fetch: the canonical DSL
// text (the source of truth we push back) plus the tables/refs parsed from it
// for the diagram view. doc tags which document the import was started for so
// pollImport can discard stale results when SetDocument was called again before
// the goroutine finished.
type schemaImport struct {
	dsl       string              // the merged draft (server base + local delta)
	base      string              // server base text, for the unchanged-import skip
	delta     map[string]dslBlock // local delta blocks read from disk, for the same skip
	baseNames map[string]bool     // table names from the server base
	added     []string            // local delta tables overlaid (not on the server)
	overlaid  int                 // local delta blocks read from disk, valid or not
	unknown   []string            // server blocks whose kind this build can't parse; see driftReason
	tables    []models.Table
	refs      []models.Reference
	err       error
	doc       *models.Document
	// alterable lists the fragment names the caller may alter, fetched
	// off the UI thread for the first-open default; fragmentsFetched
	// distinguishes "fetched, none alterable" from "never fetched".
	alterable        []string
	fragmentsFetched bool
}

// fragmentLister, when set, supplies the alterable-fragment listing for
// the first-open default. Tests set it to avoid a live server; nil means
// listAlterableFragments asks the configured server.
var fragmentLister func(ctx context.Context) ([]string, error)

// listAlterableFragments returns the names of the fragments the signed-in
// user may alter (schemaadmin.Client.Fragments' CanAlter), from the app
// settings server URL and token, the same way
// Designer.schemaFragments gets its listing. Any failure (offline, no
// token, error) reports an error and the caller uses the empty set.
func listAlterableFragments(ctx context.Context) ([]string, error) {
	if fragmentLister != nil {
		return fragmentLister(ctx)
	}
	cfg := appsettings.Load()
	if strings.TrimSpace(cfg.DataToken()) == "" {
		return nil, fmt.Errorf("no data token")
	}
	client, err := schemaadmin.New(cfg.ServerURL, cfg.DataToken())
	if err != nil {
		return nil, err
	}
	frags, err := client.Fragments(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range frags {
		if f.CanAlter {
			out = append(out, f.Name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Uml is the root of pages/uml.glimmer.go and owns the UMLBinder that
// connects the diagram widget to the active project document.
//
// **invariant:** binder is non-nil after Wire is called and the uml-canvas
// widget exists in the page's subtree.
// **invariant:** doc tracks the active document — Wire and SetDocument
// keep it current so Preview/Apply emit the live schema.
// **invariant:** the diagram displays the schema the omni server is currently
// serving — importServerSchema (re)seeds it from GET /schema/dsl on Wire and
// every SetDocument, so what's drawn is the server's source of truth.
// **invariant:** draftDSL is the canonical DSL text the page edits and pushes:
// the server's live schema (base) overlaid with the local schema/*.dsl delta
// (unapplied WIP tables). Preview/Apply push THIS text with the user's diagram
// edits patched in, so an unedited draft round-trips and plans to exactly the
// delta (new tables to create), never a re-emit of the whole diagram.
// **invariant:** an unedited import round-trips byte-for-byte — desiredDSL()
// over a freshly imported document equals draftDSL. pollImport checks this and
// sets driftReason (which disables Preview/Apply) when it doesn't hold, because
// a draft the splitter can't reproduce is a draft that plans destructive drops
// for whatever it failed to understand.
// **invariant:** pendingImport, when non-nil, is the channel of the MOST RECENT
// fetch. Each fetch owns a private buffered(1) channel it captures by value, so
// a superseded fetch completes into its own abandoned channel — it can neither
// block nor deliver its stale result into a later fetch's slot.
// **invariant:** lastDoc/lastBase/lastDelta describe the last completed import.
// A re-import for the same document whose base and delta are unchanged, with
// no schema edits since (see schemaEdited), is a no-op — re-seeding would
// rebuild every card and invalidate every edge route for an identical diagram.
// Tab revisits and Apply poll-backs land here.
// **invariant:** deferEdges, when true, hides the diagram's edges until the
// next Update so the first paint after a (re)seed draws nodes immediately and
// pays the edge-route build a frame later.
// **invariant:** groups is derived fresh on every successful import and the
// chip row mirrors it; shownGroups/shownTables hold what the user shows
// (persisted in doc.ShownGroups/ShownTables, pruned on import) and the
// diagram shows exactly the union of shown groups' tables and shown
// tables. onSave persists filter toggles.
type Uml struct {
	*core.BaseWidget
	binder        *UMLBinder
	doc           *models.Document
	draftDSL      string                    // server base + local delta; what Preview/Apply push
	baseline      map[string]schemaBaseline // per-table import-time shape; detects user edits
	baseNames     map[string]bool           // table names that came from the server base (vs local delta)
	pendingImport chan schemaImport         // the in-flight fetch's channel; see the invariant above
	pendingUI     chan func()               // UI work marshalled back from schema-op goroutines, run in Update
	lastDoc       *models.Document          // document of the last completed import
	lastBase      string                    // server base text of the last completed import
	lastDelta     map[string]dslBlock       // local delta blocks of the last completed import
	schemaEdited  bool                      // a diagram mutation changed schema (not just positions) since import
	deferEdges    bool                      // hide edges until next Update; see the invariant above
	groups        []tableGroup              // filter groups derived on import; chip row mirrors these
	shownGroups   map[string]bool           // shown group IDs; persisted in doc.ShownGroups
	shownTables   map[string]bool           // individually shown table NodeIDs; persisted in doc.ShownTables
	emptyState    *inputs.Label             // "nothing shown" overlay label; see refreshEmptyState
	groupRow      *inputs.Container         // the uml-groups row Build declares; rebuildGroupChips stamps it
	onSave        func()                    // project save for filter toggles; set by Wire
	arrangeTimer  *time.Timer               // pending debounced visible reflow; see requestFilteredArrange
	saveTimer     *time.Timer               // pending debounced filter save; see requestFilterSave

	// driftReason is non-empty when the imported draft did not survive a
	// desiredDSL round-trip. Preview/Apply refuse while it is set: pushing a
	// draft we can't reproduce would ask the server to drop every construct the
	// splitter silently dropped.
	driftReason string

	// pendingFit defers framing the diagram to a frame where the canvas has a
	// measured size. Laying out doesn't need bounds but ZoomToFit does, and an
	// import that resolves while the page is hidden would otherwise spread the
	// tables across a world the camera never pans to — on screen that reads as
	// an empty diagram.
	pendingFit bool

	// autoArranged records which documents have already had the one-time
	// on-load auto-arrange applied, so switching canvas tabs arranges each new
	// diagram once while re-imports (Apply, polling) never re-stomp a layout
	// the user has since adjusted. Keyed by document pointer.
	autoArranged map[*models.Document]bool

	schemaApplied core.Publisher[struct{}]

	umlDialogOnConfirm func() // confirm callback held between confirmDialog and the ok click
}

// SubscribeSchemaApplied registers fn to run after the server schema changed
// under a successful Apply. Listeners hold schema-derived caches (the
// data-binding pickers) that nothing else would invalidate.
func (u *Uml) SubscribeSchemaApplied(fn func()) func() {
	return u.schemaApplied.Subscribe(func(struct{}) { fn() })
}

// NewUml builds the UML page layout.
func NewUml() *Uml {
	u := &Uml{
		BaseWidget:   core.NewBaseWidget("uml"),
		pendingUI:    make(chan func(), 16),
		autoArranged: map[*models.Document]bool{},
	}
	u.Build()
	u.padToolbar()
	u.buildGroupRow()
	u.wireSchemaButtons()
	u.wireAutoArrange()
	// The page only ticks (and so only drains a completed fetch) while its rail
	// tab is selected — StackedWidget.Children exposes just the active page.
	// Re-importing on appear makes selecting the tab a refresh, and heals a
	// fetch whose result was discarded as stale while the page was hidden.
	// StackedWidget lays the incoming page out before firing this, so the
	// canvas already has bounds here and a deferred arrange can run at once.
	u.OnAppear = func() { u.importServerSchema() }
	return u
}

// padToolbar insets the toolbar buttons by the same 16px margin
// the diagram FAB uses, so the Preview / Apply / Auto-arrange row
// reads as visually aligned with the floating action button at the
// canvas's bottom-right corner. Done post-Build because the
// uml.glimmer.go designer file owns the widget tree but not its
// layout-engine knobs; setting InnerPadding here survives a
// designer round-trip.
func (u *Uml) padToolbar() {
	tb := core.FindByID(u, "uml-toolbar")
	if tb == nil {
		return
	}
	base, ok := tb.(*core.BaseWidget)
	if !ok {
		return
	}
	hl, ok := base.LayoutEngine().(*layout.HorizontalLayout)
	if !ok {
		return
	}
	pad := theme.Active().Tokens.Space(3)
	hl.InnerPadding = render.Box{Left: pad, Top: pad, Right: pad, Bottom: pad}
}

// Wire attaches a UMLBinder to the diagram widget inside this page.
// doc is the initially-active project document; saveCmd is called whenever the
// diagram mutates (mirroring how SignalConnector triggers file.save).
func (u *Uml) Wire(doc *models.Document, saveCmd func()) {
	u.doc = doc
	u.onSave = saveCmd
	u.shownGroups = map[string]bool{}
	u.shownTables = map[string]bool{}
	if doc != nil {
		u.shownGroups = idSet(doc.ShownGroups)
		u.shownTables = idSet(doc.ShownTables)
	}
	// Bind before fetching. A fetch that resolved with no binder installed would
	// write tables into the model that nothing ever draws — a blank page with a
	// fully-populated document behind it.
	d, _ := core.FindByID(u, "uml-canvas").(*uml.Diagram)
	if d == nil {
		u.setDSLStatus("The diagram canvas is missing — the UML page cannot draw a schema.")
		return
	}
	// On every diagram mutation: persist the local delta files (so ticket/WIP
	// edits survive across sessions) AND run the normal project save.
	u.binder = NewUMLBinder(d, doc, func() { u.persistDelta(); saveCmd() }, u.confirmDelete)
	u.binder.diagram.Graph().SubscribeNodeActivated(func(id string) { u.showTable(id) })
	u.binder.diagram.Graph().WaypointsEditable = true // Alt+click adds, drag moves, double-click deletes
	u.wireNodePins()
	u.importServerSchema()
}

// SetDocument updates the binder when the active canvas tab changes. The binder
// is seeded immediately from the doc's existing tables, then importServerSchema
// re-seeds it asynchronously once the DSL fetch completes.
//
// doc is nil when the last canvas tab closes (Designer publishes an empty
// ActiveDocEvent); the page clears rather than importing into nothing.
func (u *Uml) SetDocument(doc *models.Document) {
	u.doc = doc
	if u.binder != nil {
		u.binder.SetDocument(doc)
	}
	if doc == nil {
		u.draftDSL, u.baseline, u.baseNames = "", nil, nil
		u.driftReason, u.pendingFit = "", false
		u.lastDoc, u.lastBase, u.lastDelta = nil, "", nil
		u.schemaEdited, u.deferEdges = false, false
		u.groups, u.shownGroups, u.shownTables = nil, map[string]bool{}, map[string]bool{}
		u.refreshEmptyState()
		u.rebuildGroupChips()
		if u.binder != nil {
			u.binder.diagram.Graph().EdgesVisible = true
			u.binder.diagram.SetPanel(nil)
		}
		u.setDSLStatus("No canvas open — open or create a page to edit its schema.")
		return
	}
	u.shownGroups = idSet(doc.ShownGroups)
	u.shownTables = idSet(doc.ShownTables)
	u.groups = nil
	u.refreshEmptyState()
	u.rebuildGroupChips()
	if u.binder != nil {
		u.binder.diagram.SetPanel(nil)
	}
	u.importServerSchema()
}

// importServerSchema starts a background fetch of the schema the omni server is
// currently serving (GET /schema/dsl — the source of truth). The result is
// applied by pollImport on the next frame after the fetch completes. A no-op
// when no document is active.
func (u *Uml) importServerSchema() {
	if u.doc == nil {
		u.setDSLStatus("No canvas open — open or create a page to edit its schema.")
		return
	}
	cfg := appsettings.Load()
	omniClient, err := schemaadmin.New(cfg.ServerURL, cfg.DataToken())
	if err != nil {
		u.setDSLStatus("Schema import failed: invalid server URL: " + err.Error())
		return
	}
	// While the fetch is in flight the diagram shows whatever it had — on a
	// first visit that is nothing, with no status to explain the blank. Say
	// so when there is nothing drawn yet; pollImport replaces this on landing.
	if u.binder == nil || len(u.binder.diagram.Graph().Nodes()) == 0 {
		u.setDSLStatus("Loading schema…")
	}
	// A channel per fetch, captured by the goroutine. Sending through the field
	// instead would let two in-flight fetches contend for one slot: the loser
	// blocks forever and its result lands in a channel pollImport has already
	// dropped. See the pendingImport invariant.
	ch := make(chan schemaImport, 1)
	u.pendingImport = ch
	target := u.doc
	schemaDir := resolveSchemaDir()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		// First-open default input, fetched off the UI thread with the
		// rest of the import: only when the filter was never set and no
		// legacy hidden set needs converting instead.
		var alterable []string
		fragmentsFetched := false
		if target.ShownGroups == nil && target.ShownTables == nil && target.HiddenGroups == nil {
			alterable, _ = listAlterableFragments(ctx)
			fragmentsFetched = true
		}
		// The draft is the server's live schema (base) overlaid with the local
		// schema/*.dsl delta (unapplied WIP). Preview/Apply push this draft text
		// with the user's edits patched in — not a re-emit of the whole diagram.
		base, err := omniClient.CurrentDSL(ctx)
		if err != nil {
			ch <- schemaImport{err: err, doc: target}
			return
		}
		local := loadLocalDelta(schemaDir)
		draft, added := mergeDraft(base, local)
		if strings.TrimSpace(draft) == "" {
			ch <- schemaImport{doc: target} // server has no schema and no local delta
			return
		}
		_, baseBlocks := splitDSLBlocks(base)
		baseNames := make(map[string]bool, len(baseBlocks))
		for _, b := range baseBlocks {
			baseNames[b.name] = true
		}
		tables, refs, err := dslimport.Import(ctx, omniClient, "schema.dsl", []byte(draft))
		ch <- schemaImport{
			dsl: draft, base: base, delta: local, baseNames: baseNames, added: added, overlaid: len(local),
			unknown: unknownBlockNames(base), // scanned against the server text, before mergeDraft drops anything
			tables:  tables, refs: refs, err: err, doc: target,
			alterable: alterable, fragmentsFetched: fragmentsFetched,
		}
	}()
}

// Layout runs the page's own layout pass, then repositions the empty-state
// label from the canvas's new bounds so a layout that moves the canvas (for
// example the groups row appearing) never leaves the label outside it.
func (u *Uml) Layout(r render.Rect) {
	u.BaseWidget.Layout(r)
	u.placeEmptyState()
}

// Update drains the async DSL fetch and any marshalled UI work on every frame.
func (u *Uml) Update() {
	u.pollImport()
	u.drainUI()
	u.runPendingFit()
	u.runPendingEdges()
	// The empty-state label is an overlay child the diagram's own layout
	// does not position, so re-stamp its bounds from the canvas's current
	// rect every frame as well as from Layout; visibility can change between
	// layout passes.
	u.refreshEmptyState()
}

// runPendingEdges reveals the diagram's edges a frame after a (re)seed hid
// them, so the first paint draws nodes immediately and pays the edge-route
// build on the following frame instead of blocking first paint on it.
func (u *Uml) runPendingEdges() {
	if !u.deferEdges {
		return
	}
	u.deferEdges = false
	if u.binder != nil {
		u.binder.diagram.Graph().EdgesVisible = true
	}
}

// runPendingFit performs the framing autoArrange deferred because the canvas
// had not been measured yet, so a diagram arranged while the page was hidden is
// still centred the first time it is shown.
func (u *Uml) runPendingFit() {
	if !u.pendingFit || !u.graphMeasured() {
		return
	}
	u.pendingFit = false
	u.binder.diagram.Graph().ZoomToFit(fitPadding)
}

// graphMeasured reports whether the graph has an on-screen size. ZoomToFit is a
// no-op below that.
func (u *Uml) graphMeasured() bool {
	return u.binder != nil && !u.binder.diagram.Graph().Bounds().IsEmpty()
}

// drainUI runs the closures schema-op goroutines posted back, on the UI thread.
// Schema plan/apply happen off-thread (network); their results — status updates
// and confirmation dialogs — must mutate the widget tree from Update, never from
// the goroutine, mirroring the pollImport discipline.
func (u *Uml) drainUI() {
	for {
		select {
		case fn := <-u.pendingUI:
			fn()
		default:
			return
		}
	}
}

// post marshals fn back to the UI thread (run by drainUI in Update).
func (u *Uml) post(fn func()) {
	u.pendingUI <- fn
}

// pollImport applies a completed DSL fetch: merges saved (X, Y) positions
// into the new tables, updates u.doc, and re-seeds the binder. A result for a
// document that is no longer open is re-fetched rather than dropped, and every
// way an import can end with nothing to draw reports itself — a blank diagram
// beside a blank status line is the one outcome this page must never produce.
func (u *Uml) pollImport() {
	if u.pendingImport == nil {
		return
	}
	select {
	case res := <-u.pendingImport:
		u.pendingImport = nil
		switch {
		case res.doc != u.doc:
			// Superseded by a newer SetDocument. Re-fetch for the document that
			// is actually open — dropping this result silently was what left the
			// page blank with no way back short of switching canvas tabs.
			u.importServerSchema()
			return
		case res.err != nil:
			u.setDSLStatus(importErrorMessage(res.err, res.overlaid))
			return
		case strings.TrimSpace(res.dsl) == "":
			u.setDSLStatus("The server has no schema yet — add tables and Apply to create it.")
			return
		case len(res.tables) == 0:
			u.setDSLStatus("The server schema parsed to zero tables — nothing to draw.")
			return
		}
		// Unchanged re-import for the same document — a tab revisit or an
		// Apply poll-back with no schema edits since: the diagram already
		// shows exactly this schema. Re-seeding would rebuild every card and
		// invalidate every edge route for an identical diagram, so leave
		// everything (document, binder, status) untouched.
		if res.doc == u.lastDoc && u.lastDoc != nil && !u.schemaEdited &&
			res.base == u.lastBase && deltaEqual(res.delta, u.lastDelta) {
			return
		}
		u.draftDSL = res.dsl        // canonical text Preview/Apply push back
		u.baseNames = res.baseNames // server-base table names (vs local delta)
		existing := map[string]models.Table{}
		for _, t := range u.doc.Tables {
			existing[t.Name] = t
		}
		for i, t := range res.tables {
			if prev, ok := existing[t.Name]; ok {
				// Carry the open document's layout and identity forward — but
				// NEVER let it blank an identity. A document saved before tables
				// carried a NodeID (or by any writer that dropped it) holds 33
				// tables with NodeID == "", and copying that over the imported
				// one made every AddNode fail with "empty node id": 33 tables in
				// the model, nothing on the canvas, and a status line counting
				// the model that cheerfully said "Auto-arranged 33 table(s)".
				if prev.NodeID != "" {
					res.tables[i].NodeID = prev.NodeID
				}
				res.tables[i].X = prev.X
				res.tables[i].Y = prev.Y
				res.tables[i].TenantID = prev.TenantID
			}
			// A table without an identity cannot be drawn, selected, or wired.
			// Name is the identity the importer assigns, so fall back to it and
			// let a legacy document heal itself on load.
			if res.tables[i].NodeID == "" {
				res.tables[i].NodeID = res.tables[i].Name
			}
		}
		// A diagram whose every table sits at the origin has never been laid
		// out — no positions are persisted (see the wasm note below), so a
		// cold load starts unarranged. Detect that BEFORE any grid seeding so
		// we can apply the full auto-arrange once instead. Once real position
		// persistence exists this stays correct: a doc that carries saved
		// positions is not "fresh" and is left exactly as loaded.
		fresh := true
		for i := range res.tables {
			if res.tables[i].X != 0 || res.tables[i].Y != 0 {
				fresh = false
				break
			}
		}
		if !fresh {
			// Partly-positioned diagram: grid-seed only the unpositioned
			// stragglers so they don't stack at the origin; positioned tables
			// keep their layout. (Fresh diagrams skip this — auto-arrange below
			// places every node.)
			const startX, startY, cellW = 40, 40, 400
			col := 0
			for i := range res.tables {
				if res.tables[i].X == 0 && res.tables[i].Y == 0 {
					res.tables[i].X = startX + col*cellW
					res.tables[i].Y = startY
					col++
				}
			}
		}
		u.doc.Tables = res.tables
		u.doc.References = res.refs
		u.baseline = snapshotBaseline(res.tables, res.refs) // import-time shape, to detect edits
		if u.binder == nil {
			u.setDSLStatus("The diagram canvas is missing — the UML page cannot draw a schema.")
			return
		}
		u.binder.SetDocument(u.doc)
		if failed := u.binder.SeedFailures(); len(failed) > 0 {
			u.setDSLStatus(seedFailureMessage(len(u.doc.Tables), failed))
			return
		}
		// First paint draws nodes immediately; edges appear on the next
		// Update once the route build has had a frame. See runPendingEdges.
		u.deferEdges = true
		u.binder.diagram.Graph().EdgesVisible = false
		// Derive the filter groups from the fresh schema, resolve what
		// is shown (legacy conversion / first-open default / persisted
		// sets, pruned to groups and tables that still exist), and
		// apply the filter before first paint so hidden cards are
		// never built, baked, or drawn.
		u.groups = deriveGroups(res.tables, res.refs, parseFragments(res.base))
		u.resolveShownOnImport(res)
		u.rebuildGroupChips()
		u.rebuildGroupPanel()
		u.applyGroupFilter()
		u.driftReason = driftReason(res.unknown, u.draftDSL, u.desiredDSL())
		// Auto-arrange a fresh diagram the first time this document loads, so it
		// opens readable without the user clicking "Auto arrange". The layered
		// layout is deterministic from the schema, so every device computes the
		// same positions — no per-device storage, which is what we want under
		// wasm where there's no shared filesystem. Guarded per-document so it
		// runs once and never overrides a layout the user later adjusts.
		if fresh && !u.autoArranged[u.doc] {
			u.autoArrange()
		}
		u.autoArranged[u.doc] = true
		switch {
		case u.driftReason != "":
			u.setDSLStatus(u.driftReason)
		case len(res.added) > 0:
			u.setDSLStatus(fmt.Sprintf("Overlaying %d local table(s) not yet on the server: %s",
				len(res.added), strings.Join(res.added, ", ")))
		}
		// Record the completed import so an identical re-import can skip its
		// reseed. schemaEdited resets: from here only new mutations count.
		u.lastDoc, u.lastBase, u.lastDelta = u.doc, res.base, cloneDelta(res.delta)
		u.schemaEdited = false
	default:
	}
}

// deltaEqual reports whether two local-delta snapshots hold the same blocks.
// dslBlock is two strings, so per-key == is exact; map iteration order never
// matters to the outcome.
func deltaEqual(a, b map[string]dslBlock) bool {
	if len(a) != len(b) {
		return false
	}
	for name, blk := range a {
		if other, ok := b[name]; !ok || other != blk {
			return false
		}
	}
	return true
}

// cloneDelta snapshots a delta map so later disk reads cannot alias the
// import cache through a shared map.
func cloneDelta(in map[string]dslBlock) map[string]dslBlock {
	if in == nil {
		return nil
	}
	out := make(map[string]dslBlock, len(in))
	for name, blk := range in {
		out[name] = blk
	}
	return out
}

// seedFailureMessage reports nodes the diagram refused, naming the first few.
// The count that matters is how many of the document's tables did NOT reach the
// canvas — the number the user is looking at the absence of.
func seedFailureMessage(tables int, failed []string) string {
	const show = 3
	head := failed
	if len(head) > show {
		head = head[:show]
	}
	msg := fmt.Sprintf("%d of %d table(s) could not be drawn: %s",
		len(failed), tables, strings.Join(head, "; "))
	if len(failed) > show {
		msg += fmt.Sprintf(" (+%d more)", len(failed)-show)
	}
	return msg
}

// importErrorMessage turns a fetch failure into something the user can act on.
// omni answers GET /schema/dsl with 404 "no schema recorded" until something has
// been applied — a normal first-run state, not a fault, so it gets the same
// empty-schema invitation as an empty draft.
//
// overlaid is how many local delta blocks were merged in. The draft is parsed as
// one document, so a single malformed delta file fails the whole import
// including every server table; naming that possibility saves the reader from
// blaming the server for a file on their own disk.
func importErrorMessage(err error, overlaid int) string {
	if strings.Contains(err.Error(), "no schema recorded") {
		return "The server has no schema yet — add tables and Apply to create it."
	}
	msg := "Schema import failed: " + err.Error()
	if overlaid > 0 {
		msg += fmt.Sprintf(" (%d local schema/*.dsl block(s) are overlaid; one that won't parse fails the whole import)", overlaid)
	}
	return msg
}

// driftReason reports why the imported schema is unsafe to push back, or ""
// when it survived both hops intact.
//
// This is the page's tripwire, and it guards two distinct seams. `unknown` names
// blocks the server sent that splitDSLBlocks didn't recognise — mergeDraft
// rebuilds the draft from recognised blocks only, so those are already missing
// from the text we would push, and the server reads that absence as "drop it".
// The draft-vs-rebuilt compare catches the second hop: desiredDSL reassembling
// the draft into something other than what we imported. Either way the honest
// move is to refuse to push, because a plan built on a mutilated draft is a plan
// to destroy whatever we failed to understand.
func driftReason(unknown []string, draft, rebuilt string) string {
	if len(unknown) > 0 {
		return fmt.Sprintf("Preview/Apply disabled: %d server schema block(s) this build can't parse (%s). "+
			"Pushing would ask the server to drop them.", len(unknown), strings.Join(unknown, ", "))
	}
	if draft != rebuilt {
		return "Preview/Apply disabled: the schema did not round-trip unchanged, so pushing it could lose detail."
	}
	return ""
}

// setDSLStatus updates the status line beside the diagram toolbar. Wrap is set
// so any stray multi-line message breaks into lines rather than painting them
// on top of each other (long results go to a dialog, but this is defensive).
func (u *Uml) setDSLStatus(msg string) {
	if lbl, ok := core.FindByID(u, "uml-dsl-status").(*inputs.Label); ok && lbl != nil {
		lbl.Wrap = true
		lbl.Text = msg
		lbl.Repaint()
	}
}

// confirmDelete is the UMLBinder's delete-confirmation hook.
func (u *Uml) confirmDelete(message string, onConfirm func()) {
	u.confirmDialog("Delete", message, "Delete", onConfirm)
}

// messageDialog sets the shared uml-dialog's title and message, shows only
// the Close button, and shows it.
func (u *Uml) messageDialog(title, message string) {
	u.setUmlDialog(title, message, "", nil)
}

// setUmlDialog fills the declared uml-dialog (Build) with title and message
// and shows exactly the buttons the caller wants: cancel and ok for a
// confirmation, close for an information message. It stores the confirm
// callback on the owner between opening and the ok click.
func (u *Uml) setUmlDialog(title, message, confirmLabel string, onConfirm func()) {
	dlg, _ := core.FindByID(u, "uml-dialog").(*dialogs.Dialog)
	if dlg == nil {
		return
	}
	dlg.Title = title
	if msg, ok := core.FindByID(u, "uml-dialog-msg").(*inputs.Label); ok {
		msg.SetText(message)
	}
	if cancel, ok := core.FindByID(u, "uml-dialog-cancel").(*inputs.Button); ok {
		cancel.SetVisible(onConfirm != nil)
	}
	if okBtn, ok := core.FindByID(u, "uml-dialog-ok").(*inputs.Button); ok {
		okBtn.SetText(confirmLabel)
		okBtn.SetVisible(onConfirm != nil)
	}
	if closeBtn, ok := core.FindByID(u, "uml-dialog-close").(*inputs.Button); ok {
		closeBtn.SetVisible(onConfirm == nil)
	}
	u.umlDialogOnConfirm = onConfirm
	dlg.SetParent(u)
	w, h := pickerBounds(u)
	dlg.Show(w, h)
}

// confirmDialog pops a modal confirmation; the confirm button is tinted with the
// Error color (M3 convention) so a destructive action is hard to misclick.
func (u *Uml) confirmDialog(title, message, confirmLabel string, onConfirm func()) {
	u.setUmlDialog(title, message, confirmLabel, onConfirm)
}

// infoDialog pops a modal showing a (possibly multi-line) message with a single
// Close action — used for the migration Preview, which is too long for the
// one-line toolbar status.
func (u *Uml) infoDialog(title, message string) {
	u.setUmlDialog(title, message, "", nil)
}

// umlDialogCancel closes the shared dialog, clearing the stored confirm callback.
func (u *Uml) umlDialogCancel() {
	u.umlDialogOnConfirm = nil
	if dlg, ok := core.FindByID(u, "uml-dialog").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

// umlDialogOk closes the shared dialog and runs the stored confirm callback.
func (u *Uml) umlDialogOk() {
	onConfirm := u.umlDialogOnConfirm
	u.umlDialogOnConfirm = nil
	if dlg, ok := core.FindByID(u, "uml-dialog").(*dialogs.Dialog); ok {
		dlg.Close()
	}
	if onConfirm != nil {
		onConfirm()
	}
}

// umlDialogClose closes the shared dialog, clearing the stored confirm callback.
func (u *Uml) umlDialogClose() {
	u.umlDialogOnConfirm = nil
	if dlg, ok := core.FindByID(u, "uml-dialog").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

// wireSchemaButtons attaches the Preview and Apply toolbar buttons to the
// server plan/apply actions. Called once after Build.
func (u *Uml) wireSchemaButtons() {
	if btn, ok := core.FindByID(u, "uml-preview").(*inputs.Button); ok && btn != nil {
		btn.SetVariant(theme.ButtonOutlined) // secondary action next to Apply's filled default
		btn.SubscribeClicked(func() { u.previewSchema() })
	}
	if btn, ok := core.FindByID(u, "uml-apply").(*inputs.Button); ok && btn != nil {
		btn.SubscribeClicked(func() { u.applySchema() })
	}
}

// wireAutoArrange attaches the "Auto arrange" toolbar button to the
// force-relayout action — re-runs layeredLayout over every table
// regardless of its current (X, Y). Called once after Build.
func (u *Uml) wireAutoArrange() {
	btn, ok := core.FindByID(u, "uml-auto-arrange").(*inputs.Button)
	if !ok || btn == nil {
		return
	}
	btn.SubscribeClicked(func() { u.autoArrange() })
}

// autoArrange repositions every unpinned node in the active diagram using
// the layered Sugiyama layout algorithm. The binder's existing
// SubscribeNodeMoved handler syncs the new positions back into u.doc, so no
// manual reseed is required. A no-op with an explanatory status line when no
// document is open.
func (u *Uml) autoArrange() {
	if u.doc == nil || len(u.doc.Tables) == 0 {
		u.setDSLStatus("Nothing to arrange.")
		return
	}
	if u.binder != nil {
		// Quiet: arranging moves every node, and each move would otherwise be
		// reported as a user edit and run a full project save. Positions still
		// reach u.doc — only the save is withheld.
		u.binder.Quiet(func() {
			u.binder.diagram.Graph().AutoArrange(layered.Options{
				Direction:    layered.TopDown,
				ReverseEdges: true, // FK arrows go FROM dependent TO referenced; reversing surfaces base tables at top
				Clusters:     u.visibleClusters(),
				Pinned:       u.pinnedSet(),
			})
		})
		u.frameDiagram()
	}
	if u.driftReason != "" {
		u.setDSLStatus(u.driftReason) // a push-unsafe schema outranks a layout notice
		return
	}
	// Count the NODES, not the document's tables. Arranging can only move what
	// the diagram actually holds, and reporting the model is how "Auto-arranged
	// 33 table(s)." came to sit over an empty canvas.
	arranged := len(u.binder.diagram.Graph().Nodes())
	if arranged != len(u.doc.Tables) {
		u.setDSLStatus(fmt.Sprintf("Auto-arranged %d of %d table(s) — %d could not be drawn.",
			arranged, len(u.doc.Tables), len(u.doc.Tables)-arranged))
		return
	}
	u.setDSLStatus(fmt.Sprintf("Auto-arranged %d table(s).", arranged))
}

// fitPadding is the world-space margin ZoomToFit leaves around the diagram.
// Deliberately fixed world-space px, not theme spacing: it scales with zoom
// by design, and theme insets are screen-space.
const fitPadding = 40 // conformance:ignore custom-spacing -- world-space diagram margin, not theme spacing

// frameDiagram fits the whole diagram in view, deferring to runPendingFit when
// the canvas has not been measured yet.
//
// A layered layout of many tables spans a world far larger than the viewport,
// so without framing it the camera stays put and most of the freshly-arranged
// tables sit off-screen. ZoomToFit can't do that before the canvas has a size —
// the state an import resolving while the page is hidden arrives in.
func (u *Uml) frameDiagram() {
	if !u.graphMeasured() {
		u.pendingFit = true
		return
	}
	u.pendingFit = false
	u.binder.diagram.Graph().ZoomToFit(fitPadding)
}

// schemaClient builds the schema-admin client from app settings, reporting a
// config problem through the status line. ok=false means the caller should bail.
func (u *Uml) schemaClient() (*schemaadmin.Client, bool) {
	cfg := appsettings.Load()
	client, err := schemaadmin.New(cfg.ServerURL, cfg.DataToken())
	if err != nil {
		u.setDSLStatus("Invalid server URL: " + err.Error())
		return nil, false
	}
	return client, true
}

// previewSchema asks the server what migration the canonical schema would
// require, without changing anything (/schema/plan). It pushes the draft (server
// base + local delta) with the user's edits patched in.
func (u *Uml) previewSchema() {
	if strings.TrimSpace(u.draftDSL) == "" {
		u.setDSLStatus("No schema loaded to preview.")
		return
	}
	if u.driftReason != "" {
		u.setDSLStatus(u.driftReason)
		return
	}
	client, ok := u.schemaClient()
	if !ok {
		return
	}
	dsl := u.desiredDSL() // server text with the user's diagram edits patched in
	u.setDSLStatus("Previewing…")
	go func() {
		res, err := client.Plan(context.Background(), dsl)
		u.post(func() {
			switch {
			case err != nil:
				u.setDSLStatus("Preview failed: " + err.Error())
			case res.NoOp:
				u.setDSLStatus("No changes — the server schema already matches.")
			default:
				u.setDSLStatus("")                       // clear the "Previewing…" placeholder
				u.infoDialog("Preview", planDetail(res)) // full migration list (dialog scrolls)
			}
		})
	}()
}

// applySchema pushes the current diagram to the server (/schema/apply). It plans
// first: a clean migration applies immediately; a destructive one pops a
// confirmation listing the data-dropping steps and applies only on confirm —
// so destructive changes are warned about, never silently gated by a toggle.
func (u *Uml) applySchema() {
	if strings.TrimSpace(u.draftDSL) == "" {
		u.setDSLStatus("No schema loaded to apply.")
		return
	}
	if u.driftReason != "" {
		u.setDSLStatus(u.driftReason)
		return
	}
	client, ok := u.schemaClient()
	if !ok {
		return
	}
	dsl := u.desiredDSL() // server text with the user's diagram edits patched in
	u.setDSLStatus("Checking changes…")
	go func() {
		plan, err := client.Plan(context.Background(), dsl)
		u.post(func() {
			switch {
			case err != nil:
				u.setDSLStatus("Apply failed: " + err.Error())
			case plan.NoOp:
				u.setDSLStatus("No changes — the server schema already matches.")
			case plan.Destructive:
				msg := "This change includes destructive ops (data loss):\n" + stepList(plan.Steps) + "\n\nApply anyway?"
				u.confirmDialog("Destructive change", msg, "Apply anyway", func() { u.doApply(client, dsl, true) })
			default:
				u.doApply(client, dsl, false)
			}
		})
	}()
}

// doApply runs /schema/apply and re-seeds the diagram from the now-current
// server schema. allowDestructive is true only after the user confirmed.
func (u *Uml) doApply(client *schemaadmin.Client, dsl string, allowDestructive bool) {
	u.setDSLStatus("Applying…")
	go func() {
		res, err := client.Apply(context.Background(), dsl, allowDestructive)
		u.post(func() {
			if err != nil {
				u.setDSLStatus("Apply failed: " + err.Error())
				return
			}
			msg, _ := applyMessage(res)
			u.setDSLStatus(msg)
			// The data-binding pickers cache /schema/describe per project dir and
			// have no other reason to reload — without this they keep offering
			// the pre-Apply columns until the app restarts.
			u.schemaApplied.Publish(struct{}{})
			u.importServerSchema()
		})
	}()
}
