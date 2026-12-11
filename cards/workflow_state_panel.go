package cards

import (
	"fmt"
	"strings"

	"example.com/garnish/app/workflowgraph"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// WorkflowStatePanel edits one guard: the predicate on the move the
// operator picked through its gate badge on the diagram. Handler and
// supervision live elsewhere (the state card owns onEnter); this panel
// shows the selected move and its inline editor, saving through
// OnGuardChanged, plus below it the state's routing table through
// OnRoutesChanged. The static skeleton, the guard editor and both
// save/cancel footers live in workflow_state_panel.glimmer.go; the routes
// host fills here. Data is
// pushed (SetWorkflowState), never bound.
//
// The panel also edits the state's routing table below the guard: an
// ordered list of when → destination rows plus a required otherwise,
// saved through OnRoutesChanged. Routing answers a different question
// at a different moment than guards (where a finished handler lands,
// not whether a move may start), so the two stay separate sections.
//
// **invariant:** the panel never persists itself. Editors save through
// OnGuardChanged / OnRoutesChanged - the host writes and re-seeds.
type WorkflowStatePanel struct {
	*core.BaseWidget

	stateID    string
	stateName  string
	outgoing   []workflowgraph.Transition
	states     []workflowgraph.State
	byID       map[string]workflowgraph.State
	loaded     []workflowgraph.Route
	loadedFall string
	routes     []*routeDraft
	fallback   string
	fallbackEd *inputs.ComboBox
	// routeSrc is the stamped routes-host source: one item per routing
	// draft, in priority order. Add/delete/move ride precise source
	// deltas (surviving rows keep their live editors and focus); full
	// reseeds (state load, cancel) reload.
	routeSrc *routeRowsSource
	// routeKeySeq mints stable per-draft source keys; never reused, so
	// a reattached row cannot collide with a live one.
	routeKeySeq int
	// routeSeq mints per-row widget id suffixes; never reused, so a
	// rebuilt row cannot collide with a live one.
	routeSeq int

	// expandedGuard is the transition ID whose guard is open in the
	// inline editor; "" shows the pick hint.
	expandedGuard string

	// guardsHost holds the single declared guard editor; it is visible only
	// while a move is selected.
	guardsHost *inputs.Container
	// guardEd is the declared guard editor, reseeded for each selection.
	guardEd *inputs.RuleEditor
	// guardEdReady records that guardEd has taken its Full density and
	// message field (applied on the first selection).
	guardEdReady bool

	status *inputs.Label
	// title and help are the panel's two-line header: what is being
	// edited, and one line on what to do with it. Both follow the guard
	// selection (see refreshHeader).
	title, help *inputs.Label

	// OnGuardChanged fires when the inline guard editor saves: the
	// transition id plus the canonical guard text. The host persists
	// (workflowgraph.SetTransitionGuard) and re-seeds.
	OnGuardChanged func(transitionID, guard string)
	// OnRoutesChanged fires when the routing editor saves: the state id,
	// the ordered routes and the required fallback. The host merges them
	// into the state's binding and persists (SetStateBinding).
	OnRoutesChanged func(stateID string, routes []workflowgraph.Route, fallback string)
}

// routeDraft is one editable routing row: a when-predicate plus its
// destination state id, with the live widgets that edit them. Widgets
// are rebuilt only on full refresh (state load, cancel); add, delete
// and reorder move the row containers so in-progress edits elsewhere
// survive.
type routeDraft struct {
	when predicate.Node
	to   string
	// key is the draft's stable source identity: the stamped rows host
	// tracks rows by key across add/delete/move, so surviving rows keep
	// their live editors and focus.
	key  data.Key
	box  *core.BaseWidget
	ed   *inputs.RuleEditor
	dest *inputs.ComboBox
}

// NewWorkflowStatePanel constructs an empty panel. Nullary so the
// project-widget generator can palette-register it.
//
// The skeleton, the guard editor and both save/cancel footers are declared
// in workflow_state_panel.glimmer.go; this wires them. Data is pushed
// (SetWorkflowState), never bound.
func NewWorkflowStatePanel() *WorkflowStatePanel {
	p := &WorkflowStatePanel{BaseWidget: core.NewBaseWidget("workflowStatePanel")}
	p.Build()
	if fb, ok := core.FindByID(p, "panel-routes-fallback").(*inputs.ComboBox); ok && fb != nil {
		p.fallbackEd = fb
	}
	if lbl, ok := core.FindByID(p, "panel-status").(*inputs.Label); ok && lbl != nil {
		p.status = lbl
	}
	p.title, _ = core.FindByID(p, "panel-title").(*inputs.Label)
	p.help, _ = core.FindByID(p, "panel-help").(*inputs.Label)
	p.guardsHost, _ = core.FindByID(p, "panel-guards-host").(*inputs.Container)
	if ed, ok := core.FindByID(p, "panel-guard-ed").(*inputs.RuleEditor); ok && ed != nil {
		// Density and the denial-message field are not Build forms; they
		// are applied on the first selection (refreshGuards), never here.
		// The editor's GapMult and layout are declared in Build.
		p.guardEd = ed
	}
	p.refreshGuards()
	p.refreshOtherwiseCombo()
	return p
}

// SetWorkflowState loads a state's moves for guard editing, plus its
// routing table and the destination states for the routing picker. The
// guard selection resets — the operator picks a gate badge per edit —
// and the routing draft reseeds from the stored table. The declared guard
// editor reseeds for each selection; the routing section shows once a
// state is loaded.
func (p *WorkflowStatePanel) SetWorkflowState(st workflowgraph.State, outgoing []workflowgraph.Transition, states []workflowgraph.State) {
	p.stateID = st.ID
	p.stateName = prettyStateName(st.Name)
	p.outgoing = append([]workflowgraph.Transition(nil), outgoing...)
	p.states = append([]workflowgraph.State(nil), states...)
	p.byID = map[string]workflowgraph.State{}
	for _, s := range p.states {
		if _, dup := p.byID[s.ID]; !dup {
			p.byID[s.ID] = s
		}
	}
	p.loaded = append([]workflowgraph.Route(nil), st.Routes...)
	p.loadedFall = st.Fallback
	p.expandedGuard = ""
	if sec, ok := core.FindByID(p, "panel-routes-section").(*core.BaseWidget); ok && sec != nil {
		sec.SetVisible(true)
	}
	p.refreshGuards()
	p.resetRoutes()
	if sec, ok := core.FindByID(p, "panel-routes-section").(*core.BaseWidget); ok && sec != nil {
		sec.SetVisible(true)
	}
}

// ExpandGuard opens the declared guard editor for one of this state's
// transitions (by transition ID), for gate-badge clicks from the
// diagram. Unknown IDs are a no-op.
func (p *WorkflowStatePanel) ExpandGuard(transitionID string) {
	for _, tr := range p.outgoing {
		if tr.ID == transitionID {
			p.expandedGuard = transitionID
			p.refreshGuards()
			return
		}
	}
}

// refreshGuards shows the one selected guard: the header names the move,
// and the declared editor is reseeded from its stored guard. With nothing
// selected the guards host is hidden — the header carries the pick prompt.
func (p *WorkflowStatePanel) refreshGuards() {
	var sel *workflowgraph.Transition
	for i := range p.outgoing {
		if p.outgoing[i].ID == p.expandedGuard {
			tr := p.outgoing[i]
			sel = &tr
			break
		}
	}
	p.refreshHeader(sel)
	if p.guardsHost != nil {
		p.guardsHost.SetVisible(sel != nil)
	}
	if p.guardEd == nil {
		return
	}
	if sel == nil {
		return
	}
	if !p.guardEdReady {
		// Every RuleEditor re-render drops its previous rows without
		// unmounting them (glimmer), and a dropped row's theme hook keeps
		// the editor — and so the whole shell — reachable. A panel nobody
		// opens a guard in must re-render nothing, so the editor takes its
		// density and message field on the first selection.
		p.guardEd.SetVariant(inputs.RuleFull)
		p.guardEd.SetAllowMsg(true)
		p.guardEdReady = true
	}
	// Unparseable stored text seeds blank with a warning — saving then
	// overwrites it, explicitly.
	seed := predicate.Node{Op: predicate.OpEq}
	if strings.TrimSpace(sel.Guard) != "" {
		if n, err := predicate.Parse(sel.Guard, nil); err == nil {
			seed = n
		} else {
			p.setStatus("Stored guard didn't parse — saving overwrites it.")
		}
	}
	p.guardEd.SetSchema(p.guardSchema())
	p.guardEd.SetNode(seed)
}

// saveGuard fires OnGuardChanged for the selected move with the editor's
// canonical guard. Pending combo text flushes first, so what the operator
// sees is what gets saved.
func (p *WorkflowStatePanel) saveGuard() {
	if p.guardEd == nil || p.expandedGuard == "" {
		return
	}
	p.guardEd.CommitPendingText()
	if !p.guardEd.Complete() {
		p.setStatus("Name a field in every rule before saving the guard.")
		return
	}
	id := p.expandedGuard
	if p.OnGuardChanged != nil {
		p.OnGuardChanged(id, p.guardEd.Node().Canonical())
	}
	p.expandedGuard = ""
	p.setStatus("Saved guard — refreshing.")
}

// cancelGuard closes the editor without firing.
func (p *WorkflowStatePanel) cancelGuard() {
	p.expandedGuard = ""
	p.refreshGuards()
}

// refreshHeader writes the two-line header for the guard selection: the
// title names what is being edited, the helper line says what it does or
// what to do next. One line each, ellipsized (hover shows the rest).
func (p *WorkflowStatePanel) refreshHeader(sel *workflowgraph.Transition) {
	title, help := guardHeader(sel, p.stateName)
	if p.title != nil {
		p.title.SetText(title)
	}
	if p.help != nil {
		p.help.SetText(help)
	}
}

// guardHeader is the header text for each panel state: no move picked,
// an unguarded move, a guarded move.
func guardHeader(sel *workflowgraph.Transition, stateName string) (title, help string) {
	if sel == nil {
		if stateName == "" {
			return "Gates", "Pick a gate badge on the diagram to edit that move's guard."
		}
		return "Gates", "Pick a gate badge on a move out of " + stateName + " to edit its guard."
	}
	title = sel.Name + " → " + prettyStateName(sel.To)
	if strings.TrimSpace(sel.Guard) == "" {
		return title, "Unguarded: this move always runs. Add a condition to guard it."
	}
	return title, "Guarded: this move runs only when these conditions pass."
}

// saveCancelGroup is the panel's save/cancel footer: the shared SaveCancel
// variant (Outlined Cancel, spacer, Filled Save — labels fixed by the
// variant), Small and stretched so the spacer separates the pair. Members
// are id+"-cancel" and id+"-confirm".
func saveCancelGroup(id string, onCancel, onSave func()) *inputs.ButtonGroup {
	g := inputs.NewSaveCancelGroup(id, onCancel, onSave)
	g.SetSize(theme.ButtonSizeSmall)
	g.SetStretch(1, 0)
	return g
}

// guardSchema builds the ref provider for this state's guard editors:
// the curated guard namespace plus every ref already stored on this
// state's outgoing moves, so stored content never reads as invalid.
func (p *WorkflowStatePanel) guardSchema() predicate.Schema {
	guards := make([]string, 0, len(p.outgoing))
	for _, tr := range p.outgoing {
		if tr.Guard != "" {
			guards = append(guards, tr.Guard)
		}
	}
	return workflowgraph.GuardSchemaFor(guards)
}

// captionLabel builds a wrapped caption for dynamic hosts.
func captionLabel(id, text string) *inputs.Label {
	lbl := inputs.NewLabel(id, text)
	lbl.Typography = theme.UITextStyleCaption
	lbl.Wrap = true
	return lbl
}

// resetRoutes reseeds the routing draft from the loaded table and rebuilds
// the rows. Cancel lands here; structural edits (add/delete/move) shuffle
// live rows instead so in-progress edits elsewhere survive.
func (p *WorkflowStatePanel) resetRoutes() {
	p.routes = nil
	for _, r := range p.loaded {
		p.routeKeySeq++
		p.routes = append(p.routes, &routeDraft{
			key:  data.Key(fmt.Sprintf("route-%d", p.routeKeySeq)),
			when: routeNode(r.When),
			to:   r.To,
		})
	}
	p.fallback = p.loadedFall
	p.rebuildRouteRows()
}

// routeNode decodes a stored canonical When into an editor seed: blank on
// anything unparseable (saving then overwrites it, explicitly — same
// contract as the guard editor).
func routeNode(when string) predicate.Node {
	if n, err := predicate.Parse(strings.TrimSpace(when), nil); err == nil && strings.TrimSpace(when) != "" {
		return n
	}
	return predicate.Node{Op: predicate.OpEq}
}

// rebuildRouteRows replaces the rows host content from the draft: one row
// per route plus a refreshed otherwise combo. Only full reseeds (state
// load, cancel) come through here.
//
// The host is stamped: the reseed publishes Reload and the binding
// stamps one row per draft, so this owns no composition.
func (p *WorkflowStatePanel) rebuildRouteRows() {
	host, ok := core.FindByID(p, "panel-routes-host").(*inputs.Container)
	if !ok || host == nil {
		return
	}
	if p.routeSrc == nil {
		p.routeSrc = &routeRowsSource{}
		host.SetSource(p.routeSrc, p.routeItem)
	}
	p.routeSrc.Reseed(p.routes)
	// An empty host is not a collapsed control — hide it so it takes no
	// space until the first route exists.
	host.SetVisible(len(p.routes) > 0)
	p.refreshOtherwiseCombo()
}

// draftByKey resolves the live draft behind a stamped row key.
func (p *WorkflowStatePanel) draftByKey(key data.Key) *routeDraft {
	for _, d := range p.routes {
		if d.key == key {
			return d
		}
	}
	return nil
}

// routeRowItem is one stamped routes-host row: a routing draft tracked
// by its stable key.
type routeRowItem struct {
	key   data.Key
	draft *routeDraft
}

// routeRowsSource is the synchronous in-memory source behind a stamped
// routes host: reseeds reload wholesale, structural edits publish
// precise deltas, and pages resolve synchronously so a bound host
// populates during layout with no pump.
type routeRowsSource struct {
	items   []routeRowItem
	changes core.Publisher[data.Change[data.Row]]
}

// Changes is the broadcast point the binding subscribes to.
func (s *routeRowsSource) Changes() *core.Publisher[data.Change[data.Row]] {
	return &s.changes
}

// Page windows the priority-ordered drafts and invokes done
// synchronously. Total is the full draft count.
func (s *routeRowsSource) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if done == nil {
		return
	}
	total := len(s.items)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	rows := make([]data.Row, 0, end-offset)
	for _, it := range s.items[offset:end] {
		rows = append(rows, data.Row{Key: it.key, Label: "route"})
	}
	done(data.Page[data.Row]{Items: rows, Total: total}, nil)
}

