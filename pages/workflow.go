package pages

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/tickets"
	"example.com/garnish/app/workflowgraph"
	"example.com/omni/workflow"
	"github.com/ricochet2200/ariadne/layered"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"

	garnishcards "example.com/garnish/cards"
)

// Workflow is the ticket-workflow page: a kind's state machine drawn as a
// graph (states as cards, transitions as labeled edges) beside its gate
// board. Reads go through app/workflowgraph over the GraphQL tables, so the
// same page serves every plugin's kinds.
//
// **invariant:** graphID always names the graphs.Graph Build installed; SetGraph
// clears nodes and edges before reseeding, so a failed fetch leaves the last
// good diagram instead of a half workflow.
// **invariant:** kind is never empty — it defaults to "bugs" and the kind box
// writes it back on every change, so Refresh always queries something.
// **invariant:** live fetch results cross from the fetch goroutine to the UI
// thread through pending, applied by Update — never by mutating the widget
// tree off-thread.
// **invariant:** pendingFit defers framing to a frame where the graph has a
// measured size, so a diagram arranged while hidden still lands in view.
type Workflow struct {
	*core.BaseWidget
	kind string
	// templateID, when non-empty, selects a template-owned workflow
	// instead of a typed kind. The kind box carries it in a prefixed
	// machine value; FetchGraph takes it as its templateID argument.
	templateID string
	// nodeSizes pins each stamped state's node size across re-stamps
	// (max-rule: grow when content needs more, never shrink). Without
	// this every handler pick re-measures its card and the whole diagram
	// reflows around it.
	nodeSizes map[string]render.Size
	// graphData is the last drawn workflow: selection resolves cards
	// against it for the state panel (states, outgoing moves, names).
	// Stored rows are migrated once (no display mapping), so this is
	// also what findings and save validation read.
	graphData workflowgraph.Graph
	// findings is the last LintGraph pass over graphData: surfaced in
	// the status suffix by SetGraph.
	findings []workflowgraph.Finding
	// presence maps plugin name to liveness for the
	// unregistered-handler check; presenceOK false means the query
	// failed and the check is skipped, never guessed.
	presence   map[string]bool
	presenceOK bool
	// templateNames resolves template IDs to display names for the kind
	// box and status line; empty until the first live fetch provides it.
	templateNames map[string]string
	// panel edits the selected move's guard. Hidden with no selection;
	// gate badges on the diagram pick which move it shows.
	panel *garnishcards.WorkflowStatePanel
	// edgeGroups references the adornment group per transition ID, built
	// by buildEdgeGroups and oriented by orientEdgeGroups once positions
	// land. Rebuilt every SetGraph; unknown IDs read as nil.
	edgeGroups map[string]*inputs.ButtonGroup
	// edgeHalos references the drop-halo wrapper per transition ID,
	// built alongside edgeGroups. syncDropArming walks it to light
	// valid targets while a drag is active.
	edgeHalos map[string]*dropHalo
	// stateCards references the stamped card per state ID, rebuilt
	// every SetGraph. Cards accept foreign outcome drops (reroute onto
	// the card), so syncDropArming walks this too.
	stateCards map[string]*garnishcards.WorkflowStateCard
	// outcomeTargets is the move adjacency per origin state ID: the
	// states its outcomes may reroute onto. An outcome only reroutes
	// along an existing move, so cards arm and accept for connected
	// origins exclusively. Rebuilt every SetGraph.
	outcomeTargets map[string]map[string]bool
	// dragHinted tracks whether the drag-start status hint is up: the
	// rising edge of an outcome drag narrates it, the falling edge
	// clears the flag (a commit overwrites the line itself with
	// Saving…/Saved, so no restore is needed).
	dragHinted bool
	pending    chan graphResult
	pendingFit bool
}

// graphResult carries one completed live fetch back to the UI thread.
// note, when non-empty, replaces the status line instead of the
// state/transition counts — save confirmations and errors. workflows, when
// non-nil, refreshes the kind box before the graph draws; names resolves
// template IDs to display names in the same pass (best-effort: absent
// names fall back to id tags).
type graphResult struct {
	graph      workflowgraph.Graph
	err        error
	note       string
	workflows  []workflowgraph.WorkflowID
	names      map[string]string
	presence   map[string]bool
	presenceOK bool
}

