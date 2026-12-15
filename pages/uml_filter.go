package pages

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/ricochet2200/ariadne/layered"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Group filter for the UML page: a chip row toggles table groups derived per
// import (one per fragment plus "other", see uml_groups.go). The document
// persists what is SHOWN — shown groups plus individually shown tables —
// so the page starts closed and grows by deliberate steps. Filtering hides
// cards through the graph's Hidden flag — positions, widget state, and edge
// routes are preserved, so toggling is O(1) plus a repaint and edges into
// hidden tables render as ghost stubs (see glimmer/graphs/ghost.go).

// buildGroupRow caches the chip row Build declares beneath the toolbar. The
// row itself is designer-owned — uml.glimmer.go declares it hidden until the
// first import derives groups — so there is nothing to create here; the
// method only remembers the lookup for rebuildGroupChips.
func (u *Uml) buildGroupRow() {
	u.groupRow, _ = core.FindByID(u, "uml-groups").(*inputs.Container)
	u.ensureEmptyLabel()
}

// rebuildGroupChips stamps one chip per group through the declared row's
// SetSource: one row per group in u.groups order, the item template handing
// out the next group's chip. Filled reads as visible, outlined as filtered
// out (MUI filter-chip selected idiom). Called after every successful
// import, when group membership is recomputed.
func (u *Uml) rebuildGroupChips() {
	row := u.groupRow
	if row == nil {
		row, _ = core.FindByID(u, "uml-groups").(*inputs.Container)
		u.groupRow = row
	}
	if row == nil {
		return
	}
	if len(u.groups) == 0 {
		row.SetSource(nil, nil)
		row.SetVisible(false)
		return
	}
	ids := make([]string, 0, len(u.groups))
	for _, g := range u.groups {
		ids = append(ids, g.id)
	}
	next := 0
	row.SetSource(data.NewStringsRows(data.NewStrings(ids...)), func() (core.Widget, func(data.Row)) {
		if next >= len(u.groups) {
			return nil, nil
		}
		g := u.groups[next]
		next++
		chip := inputs.NewChip("uml-group-"+g.id, chipLabel(g))
		chip.Clickable = true
		if u.shownGroups[g.id] {
			chip.ChipVariant = inputs.ChipFilled
		} else {
			chip.ChipVariant = inputs.ChipOutlined
		}
		chip.SubscribeClicked(func() { u.setGroupShown(g.id, !u.shownGroups[g.id]) })
		return chip, nil
	})
	row.SetVisible(true)
}

// rebuildGroupPanel fills the floating filter card — a header plus one
// checkbox per group, checked exactly for the visible ones — and installs
// it in the diagram's top-left corner slot (see uml.Diagram.SetPanel),
// above the canvas, so the filter stays reachable while panning. The card's
// widget tree is declared in uml_filter_panel.glimmer.go; this only fills
// it and hands the selection back. Empty groups clear the panel.
func (u *Uml) rebuildGroupPanel() {
	if u.binder == nil {
		return
	}
	d := u.binder.diagram
	if len(u.groups) == 0 {
		d.SetPanel(nil)
		return
	}
	card := NewUmlFilterPanel()
	opts := make([]string, 0, len(u.groups))
	sel := map[int]bool{}
	for i, g := range u.groups {
		opts = append(opts, chipLabel(g))
		if u.shownGroups[g.id] {
			sel[i] = true
		}
	}
	card.SetGroups(opts, sel)
	card.OnSelection = u.setShownFromPanel
	d.SetPanel(card)
}

// chipLabel renders "name (n)" so a chip advertises how many tables it
// toggles. Member counts are static per import.
func chipLabel(g tableGroup) string {
	return g.label + " (" + strconv.Itoa(len(g.members)) + ")"
}

