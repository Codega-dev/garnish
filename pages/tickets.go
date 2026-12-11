package pages

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/tickets"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Tickets is the root widget defined by tickets.glimmer.go. Build() (in that
// file) lays out the initial child tree; add any extra setup below.
//
// The detail column hosts one bottom view per ticket kind, swapped by
// registry lookup: GlimmerView descriptor views for kinds with a card/
// page file, the lazily built BaseTicket view for everything else. Views
// cache per kind and toggle visibility (never removed), so record
// bindings and FindByID paths keep resolving while only the matching
// view shows.
type Tickets struct {
	*core.BaseWidget

	views    map[string]tickets.View
	viewKind string

	// ticketReg builds plugin-served docs into the same widget types the
	// compiled views use; ticketScopes seals one command scope per
	// descriptor view, resolving descriptor wire commands to host
	// behavior. descDocs remembers which doc each descriptor
	// view mounted, so a changed doc remounts instead of going stale.
	ticketReg    *catalog.Registry
	ticketScopes map[string]*views.Scope
	descDocs     map[string]*views.Doc

	// pending carries load completions onto the UI goroutine; currentID
	// is the last selection, so a late-arriving view file re-drives it.
	// lastViewLoad bounds re-reads: a fallback selection long after a
	// failed load retries once the interval has passed, so a file saved
	// after page mount still delivers its views.
	pmu          sync.Mutex
	pending      []func()
	currentID    string
	lastViewLoad time.Time

	// ticketChat is the per-ticket Discussion pinned under the detail
	// column: one view for every kind, repointed on each selection. (The
	// field keeps its name for the update pump in ticket_views_load.go.)
	ticketChat *cards.TicketDiscussion

	// fileOpener opens a Files row (an attachment, an original mail).
	fileOpener func(fileID, name string)

	// selectedPub broadcasts ticket selection ("" on clear) for the
	// command provider feeding verbs and the palette.
	selectedPub core.Publisher[string]

	// ticketTransitions is the shared human-transition cache bindData builds
	// for the State column's dropdown — reused by bulk verify (tickets_bulk.go)
	// so "does this row have a Verify move" reads the same cache the dropdown
	// does, instead of standing up a second one.
	ticketTransitions *gqlsource.TransitionOptions

	// stateIDs is the workflow-state cache bindData builds for the queue
	// scope; the detail column reads it to tell whether a ticket is in flight.
	stateIDs *gqlsource.WorkflowStateIDs

	// runs lists the selected ticket's plan runs at the top of the body.
	runs *cards.TicketRunsPanel
}

// reportTicketWriteError shows a row write's failure in the page's alert:
// the ticket's title and the error, replacing whatever the alert showed
// before. bindData's Update closure calls this on every Tree1 write
// failure — a single-cell edit or one row of a bulk edit alike — so the
// page has one surface for every row-level write failure.
func (page *Tickets) reportTicketWriteError(title string, err error) {
	alert, _ := core.FindByID(page, "tickets-alert").(*inputs.NotificationList)
	if alert == nil || err == nil {
		return
	}
	msg := err.Error()
	if title != "" {
		msg = title + ": " + msg
	}
	alert.ShowError(msg)
}

// SubscribeTicketSelected registers fn for queue selection changes,
// called with the ticket id ("" when cleared).
func (page *Tickets) SubscribeTicketSelected(fn func(string)) func() {
	return page.selectedPub.Subscribe(fn)
}

// NewTickets constructs a Tickets: seeds the base widget, runs Build() to install
// the designer-defined layout, then performs any further wiring.
func NewTickets() *Tickets {
	page := &Tickets{BaseWidget: core.NewBaseWidget("tickets")}
	// The page fills the viewport its host gives it. Nothing above it in
	// main_page's tab column stretches it, so without this the page takes its
	// CONTENT's height — which the old two-column layout satisfied by accident
	// (a long Tree measured tall) and a splitter does not: both panes collapsed
	// to a couple of hundred pixels with the rows out of reach.
	page.Hints.StretchH, page.Hints.StretchV = 1, 1
	page.Build()
	page.OnUpdate = page.drain
	page.loadTicketViews()
	page.mountTicketChat()
	page.wireDetail()
	page.patchKindLabels()
	return page
}