// NewWorkflow builds the Workflow page: installs the designer layout,
// seeds the sample diagram so the page paints offline, and wires Refresh
// plus the kind box to the live fetch.
func NewWorkflow() *Workflow {
	w := &Workflow{BaseWidget: core.NewBaseWidget("workflow"), kind: "bugs", pending: make(chan graphResult, 1)}
	w.Build()
	// The diagram canvas follows the Surface token rather than the
	// SurfaceDim default graphs ship with.
	if gr := w.graph(); gr != nil {
		gr.Fill = theme.TokenColor(theme.ColorSurface)
		// Waypoint gestures on (Alt+click adds, drag moves,
		// double-click deletes): session-only, for exercising the
		// router by hand. SetGraph reseeds every edge and
		// re-arranges, so points live until the next refresh —
		// nothing persists them, matching node positions on this
		// page (only nodeSizes survives, in memory).
		gr.WaypointsEditable = true
	}
	w.wire()
	// The state panel is declared in Build inside workflow-state-host,
	// hidden until a selection picks a state.
	w.panel, _ = core.FindByID(w, "workflowStatePanel").(*garnishcards.WorkflowStatePanel)
	if w.panel == nil {
		w.panel = garnishcards.NewWorkflowStatePanel() // Build's tree lost the panel: keep handlers safe
	}
	w.panel.SetStretch(1, 1)
	w.panel.OnGuardChanged = func(transitionID, guard string) {
		w.onStateGuardChanged(transitionID, guard)
	}
	w.panel.OnRoutesChanged = func(stateID string, routes []workflowgraph.Route, fallback string) {
		w.onRoutesChanged(stateID, routes, fallback)
	}
	w.SetGraph(SampleWorkflowGraph(), "sample — pick Refresh for the live workflow")
	return w
}

// wire connects the toolbar controls to the live fetch. Refresh re-queries
// the kind in the box; changing the kind re-queries at once; appearing
// re-queries so a tab revisit heals a fetch that failed while hidden.
func (w *Workflow) wire() {
	if btn, ok := core.FindByID(w, "workflow-refresh").(*inputs.Button); ok && btn != nil {
		btn.SubscribeClicked(func() { w.Refresh() })
		// The icon-only Refresh carries its name as a plain hover
		// tooltip. Tooltips anchor in code (AttachToolTip has no
		// catalog constructor, so Build cannot declare it) — the same
		// one-liner the theme page uses for its row tips.
		if bar, ok := core.FindByID(w, "workflow-toolbar").(*core.BaseWidget); ok && bar != nil {
			bar.AddChild(inputs.AttachToolTip(btn, "Refresh"))
		}
	}
	if kind, ok := core.FindByID(w, "workflow-kind").(*inputs.ComboBox); ok && kind != nil {
		// The designer seeds ["bugs"]; the registry owns the offline
		// truth and the first fetch merges live workflows over it (see
		// Update), so re-list here instead of trusting Build. Autocomplete
		// keeps the list filterable and lets an unlisted slug through — a
		// kind with a workflow but no registered panel still draws.
		kind.SetOptionPairs(kindBoxPairs(workflowgraph.MergeWorkflows(tickets.WorkflowKindOptions(), nil), nil))
		kind.SetComboVariant(inputs.ComboAutocomplete)
		kind.SetValue(w.kind)
		kind.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			if sel := workflowgraph.ParseWorkflowValue(ev.Value); sel != (workflowgraph.WorkflowID{}) {
				w.kind, w.templateID = sel.Kind, sel.TemplateID
				w.Refresh()
			}
		})
	}
	if gr := w.graph(); gr != nil {
		gr.SubscribeSelectionChanged(func(ids []string) { w.onGraphSelection(ids) })
	}
	w.OnAppear = func() { w.Refresh() }
}

// onGraphSelection loads the selected card's moves into the side
// panel for guard editing. An empty selection (or an unknown node)
// hides the panel; gate badges on the moves pick the guard to edit.
func (w *Workflow) onGraphSelection(ids []string) {
	if len(ids) == 0 || w.panel == nil {
		w.hidePanel()
		return
	}
	st, ok := w.graphData.States[ids[0]]
	if !ok {
		w.hidePanel()
		return
	}
	var outgoing []workflowgraph.Transition
	for _, tr := range w.graphData.Edges {
		if tr.From == st.Name {
			outgoing = append(outgoing, tr)
		}
	}
	var states []workflowgraph.State
	for _, s := range w.graphData.States {
		states = append(states, s)
	}
	sort.Slice(states, func(i, j int) bool { return states[i].Name < states[j].Name })
	w.panel.SetWorkflowState(st, outgoing, states)
	w.showStatePanel(true)
}