// setGroupShown flips one group's shown state, persists it to the
// document, and applies it. Invoked from chip clicks.
func (u *Uml) setGroupShown(id string, shown bool) {
	if u.shownGroups[id] == shown {
		return
	}
	if u.shownGroups == nil {
		u.shownGroups = map[string]bool{}
	}
	if shown {
		u.shownGroups[id] = true
	} else {
		delete(u.shownGroups, id)
	}
	u.applyShownSets(true)
}

// setGroupHidden is the pre-shown-sets spelling of a group toggle, kept
// for callers written against the hidden-set model.
func (u *Uml) setGroupHidden(id string, hidden bool) {
	u.setGroupShown(id, !hidden)
}

// setShownFromPanel applies the checkbox panel's selection: selected
// indices are shown, everything else is not. One apply + one save for the
// whole gesture. The panel itself is not rebuilt — it already reflects the
// click that got us here. Individually shown tables are untouched.
func (u *Uml) setShownFromPanel(selected []int) {
	sel := make(map[int]bool, len(selected))
	for _, i := range selected {
		sel[i] = true
	}
	next := map[string]bool{}
	for i, g := range u.groups {
		if sel[i] {
			next[g.id] = true
		}
	}
	u.shownGroups = next
	u.applyShownSets(false)
}

// setGroupsHiddenFromPanel is the pre-shown-sets spelling of the panel
// selection handler, kept for callers written against the hidden-set model.
func (u *Uml) setGroupsHiddenFromPanel(selected []int) {
	u.setShownFromPanel(selected)
}

// filterArrangeDebounce is how long the page waits after the last filter
// toggle before reflowing the visible diagram. Rapid (un)checks coalesce
// into one arrange; the arrange reads live state when it fires, so it can
// never lay out a stale filter. A package var (not const) so tests can
// shorten the wait.
var filterArrangeDebounce = 500 * time.Millisecond

// filterSaveDebounce is how long the page waits after the last filter toggle
// before persisting the project file. A save regenerates sources for the
// whole canvas (codegen + import cleanup, ~100ms and up), which blocks the
// UI thread — saving synchronously per toggle froze rapid clicks out of
// existence (presses landing inside the freeze never register). The document
// itself updates synchronously, so only the disk write waits; a crash in the
// window loses view state, never schema. Same test-shortening var pattern.
var filterSaveDebounce = time.Second

// applyShownSets is the one funnel for every filter change: persist to
// the document, refresh the chip row (and the panel unless it drove the
// change), apply, and re-arm the debounced reflow and save. Callers
// mutate u.shownGroups/u.shownTables first, then funnel.
func (u *Uml) applyShownSets(rebuildPanel bool) {
	u.syncDocShownSets()
	u.rebuildGroupChips()
	if rebuildPanel {
		u.rebuildGroupPanel()
	}
	u.applyGroupFilter()
	u.requestFilteredArrange()
	u.requestFilterSave()
}

// requestFilterSave (re)arms the debounced project save for filter toggles.
// Each call pushes the save out by the full debounce, so a burst of toggles
// writes the file once.
func (u *Uml) requestFilterSave() {
	if u.saveTimer != nil {
		u.saveTimer.Stop()
	}
	save := u.onSave
	u.saveTimer = time.AfterFunc(filterSaveDebounce, func() {
		u.post(func() {
			if save != nil {
				save()
			}
		})
	})
}

// requestFilteredArrange (re)arms the debounced reflow of the visible
// diagram after a filter change. Each call pushes the arrange out by the
// full debounce, so checking several groups in quick succession lays out
// once. The timer marshals back through post so the arrange itself always
// runs on the UI thread.
func (u *Uml) requestFilteredArrange() {
	u.stopFilteredArrange()
	u.arrangeTimer = time.AfterFunc(filterArrangeDebounce, func() {
		u.post(func() { u.arrangeVisible() })
	})
}