// Reseed replaces the items from the draft table and reloads the
// binding: every row rebuilds, exactly like the old clear-and-refill.
func (s *routeRowsSource) Reseed(drafts []*routeDraft) {
	s.items = s.items[:0]
	for _, d := range drafts {
		s.items = append(s.items, routeRowItem{key: d.key, draft: d})
	}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
}

// Append stamps one draft at the end, leaving live rows untouched.
func (s *routeRowsSource) Append(d *routeDraft) {
	it := routeRowItem{key: d.key, draft: d}
	s.items = append(s.items, it)
	row := data.Row{Key: it.key, Label: "route"}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeInsert, Index: len(s.items) - 1, Key: it.key, Item: &row})
}

// Remove drops one draft's row, leaving survivors (and their editors)
// untouched.
func (s *routeRowsSource) Remove(d *routeDraft) {
	for i, it := range s.items {
		if it.key != d.key {
			continue
		}
		s.items = append(s.items[:i], s.items[i+1:]...)
		s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeRemove, Key: it.key})
		return
	}
}

// Move reorders one draft's row to position j (indexed pre-move, like
// the draft slice): a remove plus an insert under the same key, so the
// template reattaches the live row instead of rebuilding it.
func (s *routeRowsSource) Move(d *routeDraft, j int) {
	i := -1
	for k, it := range s.items {
		if it.key == d.key {
			i = k
			break
		}
	}
	if i < 0 {
		return
	}
	it := s.items[i]
	s.items = append(s.items[:i], s.items[i+1:]...)
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeRemove, Key: it.key})
	if j < 0 {
		j = 0
	}
	if j > len(s.items) {
		j = len(s.items)
	}
	s.items = append(s.items, routeRowItem{})
	copy(s.items[j+1:], s.items[j:])
	s.items[j] = it
	row := data.Row{Key: it.key, Label: "route"}
	s.changes.Publish(data.Change[data.Row]{Kind: data.ChangeInsert, Index: j, Key: it.key, Item: &row})
}