// showStatePanel toggles the side column between the state panel host and
// the pick hint. The panel itself stays visible; its host carries the
// visibility so the declared tree never moves.
func (w *Workflow) showStatePanel(show bool) {
	if host := core.FindByID(w, "workflow-state-host"); host != nil {
		host.Base().SetVisible(show)
	}
	if hint, ok := core.FindByID(w, "workflow-side-hint").(*inputs.Label); ok && hint != nil {
		hint.SetVisible(!show)
	}
}

// hidePanel clears the side detail. Nil-tolerated before construction.
func (w *Workflow) hidePanel() {
	w.showStatePanel(false)
}

// graph returns the page's diagram widget, or nil when Build's tree is gone.
func (w *Workflow) graph() *graphs.Graph {
	g, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	return g
}

// setStatus writes the toolbar status line. Wrap is on so a long error
// breaks into lines instead of painting over itself.
func (w *Workflow) setStatus(msg string) {
	if lbl, ok := core.FindByID(w, "workflow-status").(*inputs.Label); ok && lbl != nil {
		lbl.Wrap = true
		lbl.SetText(msg)
		lbl.Repaint()
	}
}

// SetGraph redraws the page from g: one card per state, one labeled edge
// per transition, gate badges on every move. note seeds the status
// line, replaced by the state/transition counts when non-empty.
func (w *Workflow) SetGraph(g workflowgraph.Graph, note string) {
	gr := w.graph()
	if gr == nil {
		return
	}
	for _, e := range gr.Edges() {
		gr.RemoveEdge(e.EdgeID)
	}
	for _, n := range gr.Nodes() {
		gr.RemoveNode(n.NodeID)
	}
	// The redraw replaces every card, so any selection (and its panel)
	// is stale from here on; keep the data for the next selection.
	// Cards, spine, and panel read the stored rows directly: the rows
	// are migrated once, so no display mapping papers over drift.
	var presence map[string]bool
	if w.presenceOK {
		presence = w.presence
	}
	w.findings = workflowgraph.LintGraph(g, presence)
	w.graphData = g
	w.hidePanel()
	w.stateCards = make(map[string]*garnishcards.WorkflowStateCard, len(g.States))
	byName := map[string]string{}
	names := make([]string, 0, len(g.States))
	for id, st := range g.States {
		names = append(names, id)
		_ = st
	}
	sort.Strings(names)
	options := workflowgraph.HandlerOptions(g)
	executorOptions := workflowgraph.ExecutorOptions(g)
	modelOptions := workflowgraph.ModelOptions(g)
	for _, id := range names {
		st := g.States[id]
		byName[st.Name] = id
		card := stampStateCard(stateRow(st))
		card.SetHandlerOptions(options)
		card.SetExecutorOptions(executorOptions)
		card.SetModelOptions(modelOptions)
		card.OnHandlerChanged = w.onStateHandlerChanged
		card.OnBindingFieldChanged = w.onStateBindingFieldChanged
		// Cards accept foreign outcome drops: reroute onto the card
		// itself, so a state with a single outgoing edge still has
		// somewhere to receive a badge. Acceptance is scoped to
		// connected origins (see outcomeTargets below); the closure
		// reads the map at drop time, so rebuilds never go stale.
		card.OnOutcomeDrop = w.commitOutcomeDrop
		cardID := id
		card.AcceptOutcome = func(origin string) bool {
			return w.outcomeTargets[origin][cardID]
		}
		w.stateCards[id] = card
		nw, nh := w.nodeSizeFor(id, card)
		_ = gr.AddNode(&graphs.GraphNode{NodeID: id, Widget: card, W: nw, H: nh})
	}
	for _, tr := range g.Edges {
		from, ok1 := byName[tr.From]
		to, ok2 := byName[tr.To]
		if !ok1 || !ok2 {
			continue
		}
		// Edges carry no labels: the move name adds nothing the badges
		// don't already say (outcome chips name their routing, the
		// shield marks guarded moves), so routes draw as pure topology.
		_ = gr.AddEdge(&graphs.GraphEdge{
			EdgeID: tr.ID,
			FromID: from, ToID: to,
			Style:        graphs.EdgeOrthogonal,
			TargetMarker: graphs.MarkerArrow,
		})
	}
	// Move adjacency per origin: an outcome only reroutes along an
	// existing move, so this scopes card acceptance, arming, and the
	// commit guard below. Self-moves count when the graph declares
	// them; the card's own-state exclusion still applies on top.
	w.outcomeTargets = make(map[string]map[string]bool, len(g.States))
	for _, tr := range g.Edges {
		from, ok1 := byName[tr.From]
		to, ok2 := byName[tr.To]
		if !ok1 || !ok2 {
			continue
		}
		if w.outcomeTargets[from] == nil {
			w.outcomeTargets[from] = map[string]bool{}
		}
		w.outcomeTargets[from][to] = true
	}
	w.buildEdgeGroups(g, gr, workflowgraph.EdgeOutcomes(g))
	// The page hardcodes the flow profile: the spine runs from the default
	// state to the successful end state, everything else draws as
	// appendages. Knowable at dev time, so no UI — see spineIDs.
	gr.AutoArrange(layered.Options{Spine: spineIDs(g)})
	w.orientEdgeGroups(g, gr)
	w.pendingFit = true
	var base string
	switch {
	case len(g.States) == 0:
		if note != "" {
			base = note + " — no workflow yet for this kind."
		} else {
			base = "No workflow yet for this kind."
		}
	case note != "":
		base = fmt.Sprintf("%s — %d states · %d transitions", note, len(g.States), len(g.Edges))
	default:
		base = fmt.Sprintf("%d states · %d transitions", len(g.States), len(g.Edges))
	}
	if len(w.findings) > 0 {
		base += " · " + workflowgraph.FindingsSummary(w.findings)
	}
	w.setStatus(base)
}