// stopFilteredArrange disarms a pending reflow. Only re-arming uses it —
// fired arranges are idempotent and read live state, so a timer that
// outlives its toggle burst still lays out the right diagram.
func (u *Uml) stopFilteredArrange() {
	if u.arrangeTimer != nil {
		u.arrangeTimer.Stop()
		u.arrangeTimer = nil
	}
}

// arrangeVisible reflows the visible subgraph after filtering, so the
// remaining cards read as a diagram instead of holding the unfiltered
// layout with holes. Mirrors autoArrange (quiet save suppression, drift
// precedence) but only moves visible nodes — hidden cards keep their
// positions for when they are revealed.
//
// The reflow centres on the current viewport at the current zoom instead
// of fitting: a dozen wide cards need a world far larger than the screen,
// and fitting that would shrink everything past legibility. The user keeps
// their zoom and pans to explore.
func (u *Uml) arrangeVisible() {
	if u.doc == nil || u.binder == nil {
		return
	}
	g := u.binder.diagram.Graph()
	visible := 0
	for _, n := range g.Nodes() {
		if !n.Hidden {
			visible++
		}
	}
	if visible == 0 {
		u.setDSLStatus(emptyStateText)
		u.refreshEmptyState()
		return
	}
	// Quiet: arranging moves every visible node, and each move would
	// otherwise be reported as a user edit and run a full project save.
	// Positions still reach u.doc — only the save is withheld.
	u.binder.Quiet(func() {
		g.AutoArrangeVisible(layered.Options{
			Direction:    layered.TopDown,
			ReverseEdges: true, // same orientation as the full auto-arrange
			Clusters:     u.visibleClusters(),
			Pinned:       u.pinnedSet(),
		})
		if u.graphMeasured() {
			vp := g.Bounds()
			g.CenterVisibleOn(g.ScreenToWorld(render.Point{X: vp.X + vp.W/2, Y: vp.Y + vp.H/2}))
		}
	})
	if !u.graphMeasured() {
		u.frameDiagram() // canvas not laid out yet; fit once it is
	}
	if u.driftReason != "" {
		u.setDSLStatus(u.driftReason) // a push-unsafe schema outranks a layout notice
		return
	}
	u.setDSLStatus(fmt.Sprintf("Auto-arranged %d visible table(s).", visible))
}

// visibleClusters returns the non-hidden filter groups' member NodeIDs
// for the layout: each group packs tightly even when the edges between
// groups run long. Hardcoded per the page's schema profile — the groups
// are already the user's own organization of the schema, so there is no
// UI and no auto-detection. Members sorted for a deterministic layout.
func (u *Uml) visibleClusters() [][]string {
	var out [][]string
	for _, grp := range u.groups {
		if !u.shownGroups[grp.id] {
			continue
		}
		var members []string
		for id := range grp.members {
			members = append(members, id)
		}
		if len(members) > 0 {
			sort.Strings(members)
			out = append(out, members)
		}
	}
	return out
}

// showTable adds one table to the individually shown set — the ghost
// pill's click. It never shows the table's groups: exactly that table
// appears, whatever else stays filtered out.
func (u *Uml) showTable(nodeID string) {
	if u.shownTables == nil {
		u.shownTables = map[string]bool{}
	}
	if !u.shownTables[nodeID] {
		u.shownTables[nodeID] = true
		u.applyShownSets(true)
	}
	u.setDSLStatus("Added " + u.nodeDisplayName(nodeID) + ".")
}

// syncDocShownSets writes the shown sets back to the document as sorted
// slices, so the project file stays deterministic across saves.
// ShownGroups is always non-nil here — the funnel only runs once the
// filter is set — while ShownTables stays nil when nothing is shown
// individually. It never writes HiddenGroups: that field is legacy
// input, converted on import and cleared there.
func (u *Uml) syncDocShownSets() {
	if u.doc == nil {
		return
	}
	groups := []string{}
	for id := range u.shownGroups {
		groups = append(groups, id)
	}
	sort.Strings(groups)
	u.doc.ShownGroups = groups
	var tables []string
	for id := range u.shownTables {
		tables = append(tables, id)
	}
	sort.Strings(tables)
	u.doc.ShownTables = tables
}