// seedDestCombo fills a destination picker from the state catalog,
// preserving a stored destination the catalog no longer names (legacy
// rows keep rendering instead of vanishing). SetValue syncs the committed
// value, the trigger display and the filter state together — poking
// Selected alone would leave the trigger showing stale text.
func (p *WorkflowStatePanel) seedDestCombo(cb *inputs.ComboBox, keep string) {
	pairs := p.destOptions(keep)
	cb.SetOptionPairs(pairs)
	cb.SetValue(keep)
}

// destOptions lists every known state (id value, display label) plus the
// stored destination when the catalog no longer names it.
func (p *WorkflowStatePanel) destOptions(keep string) []inputs.ComboOption {
	var out []inputs.ComboOption
	seen := map[string]bool{}
	for _, s := range p.states {
		if seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		out = append(out, inputs.ComboOption{Value: s.ID, Label: prettyStateName(s.Name)})
	}
	if keep != "" && !seen[keep] {
		out = append(out, inputs.ComboOption{Value: keep, Label: keep})
	}
	return out
}

// addRoute appends a blank routing row. Live rows are untouched, so
// in-progress edits elsewhere survive.
func (p *WorkflowStatePanel) addRoute() {
	host, ok := core.FindByID(p, "panel-routes-host").(*inputs.Container)
	if !ok || host == nil {
		return
	}
	p.ensureRouteSrc(host)
	p.routeKeySeq++
	r := &routeDraft{
		key:  data.Key(fmt.Sprintf("route-%d", p.routeKeySeq)),
		when: predicate.Node{Op: predicate.OpEq},
	}
	p.routes = append(p.routes, r)
	p.routeSrc.Append(r)
}