// stateCardBindings is the state→card mapping in binding form: the same
// RecordFieldBinding shape a graph dataset persists, so this page and a
// future ConfigureGraph-bound workflow agree on what feeds the card. The
// columns are stateRow's keys below.
var stateCardBindings = []models.RecordFieldBinding{
	{Target: "state-card", Field: "Title", Column: "name"},
	{Target: "state-card", Field: "Category", Column: "category"},
	{Target: "state-card", Field: "ActorKind", Column: "kind"},
	{Target: "state-card", Field: "Handler", Column: "handler"},
	{Target: "state-card", Field: "StateID", Column: "id"},
}

// stateRow projects a workflow state to the record row the node template
// binds: the fetch shape, so stamping reads data, never structs.
func stateRow(st workflowgraph.State) map[string]any {
	return map[string]any{
		"id": st.ID, "name": st.Name, "category": st.Category, "kind": st.Kind,
		"handler": st.Handler, "executor": st.Executor, "model": st.Model, "level": st.Level,
	}
}

// nodeSizeFor pins a state's node size: the fresh card measured the way
// AutoArrange measures (capped 1024×1024), widened to the cached size
// when the cache is bigger. Cards only ever settle — content edits that
// shrink (a picked row replacing the picker) keep the known size instead
// of reflowing the diagram; genuine growth still reflows once, then pins.
func (w *Workflow) nodeSizeFor(id string, card *garnishcards.WorkflowStateCard) (int, int) {
	m := card.Measure(render.Constraints{MaxW: 1024, MaxH: 1024})
	if prev, ok := w.nodeSizes[id]; ok {
		if prev.W > m.W {
			m.W = prev.W
		}
		if prev.H > m.H {
			m.H = prev.H
		}
	}
	if w.nodeSizes == nil {
		w.nodeSizes = map[string]render.Size{}
	}
	w.nodeSizes[id] = m
	return m.W, m.H
}

// stampStateCard stamps the node template for one state row: a fresh
// WorkflowStateCard with the bindings applied through the same
// property-addressed path generated bindings emit. A missing column feeds
// nothing — the card degrades to its static chrome rather than failing
// the whole diagram.
func stampStateCard(row map[string]any) *garnishcards.WorkflowStateCard {
	card := garnishcards.NewWorkflowStateCard()
	for _, b := range stateCardBindings {
		v, ok := row[b.Column].(string)
		if !ok {
			continue
		}
		_ = databinding.SetWidgetField(card, "WorkflowStateCard", b.Field, v)
	}
	if v, ok := row["executor"].(string); ok {
		card.SetExecutor(v)
	}
	if v, ok := row["model"].(string); ok {
		card.SetModel(v)
	}
	if v, ok := row["level"].(int); ok {
		card.SetLevel(v)
	}
	return card
}