// applyGroupFilter hides every table no shown group claims and that is
// not individually shown. Non-table nodes (palette blobs/files/series/
// tenants, which never cross the schema import) always stay visible.
func (u *Uml) applyGroupFilter() {
	if u.binder == nil {
		return
	}
	g := u.binder.diagram.Graph()
	tableIDs := make(map[string]bool, len(u.doc.Tables))
	for i := range u.doc.Tables {
		tableIDs[u.doc.Tables[i].NodeID] = true
	}
	vis := visibleNodes(u.groups, u.shownGroups, u.shownTables)
	for _, n := range g.Nodes() {
		if !tableIDs[n.NodeID] {
			g.SetNodeHidden(n.NodeID, false)
			continue
		}
		g.SetNodeHidden(n.NodeID, !vis[n.NodeID])
	}
	u.refreshEmptyState()
}

// pruneShownSets drops shown group IDs no current group owns and shown
// table IDs no current table has (a schema change retired them). Without
// this a renamed fragment would linger in the project file forever.
func (u *Uml) pruneShownSets() {
	known := make(map[string]bool, len(u.groups))
	for _, g := range u.groups {
		known[g.id] = true
	}
	for id := range u.shownGroups {
		if !known[id] {
			delete(u.shownGroups, id)
		}
	}
	tables := make(map[string]bool, len(u.doc.Tables))
	for i := range u.doc.Tables {
		tables[u.doc.Tables[i].NodeID] = true
	}
	for id := range u.shownTables {
		if !tables[id] {
			delete(u.shownTables, id)
		}
	}
}

// resolveShownOnImport settles what is shown for a fresh import, once
// groups are derived:
//   - legacy HiddenGroups (ShownGroups unset): shown = every current
//     group except the hidden ones; HiddenGroups is cleared and the
//     debounced save requested, so the conversion is written once.
//   - filter never set: shown = the fragments the caller may alter,
//     from the import's off-thread listing (empty on any failure).
//   - otherwise: the persisted shown sets stand.
//
// In every case stale IDs are pruned and the document's shown slices are
// rewritten sorted. A group that did not exist when the filter was last
// set starts hidden, because only listed IDs are shown.
func (u *Uml) resolveShownOnImport(res schemaImport) {
	doc := u.doc
	if doc == nil {
		return
	}
	u.shownGroups = idSet(doc.ShownGroups)
	u.shownTables = idSet(doc.ShownTables)
	switch {
	case doc.ShownGroups == nil && doc.HiddenGroups != nil:
		hidden := idSet(doc.HiddenGroups)
		shown := map[string]bool{}
		for _, g := range u.groups {
			if !hidden[g.id] {
				shown[g.id] = true
			}
		}
		u.shownGroups = shown
		doc.HiddenGroups = nil
		u.pruneShownSets()
		u.syncDocShownSets()
		u.requestFilterSave()
	case doc.ShownGroups == nil && doc.ShownTables == nil:
		u.shownGroups = u.firstOpenGroups(res)
		u.pruneShownSets()
		u.syncDocShownSets()
	default:
		u.pruneShownSets()
		u.syncDocShownSets()
	}
}

// firstOpenGroups computes the never-set filter's shown groups: the
// caller's alterable fragments. The production import fetches the
// listing off the UI thread and flags it on the result; a result built
// without that fetch (tests driving pollImport directly) consults the
// fragmentLister seam synchronously when one is set, and otherwise
// shows every group — those fixtures predate the first-open default
// and set their shown sets explicitly when they mean to.
func (u *Uml) firstOpenGroups(res schemaImport) map[string]bool {
	alterable := func(names []string) map[string]bool {
		out := map[string]bool{}
		for _, name := range names {
			out["frag:"+name] = true
		}
		return out
	}
	if res.fragmentsFetched {
		return alterable(res.alterable)
	}
	if fragmentLister != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		names, err := fragmentLister(ctx)
		if err != nil {
			return map[string]bool{}
		}
		return alterable(names)
	}
	out := make(map[string]bool, len(u.groups))
	for _, g := range u.groups {
		out[g.id] = true
	}
	return out
}