// patchKindLabels renders the queue's Type column as the kind's icon in the
// primary colour, with the user-facing word ("Ticket", "Bug") as its
// tooltip, instead of the storage slug ("templatetickets", "bugs"): the
// column's ValueIcons match the slug and carry the word (kindValueIcons). A
// kind with no icon falls through to the KindLabel cell, which shows the
// word. The row Record keeps the raw slug — routing, writes and filters key
// off it — and the filter options' labels carry the word. A filter
// option's value stays the slug, since the query compares the stored kind.
func (page *Tickets) patchKindLabels() {
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		return
	}
	typeCol := kindColumn(tree)
	if typeCol < 0 || typeCol >= len(tree.Columns()) {
		return
	}
	cols := tree.Columns()
	cols[typeCol].CellType = "KindLabel"
	cols[typeCol].ValueIcons = kindValueIcons()
	tree.SetColumns(cols)

	prevCell := tree.Designer.CellFromType
	tree.Designer.CellFromType = func(n *inputs.TreeNode, col int, typeName string) core.Widget {
		if col == typeCol && typeName == "KindLabel" && n != nil {
			kind, _ := n.Record["kind"].(string)
			id := "kindlabel-" + n.Label
			if rowID, _ := n.Record["id"].(string); rowID != "" {
				id = "kindlabel-" + rowID
			}
			lbl := inputs.NewLabel(id, tickets.KindLabel(kind))
			lbl.SetSelectable(true)
			return lbl
		}
		if prevCell != nil {
			return prevCell(n, col, typeName)
		}
		return nil
	}

	prevOpts := tree.Designer.ColumnFilterOptionsFor
	tree.Designer.ColumnFilterOptionsFor = func(col int) []inputs.ComboOption {
		var opts []inputs.ComboOption
		if prevOpts != nil {
			opts = prevOpts(col)
		}
		if col == typeCol {
			opts = kindFilterOptions(opts)
		}
		return opts
	}

	page.relabelKindCells()
	tree.SubscribeUpdate(func() {
		page.relabelKindCells()
	})
}

// kindColumn is the queue's Type column: the column titled "Type" (its
// header word is hidden, its title still names it), else the first column.
func kindColumn(tree *inputs.Tree) int {
	for i, c := range tree.Columns() {
		if c.Title == "Type" {
			return i
		}
	}
	return 0
}

// kindValueIcons is the Type column's value-to-icon list, one entry per
// known kind: matched on the stored slug (what a bound column's cell holds),
// drawn in the primary colour, with the kind's word as the hover text so the
// slug never reaches the user. A kind with no entry falls back to the
// column's KindLabel cell, which shows the word.
func kindValueIcons() []inputs.ValueIcon {
	faces := tickets.KindFaces()
	out := make([]inputs.ValueIcon, len(faces))
	for i, f := range faces {
		out[i] = inputs.ValueIcon{Value: f.Kind, Icon: f.Icon, Label: f.Label, Color: theme.ColorValue{Token: "Primary"}}
	}
	return out
}

// kindFilterOptions relabels the Type column's filter options: each value
// stays the stored kind ("tasks") — the query compares it, so a label there
// would match nothing — and only the label reads as the user's word
// ("Task"). An option carrying only a label is treated as the slug.
func kindFilterOptions(opts []inputs.ComboOption) []inputs.ComboOption {
	out := make([]inputs.ComboOption, len(opts))
	for i, o := range opts {
		key := o.Value
		if key == "" {
			key = o.Label
		}
		out[i] = inputs.ComboOption{Value: key, Label: tickets.KindLabel(key)}
	}
	return out
}