// spineStart picks the backbone start: a sourceless state. Ties break
// by state name (then id), so the pick is stable across runs.
func spineStart(g workflowgraph.Graph) string {
	var cands []string
	incoming := map[string]bool{}
	for _, tr := range g.Edges {
		incoming[tr.To] = true
	}
	for id, st := range g.States {
		if !incoming[st.Name] {
			cands = append(cands, id)
		}
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool {
		if g.States[cands[i]].Name != g.States[cands[j]].Name {
			return g.States[cands[i]].Name < g.States[cands[j]].Name
		}
		return cands[i] < cands[j]
	})
	return cands[0]
}

// spineEnd picks the backbone end from BFS depths: a done-category human
// state (else any done state) farthest from the start, ties by state
// name (then id). Depth beats arrival order so dismiss sinks — shallow
// by nature — lose to the success terminal even when both qualify.
func spineEnd(g workflowgraph.Graph, dist map[string]int) string {
	best := ""
	bestDepth := -1
	consider := func(id string, st workflowgraph.State, humanOK bool) {
		if st.Category != "done" {
			return
		}
		if humanOK && st.Kind != "human" {
			return
		}
		d, ok := dist[st.Name]
		if !ok {
			return
		}
		if best == "" || d > bestDepth ||
			(d == bestDepth && (st.Name < g.States[best].Name ||
				(st.Name == g.States[best].Name && id < best))) {
			best, bestDepth = id, d
		}
	}
	for id, st := range g.States {
		consider(id, st, true)
	}
	if best == "" {
		for id, st := range g.States {
			consider(id, st, false)
		}
	}
	return best
}

// spineIDs returns the workflow's main path in order: the default state's
// shortest directed path to the successful end state. The start is the
// entry state (a sourceless state, preferring the legacy initial marker
// when present); the end is the done-category human state farthest from
// the start — the success terminal sits deep while dismiss sinks sit
// shallow, so the backbone tracks success instead of a dismiss shortcut.
// Every choice is name-ordered: map iteration order must never leak into
// layout, which otherwise flaps run to run. Empty when no such path
// exists, and the layout behaves as if there were no spine.
func spineIDs(g workflowgraph.Graph) []string {
	start := spineStart(g)
	if start == "" {
		return nil
	}
	// BFS shortest directed paths, transitions keyed by state name. Runs
	// to completion (no early break): the end pick needs every depth.
	adj := map[string][]string{}
	for _, tr := range g.Edges {
		adj[tr.From] = append(adj[tr.From], tr.To)
	}
	startName := g.States[start].Name
	dist := map[string]int{startName: 0}
	prev := map[string]string{startName: ""}
	queue := []string{startName}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, nx := range adj[cur] {
			if _, seen := prev[nx]; !seen {
				prev[nx] = cur
				dist[nx] = dist[cur] + 1
				queue = append(queue, nx)
			}
		}
	}
	end := spineEnd(g, dist)
	if end == "" || start == end {
		return nil
	}
	endName := g.States[end].Name
	if _, ok := prev[endName]; !ok {
		return nil
	}
	var names []string
	for cur := endName; cur != ""; cur = prev[cur] {
		names = append([]string{cur}, names...)
	}
	byName := map[string]string{}
	for id, st := range g.States {
		byName[st.Name] = id
	}
	var out []string
	for _, n := range names {
		id, ok := byName[n]
		if !ok {
			return nil
		}
		out = append(out, id)
	}
	return out
}

// kindBoxPairs renders merged workflows as box options: machine values
// for routing, display names for labels (template ids resolve through
// names, falling back to id tags).
func kindBoxPairs(ids []workflowgraph.WorkflowID, names map[string]string) []inputs.ComboOption {
	out := make([]inputs.ComboOption, 0, len(ids))
	for _, id := range ids {
		out = append(out, inputs.ComboOption{Value: id.Value(), Label: id.DisplayName(names)})
	}
	return out
}

// setKindOptions refreshes the kind box from live workflows merged over
// the registry, preserving the current selection by machine value.
func (w *Workflow) setKindOptions(flows []workflowgraph.WorkflowID, names map[string]string) {
	box, ok := core.FindByID(w, "workflow-kind").(*inputs.ComboBox)
	if !ok || box == nil {
		return
	}
	cur := box.Value()
	if cur == "" {
		cur = workflowgraph.WorkflowID{Kind: w.kind, TemplateID: w.templateID}.Value()
	}
	w.templateNames = names
	box.SetOptionPairs(kindBoxPairs(workflowgraph.MergeWorkflows(tickets.WorkflowKindOptions(), flows), names))
	box.SetValue(cur)
}