// ensureRouteSrc binds the routes host to its source (idempotent): the
// entry point for structural edits before the first full reseed.
func (p *WorkflowStatePanel) ensureRouteSrc(host *inputs.Container) {
	if p.routeSrc == nil {
		p.routeSrc = &routeRowsSource{}
		host.SetSource(p.routeSrc, p.routeItem)
	}
}

// deleteRoute drops one routing row. An empty table with a fallback is
// valid (everything lands on otherwise).
func (p *WorkflowStatePanel) deleteRoute(r *routeDraft) {
	host, ok := core.FindByID(p, "panel-routes-host").(*inputs.Container)
	if !ok || host == nil {
		return
	}
	p.ensureRouteSrc(host)
	for i, d := range p.routes {
		if d != r {
			continue
		}
		p.routeSrc.Remove(d)
		p.routes = append(p.routes[:i], p.routes[i+1:]...)
		host.SetVisible(len(p.routes) > 0)
		return
	}
}

// moveRoute reorders one routing row; order is priority (first match
// wins). The draft entry and its stamped row move together, so live
// rows keep their editors and focus.
func (p *WorkflowStatePanel) moveRoute(r *routeDraft, dir int) {
	host, ok := core.FindByID(p, "panel-routes-host").(*inputs.Container)
	if !ok || host == nil {
		return
	}
	p.ensureRouteSrc(host)
	i := -1
	for k, d := range p.routes {
		if d == r {
			i = k
			break
		}
	}
	j := i + dir
	if i < 0 || j < 0 || i >= len(p.routes) || j >= len(p.routes) {
		return
	}
	p.routeSrc.Move(r, j)
	p.routes = moveDraft(p.routes, i, j)
}