// relabelKindCells rewrites the Type column's Texts slot to the kind label,
// leaving Record (the routing authority) on the raw slug. When the Type
// column is column 0 its cell reads the row's Label instead, which keeps the
// slug so the column's value icons (keyed on the slug) match. It walks both
// the static root and the paged visible list so source-backed and
// test-static rows map alike.
func (page *Tickets) relabelKindCells() {
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		return
	}
	typeCol := kindColumn(tree)
	seen := map[*inputs.TreeNode]bool{}
	changed := false
	var walk func(n *inputs.TreeNode)
	walk = func(n *inputs.TreeNode) {
		if n == nil || seen[n] {
			return
		}
		seen[n] = true
		if n.Record != nil {
			for len(n.Texts) <= typeCol {
				n.Texts = append(n.Texts, "")
			}
			kind, _ := n.Record["kind"].(string)
			label := tickets.KindLabel(kind)
			if n.Texts[typeCol] != label {
				n.Texts[typeCol] = label
				changed = true
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	if root := tree.Root(); root != nil {
		walk(root)
	}
	for _, n := range tree.VisibleNodes() {
		walk(n)
	}
	if changed {
		tree.InvalidateColumnCells(typeCol)
	}
}

// ticketChatAutoConnect gates the network half of repointing: true in the
// live app (selection connects the thread), false in tests (selection only
// presets the ticket id, so routing tests stay offline).
var ticketChatAutoConnect = true

// mountTicketChat pins one Discussion under the detail column. It sits
// outside the kind-view swap, so bugs and every other ticket kind share
// it; selection repoints it per ticket via SetRecordID.
func (page *Tickets) mountTicketChat() {
	thread := cards.NewTicketDiscussion("ticket-discussion")
	thread.PickFile = func(onPick func(path string)) {
		openFilePicker(page, "Attach file", "", "", onPick)
	}
	thread.OpenFile = func(fileID, name string) {
		if page.fileOpener != nil {
			page.fileOpener(fileID, name)
		}
	}
	if host := page.threadHost(); host != nil {
		host.AddChild(thread)
	}
	page.ticketChat = thread
}

// SetFileOpener installs the host's file opener, which the thread's
// attachment chips and View original hand a Files row to.
func (page *Tickets) SetFileOpener(fn func(fileID, name string)) { page.fileOpener = fn }

// repointTicketChat binds the thread to id: the previous source is torn
// down before the next binds, and the thread follows the selection.
// Endpoint and token stay blank so Connect falls back to app settings.
func (page *Tickets) repointTicketChat(id string) {
	thread := page.ticketChat
	if thread == nil || thread.TicketID() == id {
		return
	}
	if !ticketChatAutoConnect {
		thread.SetTicketID(id)
		return
	}
	thread.SetRecordID(id)
}

// ParseTicketCommentLink reads the deep link a mention notification carries,
// `#/tickets/<ticket id>/comments/<comment id>` (the leading `#` optional).
func ParseTicketCommentLink(url string) (ticketID, commentID string, ok bool) {
	segs := strings.Split(strings.Trim(strings.TrimPrefix(strings.TrimSpace(url), "#"), "/"), "/")
	if len(segs) != 4 || segs[0] != "tickets" || segs[2] != "comments" || segs[1] == "" || segs[3] == "" {
		return "", "", false
	}
	return segs[1], segs[3], true
}

// openTicketComment opens ticketID as a queue click would and targets the
// comment in its thread. Opening a different ticket resets the column's
// scroll (setCurrent); the Discussion then reveals the row through
// Container1 once its source has it and it has been laid out.
func (page *Tickets) openTicketComment(ticketID, commentID string) {
	page.openTicket(ticketID, "")
	if page.ticketChat != nil {
		page.ticketChat.SetTarget(commentID)
	}
}

// setCurrent makes id the selected ticket: a ticket other than the one
// already selected starts the detail column (Container1, its one scroll) at
// the top, while re-selecting the same ticket (a row click reaches
// selection twice) leaves the reader where they were. Then the selection is
// published and the thread follows it.
func (page *Tickets) setCurrent(id string) {
	if id != page.currentID {
		if column, _ := core.FindByID(page, "Container1").(*inputs.Container); column != nil {
			column.ScrollTo(0, 0)
		}
	}
	page.currentID = id
	page.selectedPub.Publish(id)
	page.repointTicketChat(id)
}

// selectTicket drives the detail from a queue selection through the view
// registry: the row's kind resolves to a view spec, the matching view is
// shown, and the row is pushed or its typed view fetched. Typed kinds fetch
// their full row (description, data, evidence keys); any other kind has no
// row in that view — a wrong-kind byID resolves null — so the queue's own
// anchor row is pushed instead. An unknown id (no queue row yet) falls back
// to fetching on the current panel, preserving the old behavior before the
// list loads.
func (page *Tickets) selectTicket(id string) {
	page.setCurrent(id)
	if id == "" {
		if p := page.currentView(); p != nil {
			p.SetRecordID("")
			p.SetRow(nil)
		}
		page.clearExcept(nil)
		return
	}
	row := page.listRowOf(id)
	if row == nil {
		p := page.currentView()
		if p == nil {
			p = page.showViewFor("*")
		}
		p.SetRecordID(id)
		// The queue did not list this ticket — a link or a board
		// activation for a ticket outside the open-category inclusion.
		// Fetch its kind and re-route to that kind's view so the detail
		// (state line, runs, comments) still shows, without adding a row
		// to the queue.
		page.reopenByID(id)
		return
	}
	kind := tickets.NormalizeKind(row)
	spec, _ := tickets.Lookup(kind)
	p := page.showViewFor(kind)
	page.clearExcept(p)
	page.maybeFetchFix(id, kind)
	if tickets.NeedsFetch(spec, kind) {
		p.SetRecordID(id)
		return
	}
	p.SetRow(row)
}

// openTicket shows id from outside the queue — a link or a mention —
// where the caller knows the kind. A ticket the queue lists is selected as
// a queue click would; one the queue's filter hides still opens, in the
// view for its kind, rather than in whatever view happened to be showing.
func (page *Tickets) openTicket(id, kind string) {
	if page.listRowOf(id) != nil || strings.TrimSpace(kind) == "" {
		page.selectTicket(id)
		return
	}
	page.setCurrent(id)
	p := page.showViewFor(tickets.NormalizeKind(map[string]any{"kind": kind}))
	page.clearExcept(p)
	p.SetRecordID(id)
}

// reopenByID fetches the kind of a ticket the queue does not list and
// re-routes the current selection to that kind's view, so a link or a
// board activation still lands on the ticket's detail (state line, runs,
// comments) without adding a row to the queue. The fetch runs off the UI
// thread and lands through the page's queue; a fetch that fails, names no
// kind, or lands after the selection moved on changes nothing.
func (page *Tickets) reopenByID(id string) {
	cfg := appsettings.Load()
	endpoint, token := strings.TrimSpace(cfg.ServerURL), cfg.DataToken()
	if endpoint == "" || token == "" || id == "" {
		return
	}
	go func() {
		kind := fetchTicketKind(endpoint, token, id)
		if kind == "" {
			return
		}
		page.enqueue(func() {
			if page.currentID != id {
				return
			}
			page.openTicket(id, kind)
		})
	}()
}

// fetchTicketKind reads one ticket's kind by id — the routing authority
// for a ticket the queue never listed. "" on any failure, so the caller
// keeps whatever the selection already shows.
func fetchTicketKind(endpoint, token, id string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	raw, err := gql.New(endpoint, token).Execute(ctx,
		`query($id: ID!) { ticketsByID(id: $id) { id kind } }`, map[string]any{"id": id})
	if err != nil {
		return ""
	}
	var resp struct {
		Ticket *struct {
			Kind string `json:"kind"`
		} `json:"ticketsByID"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil || resp.Ticket == nil {
		return ""
	}
	return tickets.NormalizeKind(map[string]any{"kind": resp.Ticket.Kind})
}

// selectTicketRow drives the detail from the click event itself, carrying
// the clicked node: in source mode the tree clears its static root (Root()
// is nil) and pages rows through its visible list, so an id re-lookup can
// miss rows that are on screen. The event's Node holds the row already.
func (page *Tickets) selectTicketRow(ev inputs.RowActivated) {
	if ev.Node != nil && ev.Node.Record != nil {
		if id, _ := ev.Node.Record["id"].(string); id != "" {
			page.setCurrent(id)
			kind := tickets.NormalizeKind(ev.Node.Record)
			spec, _ := tickets.Lookup(kind)
			p := page.showViewFor(kind)
			page.clearExcept(p)
			page.maybeFetchFix(id, kind)
			if tickets.NeedsFetch(spec, kind) {
				// The event row is anchor-only; fetch the typed view.
				p.SetRecordID(id)
				return
			}
			p.SetRow(ev.Node.Record)
			return
		}
	}
	page.selectTicket(string(ev.Key))
}

// detailHost is the detail column hosting the bottom views.
func (page *Tickets) detailHost() *inputs.Container {
	host, _ := core.FindByID(page, "ticket-detail-body").(*inputs.Container)
	return host
}

// showViewFor resolves kind through the registry, ensures its view is in
// the detail column, shows it, and hides the rest. Views cache per spec
// kind so repeat selections reuse the instance (keeping focus/scroll) and
// record bindings stay attached.
func (page *Tickets) showViewFor(kind string) tickets.View {
	spec, ok := tickets.Lookup(kind)
	key := spec.Kind
	if page.views == nil {
		page.views = map[string]tickets.View{}
	}
	if !ok {
		// No view knows this kind: the base fallback renders, and a
		// re-read is due when the last attempt is old — a view file
		// saved after page mount otherwise never delivers.
		page.maybeReload()
	}
	if spec.Doc != nil {
		return page.descriptorView(key, spec)
	}
	if p, ok := page.views[key]; ok && p != nil {
		page.setViewVisible(p)
		page.viewKind = key
		return p
	}
	var p tickets.View
	switch key {
	case "*":
		if bt, _ := core.FindByID(page, "base-ticket").(*cards.BaseTicket); bt != nil {
			p = bt
		} else {
			p = cards.NewBaseTicket()
			if host := page.detailHost(); host != nil {
				host.AddChild(p.(core.Widget))
			}
		}
	default:
		if spec.New != nil {
			p = spec.New()
			if host := page.detailHost(); host != nil {
				host.AddChild(p.(core.Widget))
			}
		} else {
			return page.showViewFor("*")
		}
	}
	if p == nil {
		return page.showViewFor("*")
	}
	page.views[key] = p
	page.setViewVisible(p)
	page.viewKind = key
	return p
}

// descriptorView mounts (or reuses) the GlimmerView for a plugin-served
// view doc: the same view the plugins page renders, driven here by the
// tickets host controller. Ids mount prefixed per kind so the doc never
// collides with compiled siblings. A changed doc remounts; anything the
// doc names that the client can't build degrades inside the view.
func (page *Tickets) descriptorView(key string, spec tickets.Spec) tickets.View {
	if page.descDocs == nil {
		page.descDocs = map[string]*views.Doc{}
	}
	if p, ok := page.views[key]; ok && p != nil && page.descDocs[key] == spec.Doc {
		page.setViewVisible(p)
		page.viewKind = key
		return p
	}
	if page.ticketReg == nil {
		page.ticketReg = catalog.New()
		projectwidgets.RegisterAll(page.ticketReg)
	}
	if page.ticketScopes == nil {
		page.ticketScopes = map[string]*views.Scope{}
	}
	if old, ok := page.ticketScopes[key]; ok && old != nil {
		old.Close()
	}
	gv := cards.NewGlimmerView("desc-" + key)
	scope := views.NewScope(viewCommands(page), gv)
	page.configureTicketScope(scope)
	page.ticketScopes[key] = scope
	gv.SetViewSpec(prefixSpecDocs(spec, "desc-"+key+"/"), page.ticketReg, scope)
	if host := page.detailHost(); host != nil {
		host.AddChild(gv)
	}
	// A remount orphans the previous view's bindings; drop the old child
	// so dead scopes don't linger beside the new one.
	if old, ok := page.views[key]; ok && old != nil && old != tickets.View(gv) {
		if host := page.detailHost(); host != nil {
			if w, ok := old.(core.Widget); ok && w != nil {
				host.RemoveChild(w)
			}
		}
	}
	page.views[key] = gv
	page.descDocs[key] = spec.Doc
	page.setViewVisible(gv)
	page.viewKind = key
	return gv
}

// prefixSpecDocs prefixes a served spec's doc ids per kind so the doc
// never collides with compiled siblings — the multi-doc twin of
// views.PrefixIDs, covering the default doc and every state variant.
// Pure: the spec's docs are never mutated.
func prefixSpecDocs(spec tickets.Spec, prefix string) tickets.Spec {
	spec.Doc = views.PrefixIDs(spec.Doc, prefix)
	if len(spec.StateDocs) > 0 {
		variants := make(map[string]*views.Doc, len(spec.StateDocs))
		for state, doc := range spec.StateDocs {
			variants[state] = views.PrefixIDs(doc, prefix)
		}
		spec.StateDocs = variants
	}
	return spec
}

// currentView is the visible detail view, or nil before any selection
// has cached one.
func (page *Tickets) currentView() tickets.View {
	if page.views != nil {
		if p, ok := page.views[page.viewKind]; ok && p != nil {
			return p
		}
	}
	return nil
}

// setViewVisible shows p and hides every other cached view.
func (page *Tickets) setViewVisible(p tickets.View) {
	for _, q := range page.views {
		if q == nil {
			continue
		}
		if w, ok := q.(core.Widget); ok && w != nil {
			w.Base().SetVisible(q == p)
		}
	}
}

// clearExcept clears every cached view but keep, so a hidden view holds
// no stale ticket. Safe on nil keep (clears all).
func (page *Tickets) clearExcept(keep tickets.View) {
	for _, q := range page.views {
		if q == nil || q == keep {
			continue
		}
		q.SetRecordID("")
		q.SetRow(nil)
	}
}

// queueRows lists the rows the queue currently holds, in visible order. In
// source mode the tree pages through its visible list (the static root is
// nil); in static mode the visible list mirrors the root. Either way this
// is what the person is looking at, so routing and advancing read it —
// never staler than the list.
func (page *Tickets) queueRows() []*inputs.TreeNode {
	tree, ok := core.FindByID(page, "Tree1").(*inputs.Tree)
	if !ok {
		return nil
	}
	if vis := tree.VisibleNodes(); len(vis) > 0 {
		return vis
	}
	if root := tree.Root(); root != nil {
		return root.Children
	}
	return nil
}

// listRowOf returns the queue's anchor row for id, or nil when the table has
// not loaded it. The row carries what the tickets query selects (title, kind,
// people, state) — the authority for routing, never staler than the list.
func (page *Tickets) listRowOf(id string) map[string]any {
	for _, n := range page.queueRows() {
		if n == nil || n.Record == nil {
			continue
		}
		if rowID, _ := n.Record["id"].(string); rowID != "" && rowID == id {
			return n.Record
		}
	}
	return nil
}