// onStateHandlerChanged persists one card's handler pick, then
// re-fetches so the diagram converges on the stored value. Network runs
// off-thread; the result lands through pending like every fetch. A save
// failure surfaces in the status line and leaves the diagram alone.
func (w *Workflow) onStateHandlerChanged(stateID, handler string) {
	client := gql.ClientFromAppSettings()
	query := func(ctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
		return client.Execute(ctx, doc, vars)
	}
	// A card pick writes the handler alone: validate it against the
	// stored policy with outcomes preserved, so clearing the handler
	// on an automated state blocks here instead of stranding tickets.
	if st, ok := w.graphData.States[stateID]; ok {
		proposed := workflowgraph.BindingOf(st)
		proposed.Handler = handler
		if blocks, _ := workflowgraph.ValidateStateBinding(w.graphData, stateID, proposed); len(blocks) > 0 {
			w.setStatus("Save blocked: " + strings.Join(blocks, "; "))
			return
		}
	}
	w.setStatus("Saving handler…")
	kind, templateID := w.kind, w.templateID
	go func() {
		if err := workflowgraph.SetStateHandler(context.Background(), query, stateID, handler); err != nil {
			w.pending <- graphResult{note: "Save handler failed: " + err.Error()}
			return
		}
		g, err := workflowgraph.FetchGraph(context.Background(), query, kind, templateID)
		if err != nil {
			w.pending <- graphResult{note: "Saved — refresh failed: " + err.Error()}
			return
		}
		w.pending <- graphResult{graph: g, note: "Saved handler."}
	}()
}