// moveDraft moves element i to position j in a draft slice, both indexed
// pre-move (removal shifts what follows down, so the slot is j).
func moveDraft(rs []*routeDraft, i, j int) []*routeDraft {
	r := rs[i]
	rs = append(rs[:i], rs[i+1:]...)
	if j > len(rs) {
		j = len(rs)
	}
	rs = append(rs, nil)
	copy(rs[j+1:], rs[j:])
	rs[j] = r
	return rs
}

// refreshOtherwiseCombo repopulates the fallback picker from the state
// catalog, keeping the draft fallback selected.
func (p *WorkflowStatePanel) refreshOtherwiseCombo() {
	if p.fallbackEd == nil {
		return
	}
	p.seedDestCombo(p.fallbackEd, p.fallback)
}

// saveRoutes validates the draft and fires it: every route needs a
// complete condition and a known destination, and otherwise is required.
// Editors flush pending trigger text first, so visible input always counts.
func (p *WorkflowStatePanel) saveRoutes() {
	routes := make([]workflowgraph.Route, 0, len(p.routes))
	for i, r := range p.routes {
		if r.ed == nil {
			continue
		}
		r.ed.CommitPendingText()
		n := r.ed.Node()
		to := ""
		if r.dest != nil {
			to = strings.TrimSpace(r.dest.Value())
		}
		if !routeWhenReady(n) || to == "" {
			p.setStatus(fmt.Sprintf("Route %d needs a complete condition and a destination.", i+1))
			return
		}
		if _, ok := p.byID[to]; !ok {
			p.setStatus(fmt.Sprintf("Route %d names an unknown destination — pick one from the list.", i+1))
			return
		}
		routes = append(routes, workflowgraph.Route{When: n.Canonical(), To: to})
	}
	fb := ""
	if p.fallbackEd != nil {
		p.fallbackEd.CommitPendingText()
		fb = strings.TrimSpace(p.fallbackEd.Value())
	}
	if _, ok := p.byID[fb]; !ok || fb == "" {
		p.setStatus("Otherwise needs a destination — a move always lands somewhere.")
		return
	}
	if p.OnRoutesChanged != nil {
		p.OnRoutesChanged(p.stateID, routes, fb)
	}
	p.setStatus("Saved routing — refreshing.")
}