// emptyStateText is the pointer shown over an empty diagram and in the
// status line when a reflow has nothing to arrange.
const emptyStateText = "Nothing shown yet. Pick a group above, or right-click a table to bring in what links to it."

// ensureEmptyLabel creates the uml-empty-state label once, as a child of
// the diagram so it overlays the canvas. Hidden until refreshEmptyState
// says the view is empty.
func (u *Uml) ensureEmptyLabel() {
	if u.emptyState != nil {
		return
	}
	if w := core.FindByID(u, "uml-empty-state"); w != nil {
		if l, ok := w.(*inputs.Label); ok {
			u.emptyState = l
			return
		}
	}
	if u.binder != nil && u.binder.diagram != nil {
		if w := core.FindByID(u.binder.diagram, "uml-empty-state"); w != nil {
			if l, ok := w.(*inputs.Label); ok {
				u.emptyState = l
				return
			}
		}
	}
	l := inputs.NewLabel("uml-empty-state", emptyStateText)
	l.Wrap = true
	l.SetVisible(false)
	u.emptyState = l
	switch {
	case u.binder != nil && u.binder.diagram != nil:
		// hand-compose: dynamic empty-state overlay mounted lazily on whichever diagram host exists at runtime 2026-12-15
		u.binder.diagram.AddChild(l)
	default:
		if d := core.FindByID(u, "uml-canvas"); d != nil {
			// hand-compose: dynamic empty-state overlay mounted lazily on whichever diagram host exists at runtime 2026-12-15
			d.AddChild(l)
		} else {
			// hand-compose: dynamic empty-state overlay mounted lazily on whichever diagram host exists at runtime 2026-12-15
			u.AddChild(l)
		}
	}
}

// refreshEmptyState shows the empty-state label exactly when groups
// exist but no table card is visible, and hides it as soon as any table
// card shows.
func (u *Uml) refreshEmptyState() {
	u.ensureEmptyLabel()
	if u.emptyState == nil {
		return
	}
	show := len(u.groups) > 0 && !u.anyTableVisible()
	u.emptyState.SetVisible(show)
	if !show {
		return
	}
	host := u.diagramWidget()
	if host == nil {
		return
	}
	b := host.Bounds()
	if b.IsEmpty() {
		return
	}
	pad := theme.Active().Tokens.Space(3)
	sz := u.emptyState.Measure(render.Constraints{MaxW: b.W, MaxH: b.H})
	w, h := sz.W, sz.H
	if w <= 0 {
		w = b.W / 2
	}
	if h <= 0 {
		h = pad * 2
	}
	u.emptyState.SetBounds(render.Rect{
		X: b.X + (b.W-w)/2,
		Y: b.Y + pad*2,
		W: w,
		H: h,
	})
	u.emptyState.Repaint()
}

// anyTableVisible reports whether at least one table card is shown.
func (u *Uml) anyTableVisible() bool {
	if u.doc == nil {
		return false
	}
	vis := visibleNodes(u.groups, u.shownGroups, u.shownTables)
	for i := range u.doc.Tables {
		if vis[u.doc.Tables[i].NodeID] {
			return true
		}
	}
	return false
}

// diagramWidget returns the canvas widget hosting the empty-state label.
func (u *Uml) diagramWidget() core.Widget {
	if u.binder != nil && u.binder.diagram != nil {
		return u.binder.diagram
	}
	return core.FindByID(u, "uml-canvas")
}

// idSet builds a set map from a persisted slice.
func idSet(ids []string) map[string]bool {
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}