// bindingFieldPatch builds the save patch for one card executor/model/level
// pick: the stored policy with only that field set, so the persist
// carries the full policy the diagram holds while the edit itself names
// one field. Unknown fields report false. The query-func seam below
// persists the result; tests drive it without the network.
func (w *Workflow) bindingFieldPatch(stateID, field, value string) (workflowgraph.StateBinding, bool) {
	var b workflowgraph.StateBinding
	if st, ok := w.graphData.States[stateID]; ok {
		b = workflowgraph.BindingOf(st)
	}
	switch field {
	case "executor":
		b.Executor = value
		return b, true
	case "model":
		b.Model = value
		return b, true
	case "level":
		// "" is the ticket's own level (sent as null); else 1 to 4.
		if value == "" {
			b.Level, b.ClearLevel = 0, true
			return b, true
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 4 {
			return workflowgraph.StateBinding{}, false
		}
		b.Level, b.ClearLevel = n, false
		return b, true
	default:
		return workflowgraph.StateBinding{}, false
	}
}

// saveBindingField persists one executor/model pick through
// workflowgraph.SetStateBinding, carrying the stored policy with only
// that field changed. The query func is injected so tests drive the
// patch without the network; the card callback uses the live client.
func (w *Workflow) saveBindingField(q workflowgraph.QueryFunc, stateID, field, value string) error {
	b, ok := w.bindingFieldPatch(stateID, field, value)
	if !ok {
		return fmt.Errorf("unknown binding field %q", field)
	}
	return workflowgraph.SetStateBinding(context.Background(), q, stateID, b)
}

// onStateBindingFieldChanged persists one card's executor or model pick,
// then re-fetches so the diagram converges on the stored value —
// mirroring onStateHandlerChanged. Network runs off-thread; the result
// lands through pending like every fetch.
func (w *Workflow) onStateBindingFieldChanged(stateID, field, value string) {
	if field != "executor" && field != "model" && field != "level" {
		w.setStatus("Save failed: unknown binding field " + field)
		return
	}
	client := gql.ClientFromAppSettings()
	query := func(ctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
		return client.Execute(ctx, doc, vars)
	}
	w.setStatus("Saving " + field + "…")
	kind, templateID := w.kind, w.templateID
	go func() {
		if err := w.saveBindingField(query, stateID, field, value); err != nil {
			w.pending <- graphResult{note: "Save " + field + " failed: " + err.Error()}
			return
		}
		g, err := workflowgraph.FetchGraph(context.Background(), query, kind, templateID)
		if err != nil {
			w.pending <- graphResult{note: "Saved — refresh failed: " + err.Error()}
			return
		}
		w.pending <- graphResult{graph: g, note: "Saved " + field + "."}
	}()
}

// onStateBindingChanged persists one edge-group reroute (full edited
// policy), then re-fetches so the diagram converges on the stored
// off-thread shape as onStateHandlerChanged.
func (w *Workflow) onStateBindingChanged(stateID string, b workflowgraph.StateBinding) {
	client := gql.ClientFromAppSettings()
	query := func(ctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
		return client.Execute(ctx, doc, vars)
	}
	// Blocks refuse the save with names; warnings ride along as
	// status text on the success note — the operator may be
	// mid-repair and the status suffix keeps the row either way.
	if blocks, _ := workflowgraph.ValidateStateBinding(w.graphData, stateID, b); len(blocks) > 0 {
		w.setStatus("Save blocked: " + strings.Join(blocks, "; "))
		return
	}
	_, warns := workflowgraph.ValidateStateBinding(w.graphData, stateID, b)
	savedNote := "Saved."
	if len(warns) > 0 {
		savedNote = "Saved with warnings: " + strings.Join(warns, "; ")
	}
	w.setStatus("Saving…")
	kind, templateID := w.kind, w.templateID
	go func() {
		if err := workflowgraph.SetStateBinding(context.Background(), query, stateID, b); err != nil {
			w.pending <- graphResult{note: "Save failed: " + err.Error()}
			return
		}
		g, err := workflowgraph.FetchGraph(context.Background(), query, kind, templateID)
		if err != nil {
			w.pending <- graphResult{note: "Saved — refresh failed: " + err.Error()}
			return
		}
		w.pending <- graphResult{graph: g, note: savedNote}
	}()
}

// onStateGuardChanged persists one inline guard save, then re-fetches so
// the panel converges on the stored guard. Same off-thread shape as the
// policy save.
func (w *Workflow) onStateGuardChanged(transitionID, guard string) {
	client := gql.ClientFromAppSettings()
	query := func(ctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
		return client.Execute(ctx, doc, vars)
	}
	w.setStatus("Saving guard…")
	kind, templateID := w.kind, w.templateID
	go func() {
		if err := workflowgraph.SetTransitionGuard(context.Background(), query, transitionID, guard); err != nil {
			w.pending <- graphResult{note: "Save guard failed: " + err.Error()}
			return
		}
		g, err := workflowgraph.FetchGraph(context.Background(), query, kind, templateID)
		if err != nil {
			w.pending <- graphResult{note: "Saved guard — refresh failed: " + err.Error()}
			return
		}
		w.pending <- graphResult{graph: g, note: "Saved guard."}
	}()
}

// onRoutesChanged persists one routing-table save: the state's routes and
// required fallback merged into its stored binding, then re-fetches so the
// diagram converges on the stored table. Same off-thread shape as the
// policy and guard saves.
func (w *Workflow) onRoutesChanged(stateID string, routes []workflowgraph.Route, fallback string) {
	st, ok := w.graphData.States[stateID]
	if !ok {
		w.setStatus("Save routing failed: unknown state — refresh before saving")
		return
	}
	b := workflowgraph.BindingOf(st)
	b.Routes = append([]workflowgraph.Route(nil), routes...)
	b.Fallback = fallback
	client := gql.ClientFromAppSettings()
	query := func(ctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
		return client.Execute(ctx, doc, vars)
	}
	if blocks, _ := workflowgraph.ValidateStateBinding(w.graphData, stateID, b); len(blocks) > 0 {
		w.setStatus("Save blocked: " + strings.Join(blocks, "; "))
		return
	}
	_, warns := workflowgraph.ValidateStateBinding(w.graphData, stateID, b)
	savedNote := "Saved routing."
	if len(warns) > 0 {
		savedNote = "Saved routing with warnings: " + strings.Join(warns, "; ")
	}
	w.setStatus("Saving routing…")
	kind, templateID := w.kind, w.templateID
	go func() {
		if err := workflowgraph.SetStateBinding(context.Background(), query, stateID, b); err != nil {
			w.pending <- graphResult{note: "Save routing failed: " + err.Error()}
			return
		}
		g, err := workflowgraph.FetchGraph(context.Background(), query, kind, templateID)
		if err != nil {
			w.pending <- graphResult{note: "Saved routing — refresh failed: " + err.Error()}
			return
		}
		w.pending <- graphResult{graph: g, note: savedNote}
	}()
}

// Refresh fetches the kind's live workflow in the background; the result
// lands through pending and is applied by Update on the UI thread. A query
// failure surfaces in the status line and leaves the current diagram alone
// — the page shows the error, never a half workflow.
func (w *Workflow) Refresh() {
	kind, templateID := w.kind, w.templateID
	if box, ok := core.FindByID(w, "workflow-kind").(*inputs.ComboBox); ok && box != nil {
		if sel := workflowgraph.ParseWorkflowValue(box.Value()); sel != (workflowgraph.WorkflowID{}) {
			kind, templateID = sel.Kind, sel.TemplateID
			w.kind, w.templateID = kind, templateID
		}
	}
	w.setStatus("Loading " + workflowgraph.WorkflowID{Kind: kind, TemplateID: templateID}.DisplayName(w.templateNames) + "…")
	client := gql.ClientFromAppSettings()
	query := func(ctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
		return client.Execute(ctx, doc, vars)
	}
	go func() {
		flows, _ := workflowgraph.FetchWorkflows(context.Background(), query)
		names, _ := workflowgraph.FetchWorkflowNames(context.Background(), query)
		// Presence is best-effort: when it fails the page draws
		// without the unregistered-handler check rather than
		// failing the whole refresh.
		presence, presenceErr := workflowgraph.FetchPluginPresence(context.Background(), query)
		g, err := workflowgraph.FetchGraph(context.Background(), query, kind, templateID)
		if err != nil {
			w.pending <- graphResult{err: err}
			return
		}
		res := graphResult{graph: g, workflows: flows, names: names}
		if presenceErr == nil {
			res.presence, res.presenceOK = presence, true
		}
		w.pending <- res
	}()
}

// Update applies completed live fetches and frames newly arranged diagrams
// once the graph has a measured size. A fetch resolving while the page is
// hidden still centres the first time it is shown. Edge frames are
// world-space: the graph seats each badge by its Clearance every draw,
// so Update runs no per-frame badge work — only drop arming, the
// pending-fetch drain and the deferred fit.
func (w *Workflow) Update() {
	// Valid drop targets light up while an outcome drag is active, so
	// the user can see where a release will land before committing.
	w.syncDropArming()
	select {
	case res := <-w.pending:
		if res.err != nil {
			w.setStatus("Workflow fetch failed: " + res.err.Error())
		} else if res.graph.States == nil {
			w.setStatus(res.note)
		} else {
			if res.workflows != nil {
				w.setKindOptions(res.workflows, res.names)
			}
			if res.workflows != nil || res.presenceOK {
				// Refresh result: presence rides along when its query
				// succeeded, unknown when it failed. Save-path results
				// carry neither and keep the last presence, so the
				// registration check doesn't flap off after every save.
				w.presence, w.presenceOK = res.presence, res.presenceOK
			}
			w.SetGraph(res.graph, res.note)
		}
	default:
	}
	if !w.pendingFit {
		return
	}
	gr := w.graph()
	if gr == nil || gr.Bounds().IsEmpty() {
		return
	}
	w.pendingFit = false
	gr.ZoomToFit(fitPadding)
}

// SampleWorkflowGraph is the canned bugs-like workflow the page paints
// offline and the shot harness renders: five states across the open →
// done arc with human, shared, plugin, and guarded edges so every roles
// text appears. Rows carry migrated values (no legacy kinds), so the
// page draws them directly with no display mapping.
func SampleWorkflowGraph() workflowgraph.Graph {
	states := map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "detected", Category: "open", Kind: "human"},
		"s2": {ID: "s2", Name: "confirmed", Category: "in_progress", Kind: "human"},
		"s3": {ID: "s3", Name: "fix_proposed", Category: "in_progress", Kind: "human"},
		"s4": {ID: "s4", Name: "implemented", Category: "done", Kind: "human"},
		"s5": {ID: "s5", Name: "dismissed", Category: "done", Kind: "human"},
	}
	edges := []workflowgraph.Transition{
		{ID: "t1", From: "detected", To: "confirmed", Name: "Confirm", Roles: []string{workflow.RoleKindHuman}},
		{ID: "t2", From: "confirmed", To: "fix_proposed", Name: "Propose", Roles: []string{workflow.RoleKindHuman, workflow.RoleKindPlugin}},
		{ID: "t3", From: "fix_proposed", To: "implemented", Name: "Apply", Roles: []string{workflow.RoleKindPlugin}, Guard: `v1:{"eq":["actor","mci"]}`},
		{ID: "t4", From: "confirmed", To: "dismissed", Name: "Auto-resolve", Roles: []string{workflow.RoleKindPlugin}},
		{ID: "t5", From: "detected", To: "dismissed", Name: "Withdraw", Roles: []string{workflow.RoleKindHuman}},
	}
	return workflowgraph.Graph{Kind: "bugs", States: states, Edges: edges}
}