// routeWhenReady reports whether a route predicate is committable: every
// leaf names a field and carries an operand for its operator. Presence
// checks (is set / is not set) need no value; everything else does.
func routeWhenReady(n predicate.Node) bool {
	ready := true
	var walk func(e predicate.Node)
	walk = func(e predicate.Node) {
		if !ready {
			return
		}
		switch e.Op {
		case predicate.OpAnd, predicate.OpOr:
			for _, a := range e.Args {
				walk(a)
			}
		case predicate.OpNot:
			if e.Arg == nil {
				ready = false
				return
			}
			walk(*e.Arg)
		case predicate.OpEmpty, predicate.OpNotEmpty:
			if strings.TrimSpace(e.Ref) == "" {
				ready = false
			}
		default:
			if strings.TrimSpace(e.Ref) == "" || !routeHasValue(e.Val) {
				ready = false
			}
		}
	}
	walk(n)
	return ready
}

// routeHasValue reports whether v carries an operand: non-blank text or a
// non-empty list. Mirrors the funnel's empty-means-no-filter contract.
func routeHasValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(t) != ""
	case []string:
		return len(t) > 0
	case []any:
		return len(t) > 0
	default:
		return true
	}
}

// setStatus writes the status line. Nil-tolerated before Build lookups.
func (p *WorkflowStatePanel) setStatus(msg string) {
	if p.status != nil {
		p.status.SetText(msg)
	}
}
