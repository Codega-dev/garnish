package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/workflowgraph"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// outcomeLeaf builds a result.outcome leaf for routing tests.
func outcomeLeaf(word string) predicate.Node {
	return predicate.Node{Op: predicate.OpEq, Ref: "result.outcome", Val: word}
}

func samplePanelState() (workflowgraph.State, []workflowgraph.Transition, []workflowgraph.State) {
	st := workflowgraph.State{
		ID: "st-fix", Name: "fix_proposed", Category: "in_progress", Kind: "plugin",
	}
	outgoing := []workflowgraph.Transition{
		{ID: "t1", From: "fix_proposed", To: "applied", Name: "Apply", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "fix_proposed", To: "changes_requested", Name: "Request changes", Roles: []string{"kind:human"}, Guard: `v2:{"op":"eq","ref":"actor.kind","val":"human","msg":"needs a person"}`},
	}
	states := []workflowgraph.State{
		{ID: "st-fix", Name: "fix_proposed"},
		{ID: "st-applied", Name: "applied"},
		{ID: "st-changes", Name: "changes_requested"},
		{ID: "st-dead", Name: "dead_letter"},
	}
	return st, outgoing, states
}

// TestWorkflowStatePanel_GuardSaveFiresCanonical drives the inline guard
// editor end to end: expand a guarded move, save, and the canonical guard
// text fires for that transition id.
func TestWorkflowStatePanel_GuardSaveFiresCanonical(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := samplePanelState()
	p.SetWorkflowState(st, outgoing, states)
	p.expandedGuard = "t2"
	p.refreshGuards()
	save, ok := core.FindByID(p, "panel-guard-confirm").(*inputs.Button)
	if !ok || save == nil {
		t.Fatal("expanded guard shows no save button")
	}
	var gotID, gotGuard string
	fired := false
	p.OnGuardChanged = func(transitionID, guard string) { fired = true; gotID = transitionID; gotGuard = guard }
	save.TriggerClick()
	if !fired {
		t.Fatal("guard save must fire OnGuardChanged")
	}
	if gotID != "t2" {
		t.Errorf("transition id = %q, want t2", gotID)
	}
	want := `v2:{"op":"eq","ref":"actor.kind","val":"human","msg":"needs a person"}`
	if gotGuard != want {
		t.Errorf("guard = %q, want canonical %q", gotGuard, want)
	}
}

// TestWorkflowStatePanel_GuardCancelCollapses checks cancel closes the
// editor without firing.
func TestWorkflowStatePanel_GuardCancelCollapses(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := samplePanelState()
	p.SetWorkflowState(st, outgoing, states)
	p.expandedGuard = "t2"
	p.refreshGuards()
	fired := false
	p.OnGuardChanged = func(string, string) { fired = true }
	cancel, ok := core.FindByID(p, "panel-guard-cancel").(*inputs.Button)
	if !ok || cancel == nil {
		t.Fatal("expanded guard shows no cancel button")
	}
	cancel.TriggerClick()
	if fired {
		t.Error("cancel must not fire")
	}
	if p.expandedGuard != "" {
		t.Error("cancel should collapse the editor")
	}
}

// TestWorkflowStatePanel_GuardHeader pins the two-line header for every
// panel state: no move picked asks for a gate badge on this state's moves,
// a guarded move names itself and says it runs only when the conditions
// pass, an unguarded one says it always runs. No raw guard JSON anywhere.
func TestWorkflowStatePanel_GuardHeader(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := samplePanelState()
	p.SetWorkflowState(st, outgoing, states)
	title, _ := core.FindByID(p, "panel-title").(*inputs.Label)
	help, _ := core.FindByID(p, "panel-help").(*inputs.Label)
	if title == nil || help == nil {
		t.Fatal("panel header labels missing")
	}
	if title.Text != "Gates" || !strings.Contains(help.Text, "gate badge") {
		t.Errorf("unpicked header = %q / %q, want Gates and the gate-badge prompt", title.Text, help.Text)
	}
	for _, tr := range outgoing {
		p.ExpandGuard(tr.ID)
		if !strings.Contains(title.Text, tr.Name) || !strings.Contains(title.Text, "→") {
			t.Errorf("%s: title = %q, want the move named", tr.ID, title.Text)
		}
		for _, tx := range []string{title.Text, help.Text} {
			if strings.Contains(tx, "v1:{") || strings.Contains(tx, "v2:{") {
				t.Errorf("raw guard JSON leaks into %q", tx)
			}
		}
		want := "Guarded:"
		if strings.TrimSpace(tr.Guard) == "" {
			want = "Unguarded:"
		}
		if !strings.HasPrefix(help.Text, want) {
			t.Errorf("%s: help = %q, want it to start %q", tr.ID, help.Text, want)
		}
	}
}

// TestWorkflowStatePanel_GuardSaveFlushesPendingText: filter text typed
// into the guard field picker without picking must not leak into the
// saved guard — save flushes (reverts) it first.
func TestWorkflowStatePanel_GuardSaveFlushesPendingText(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := samplePanelState()
	p.SetWorkflowState(st, outgoing, states)
	p.ExpandGuard("t2")
	// Combos materialize on draw (tree cells build lazily).
	p.Layout(render.Rect{X: 0, Y: 0, W: 320, H: 2000})
	p.Draw(canvas.NewCPUSurface(320, 2000))
	host, ok := core.FindByID(p, "panel-guards-host").(*inputs.Container)
	if !ok || host == nil {
		t.Fatal("guards host missing")
	}
	var field *inputs.ComboBox
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if cb, ok := w.(*inputs.ComboBox); ok && field == nil {
			field = cb
		}
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	walk(host)
	if field == nil {
		t.Fatal("no field picker in guard editor")
	}
	field.Trigger().SetText("zzz-no-such-field")
	save, ok := core.FindByID(p, "panel-guard-confirm").(*inputs.Button)
	if !ok || save == nil {
		t.Fatal("expanded guard shows no save button")
	}
	var gotGuard string
	p.OnGuardChanged = func(_, guard string) { gotGuard = guard }
	save.TriggerClick()
	want := `v2:{"op":"eq","ref":"actor.kind","val":"human","msg":"needs a person"}`
	if gotGuard != want {
		t.Errorf("guard = %q, want the committed predicate %q (pending filter text dropped)", gotGuard, want)
	}
}

// routedPanelState returns a state carrying two routes plus the sample
// moves, for routing tests.
func routedPanelState() (workflowgraph.State, []workflowgraph.Transition, []workflowgraph.State) {
	st, outgoing, states := samplePanelState()
	st.Routes = []workflowgraph.Route{
		{When: `v2:{"op":"eq","ref":"result.outcome","val":"failure"}`, To: "st-dead"},
		{When: `v2:{"op":"eq","ref":"result.outcome","val":"success"}`, To: "st-applied"},
	}
	st.Fallback = "st-changes"
	return st, outgoing, states
}

// TestWorkflowStatePanel_RoutesRenderFromState: stored routes render as
// rows in order with the fallback selected.
func TestWorkflowStatePanel_RoutesRenderFromState(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := routedPanelState()
	p.SetWorkflowState(st, outgoing, states)
	if len(p.routes) != 2 {
		t.Fatalf("routes = %d, want 2 rows from stored table", len(p.routes))
	}
	if p.routes[0].dest.Value() != "st-dead" || p.routes[1].dest.Value() != "st-applied" {
		t.Errorf("order wrong: %q %q", p.routes[0].dest.Value(), p.routes[1].dest.Value())
	}
	if p.fallbackEd == nil || p.fallbackEd.Value() != "st-changes" {
		t.Error("otherwise must show the stored fallback")
	}
}

// TestWorkflowStatePanel_RoutesSaveFiresPayload: add a route, fill it,
// save — the ordered payload plus fallback fires.
func TestWorkflowStatePanel_RoutesSaveFiresPayload(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := samplePanelState()
	p.SetWorkflowState(st, outgoing, states)
	add, ok := core.FindByID(p, "panel-route-add").(*inputs.Button)
	if !ok || add == nil {
		t.Fatal("no + route button")
	}
	add.TriggerClick()
	add.TriggerClick()
	if len(p.routes) != 2 {
		t.Fatalf("routes = %d, want 2 added rows", len(p.routes))
	}
	p.routes[0].ed.SetNode(outcomeLeaf("failure"))
	p.routes[0].dest.SetValue("st-dead")
	p.routes[1].ed.SetNode(outcomeLeaf("success"))
	p.routes[1].dest.SetValue("st-applied")
	p.fallbackEd.SetValue("st-changes")
	var gotID string
	var gotRoutes []workflowgraph.Route
	var gotFall string
	p.OnRoutesChanged = func(id string, rs []workflowgraph.Route, fb string) {
		gotID, gotRoutes, gotFall = id, rs, fb
	}
	save, ok := core.FindByID(p, "panel-routes-confirm").(*inputs.Button)
	if !ok || save == nil {
		t.Fatal("no save routing button")
	}
	save.TriggerClick()
	if gotID != "st-fix" {
		t.Errorf("state id = %q, want st-fix", gotID)
	}
	if len(gotRoutes) != 2 || gotRoutes[0].To != "st-dead" || gotRoutes[1].To != "st-applied" {
		t.Errorf("routes = %+v, want [dead applied]", gotRoutes)
	}
	if gotFall != "st-changes" {
		t.Errorf("fallback = %q, want st-changes", gotFall)
	}
}

// TestWorkflowStatePanel_RoutesSaveRequiresOtherwise: an empty fallback
// blocks the save — a move always lands somewhere.
func TestWorkflowStatePanel_RoutesSaveRequiresOtherwise(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := samplePanelState()
	p.SetWorkflowState(st, outgoing, states)
	fired := false
	p.OnRoutesChanged = func(string, []workflowgraph.Route, string) { fired = true }
	save, _ := core.FindByID(p, "panel-routes-confirm").(*inputs.Button)
	save.TriggerClick()
	if fired {
		t.Error("save with no fallback must not fire")
	}
}

// TestWorkflowStatePanel_RoutesSaveRequiresCompleteRows: a blank added
// row blocks the save instead of committing half a rule.
func TestWorkflowStatePanel_RoutesSaveRequiresCompleteRows(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := samplePanelState()
	p.SetWorkflowState(st, outgoing, states)
	add, _ := core.FindByID(p, "panel-route-add").(*inputs.Button)
	add.TriggerClick()
	fired := false
	p.OnRoutesChanged = func(string, []workflowgraph.Route, string) { fired = true }
	save, _ := core.FindByID(p, "panel-routes-confirm").(*inputs.Button)
	save.TriggerClick()
	if fired {
		t.Error("save with a blank row must not fire")
	}
}

// TestWorkflowStatePanel_RoutesDeleteAndMove: delete drops a row, move
// swaps priority (first match wins), cancel restores the stored table.
func TestWorkflowStatePanel_RoutesDeleteAndMove(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := routedPanelState()
	p.SetWorkflowState(st, outgoing, states)
	p.deleteRoute(p.routes[0])
	if len(p.routes) != 1 || p.routes[0].to != "st-applied" {
		t.Fatalf("after delete: %+v", p.routes)
	}
	p.addRoute()
	p.routes[1].ed.SetNode(outcomeLeaf("failure"))
	p.routes[1].dest.SetValue("st-dead")
	p.moveRoute(p.routes[1], -1)
	// Order reads live: the draft seeds rows at build; edits live in widgets.
	if p.routes[0].dest.Value() != "st-dead" || p.routes[1].dest.Value() != "st-applied" {
		t.Fatalf("after move: %q %q, want [dead applied]", p.routes[0].dest.Value(), p.routes[1].dest.Value())
	}
	cancel, _ := core.FindByID(p, "panel-routes-cancel").(*inputs.Button)
	cancel.TriggerClick()
	if len(p.routes) != 2 || p.routes[0].dest.Value() != "st-dead" {
		t.Errorf("after cancel: want stored [dead applied]")
	}
}
func layoutPanelForTest(t *testing.T) *WorkflowStatePanel {
	t.Helper()
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })
	p := NewWorkflowStatePanel()
	st, outgoing, states := samplePanelState()
	p.SetWorkflowState(st, outgoing, states)
	p.ExpandGuard("t2")
	p.Layout(render.Rect{X: 0, Y: 0, W: 320, H: 2000})
	return p
}

// leafBoxes collects visible childless widgets with their bounds. Hidden
// widgets (an error caption with nothing to say) correctly measure nothing.
func leafBoxes(x core.Widget) []struct {
	id string
	r  render.Rect
} {
	var out []struct {
		id string
		r  render.Rect
	}
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil || !w.Base().IsVisible() {
			return
		}
		if len(w.Children()) == 0 {
			out = append(out, struct {
				id string
				r  render.Rect
			}{w.ID(), w.Bounds()})
			return
		}
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	walk(x)
	return out
}

func rectsOverlap(a, b render.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

func rectContains(a, b render.Rect) bool {
	return a.X <= b.X && a.Y <= b.Y && a.X+a.W >= b.X+b.W && a.Y+a.H >= b.Y+b.H
}

// TestWorkflowStatePanel_LayoutHasNoOverlaps is the overlap-report
// regression: every leaf keeps a non-zero height and no two leaves paint
// over each other.
func TestWorkflowStatePanel_LayoutHasNoOverlaps(t *testing.T) {
	p := layoutPanelForTest(t)
	leaves := leafBoxes(p)
	if len(leaves) == 0 {
		t.Fatal("no leaves laid out")
	}
	for _, l := range leaves {
		if l.r.H < 12 {
			t.Errorf("leaf %s height = %d, want a non-collapsed control", l.id, l.r.H)
		}
	}
	for i := 0; i < len(leaves); i++ {
		for j := i + 1; j < len(leaves); j++ {
			a, b := leaves[i], leaves[j]
			if rectsOverlap(a.r, b.r) && !rectContains(a.r, b.r) && !rectContains(b.r, a.r) {
				t.Errorf("leaves %s and %s overlap: %+v vs %+v", a.id, b.id, a.r, b.r)
			}
		}
	}
}

// TestWorkflowStatePanel_ScrollsVertically pins the structural fix:
// content scrolls inside its share instead of overflowing the side
// column.
func TestWorkflowStatePanel_ScrollsVertically(t *testing.T) {
	p := layoutPanelForTest(t)
	scroll, ok := core.FindByID(p, "panel-scroll").(*inputs.Container)
	if !ok || scroll == nil {
		t.Fatal("panel-scroll container missing")
	}
	if !scroll.ScrollsY() {
		t.Error("panel content must scroll vertically instead of overflowing the side column")
	}
}

// TestWorkflowStatePanel_ExpandGuard opens the inline editor for a gate
// badge click and ignores unknown transitions.
func TestWorkflowStatePanel_ExpandGuard(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := samplePanelState()
	p.SetWorkflowState(st, outgoing, states)
	p.ExpandGuard("nope")
	if p.expandedGuard != "" {
		t.Error("unknown transition must not expand")
	}
	p.ExpandGuard("t2")
	if p.expandedGuard != "t2" {
		t.Fatal("ExpandGuard should open t2")
	}
	if _, ok := core.FindByID(p, "panel-guard-confirm").(*inputs.Button); !ok {
		t.Error("expanded guard shows no save button")
	}
}

// TestWorkflowStatePanel_GuardEditorFollowsSelection pins the declared
// guard editor: one box reseeded per selection, hidden with nothing
// selected.
func TestWorkflowStatePanel_GuardEditorFollowsSelection(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := samplePanelState()
	p.SetWorkflowState(st, outgoing, states)
	host, _ := core.FindByID(p, "panel-guards-host").(*inputs.Container)
	if host == nil {
		t.Fatal("guards host missing")
	}
	if host.IsVisible() {
		t.Error("unselected guards host must hide")
	}
	if n := len(host.Children()); n != 1 {
		t.Fatalf("guards host children = %d, want one declared box", n)
	}
	if core.FindByID(host, "panel-guard-box") == nil {
		t.Error("guards host must hold panel-guard-box")
	}
	p.ExpandGuard("t2")
	if !host.IsVisible() {
		t.Error("selected guards host must show")
	}
	ed, _ := core.FindByID(p, "panel-guard-ed").(*inputs.RuleEditor)
	if ed == nil {
		t.Fatal("guard editor missing")
	}
	if got := ed.Node().Canonical(); got != outgoing[1].Guard {
		t.Errorf("guard seed = %q, want stored %q", got, outgoing[1].Guard)
	}
	if n := len(host.Children()); n != 1 {
		t.Fatalf("guards host children after select = %d, want 1", n)
	}
	p.ExpandGuard("t1")
	if !host.IsVisible() {
		t.Error("unguarded selection must still show the host")
	}
	if n := len(host.Children()); n != 1 {
		t.Fatalf("guards host children after reseed = %d, want 1", n)
	}
	ed, _ = core.FindByID(p, "panel-guard-ed").(*inputs.RuleEditor)
	if ed == nil {
		t.Fatal("guard editor missing after reseed")
	}
	if n := ed.Node(); n.Op != predicate.OpEq || n.Ref != "" {
		t.Errorf("unguarded seed = %+v, want a blank leaf", n)
	}
	cancel, ok := core.FindByID(p, "panel-guard-cancel").(*inputs.Button)
	if !ok || cancel == nil {
		t.Fatal("guard cancel missing")
	}
	cancel.TriggerClick()
	if host.IsVisible() {
		t.Error("cancelled guards host must hide")
	}
	if p.expandedGuard != "" {
		t.Error("cancel should clear the selection")
	}
	p.ExpandGuard("nope")
	if host.IsVisible() {
		t.Error("unknown transition must leave the host hidden")
	}
}

// stampedChildIDs collects every widget id in x's subtree.
func stampedChildIDs(x core.Widget) map[string]bool {
	out := map[string]bool{}
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil {
			return
		}
		out[w.ID()] = true
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	walk(x)
	return out
}

// TestWorkflowStatePanel_StampedChildIDs pins the stamped child ids for
// representative data: two route rows plus the open guard editor, then
// fewer (one row deleted), then none (empty table, guard collapsed). Row
// tags carry a per-instance sequence, so the test derives each row's tag
// from its box id and asserts the full relative structure under it.
func TestWorkflowStatePanel_StampedChildIDs(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := routedPanelState()
	p.SetWorkflowState(st, outgoing, states)
	p.ExpandGuard("t2")

	ids := stampedChildIDs(p)
	for _, want := range []string{
		"panel-title", "panel-help", "panel-guards-host", "panel-routes-host",
		"panel-routes-title", "panel-routes-cap", "panel-route-add",
		"panel-routes-otherwise", "panel-routes-otherwise-row", "panel-routes-otherwise-lab",
		"panel-routes-fallback", "panel-routes-otherwise-cap",
		"panel-routes-btns", "panel-routes", "panel-routes-cancel", "panel-routes-confirm",
		"panel-status", "panel-scroll", "panel-routes-section",
		"panel-guard-box", "panel-guard-ed",
		"panel-guard-cancel", "panel-guard-confirm",
	} {
		if !ids[want] {
			t.Errorf("child id %q missing with 2 routes + open guard", want)
		}
	}

	// The stamped guard editor keeps its Full density across the move
	// into the .glimmer.go template.
	if ed, _ := core.FindByID(p, "panel-guard-ed").(*inputs.RuleEditor); ed == nil || ed.Variant() != inputs.RuleFull {
		t.Error("stamped guard editor must be RuleFull")
	}

	routesHost, _ := core.FindByID(p, "panel-routes-host").(*inputs.Container)
	if routesHost == nil {
		t.Fatal("routes host missing")
	}
	if n := len(routesHost.Children()); n != 2 {
		t.Fatalf("stamped route rows = %d, want 2", n)
	}
	var tags []string
	for _, ch := range routesHost.Children() {
		tag, ok := strings.CutSuffix(ch.ID(), "-box")
		if !ok {
			t.Fatalf("route row box id %q has no -box suffix", ch.ID())
		}
		tags = append(tags, tag)
		row := stampedChildIDs(ch)
		for _, want := range []string{tag + "-ed", tag + "-line", tag + "-arrow", tag + "-dest", tag + "-up", tag + "-down", tag + "-del"} {
			if !row[want] {
				t.Errorf("route row %q missing child id %q", tag, want)
			}
		}
	}
	// Order reads live: the first stamped row carries the dead-letter
	// destination.
	if got := p.routes[0].dest.Value(); got != "st-dead" {
		t.Errorf("first row destination = %q, want st-dead", got)
	}

	// Fewer: deleting drops exactly that row's ids; the survivor keeps
	// its tag and editors.
	loserTag := tags[0]
	keepBox := p.routes[1].box.ID()
	p.deleteRoute(p.routes[0])
	if n := len(routesHost.Children()); n != 1 {
		t.Fatalf("stamped route rows after delete = %d, want 1", n)
	}
	ids = stampedChildIDs(p)
	for _, gone := range []string{loserTag + "-ed", loserTag + "-dest", loserTag + "-box"} {
		if ids[gone] {
			t.Errorf("deleted row id %q still present", gone)
		}
	}
	if p.routes[0].box.ID() != keepBox {
		t.Errorf("survivor box = %q, want it kept %q", p.routes[0].box.ID(), keepBox)
	}
	if !ids[keepBox] || !ids[p.routes[0].ed.ID()] {
		t.Error("survivor row lost its editors")
	}

	// None: the last delete empties the host (hidden until the first
	// route exists) while otherwise keeps the stored fallback and the
	// collapsed guard drops its editor.
	p.deleteRoute(p.routes[0])
	if n := len(routesHost.Children()); n != 0 {
		t.Fatalf("stamped route rows after last delete = %d, want 0", n)
	}
	if routesHost.IsVisible() {
		t.Error("empty routes host must hide instead of taking space")
	}
	if p.fallbackEd == nil || p.fallbackEd.Value() != "st-changes" {
		t.Error("otherwise must keep the stored fallback with no routes")
	}
	p.expandedGuard = ""
	p.refreshGuards()
	guardsHost, _ := core.FindByID(p, "panel-guards-host").(*inputs.Container)
	if guardsHost == nil {
		t.Fatal("guards host missing")
	}
	if guardsHost.IsVisible() {
		t.Error("collapsed guards host must hide with no selection")
	}
}

// TestWorkflowStatePanel_RoutesStampOneRowPerDraft pins the stamped
// routes host: one stamped row per draft in priority order, with
// add/delete/move riding source deltas while surviving editors keep
// their live widgets.
func TestWorkflowStatePanel_RoutesStampOneRowPerDraft(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := routedPanelState()
	p.SetWorkflowState(st, outgoing, states)
	host, _ := core.FindByID(p, "panel-routes-host").(*inputs.Container)
	if host == nil {
		t.Fatal("routes host missing")
	}
	if n := len(host.Children()); n != 2 {
		t.Fatalf("stamped route rows = %d, want one per draft", n)
	}
	// Order reads live: the first stamped row carries the dead-letter
	// destination.
	first := p.routes[0].box
	if first == nil || host.Children()[0] != core.Widget(first) {
		t.Error("first stamped row is not the first draft's row")
	}
	// Typing into the doomed row, then moving it last, keeps its live
	// editor (the move reattaches the row; it must not rebuild it).
	p.routes[0].dest.SetValue("st-dead")
	ed := p.routes[0].ed
	p.moveRoute(p.routes[0], 1)
	if n := len(host.Children()); n != 2 {
		t.Fatalf("stamped rows after move = %d, want 2", n)
	}
	if p.routes[1].ed != ed {
		t.Error("moved row lost its live editor")
	}
	if p.routes[1].dest.Value() != "st-dead" {
		t.Errorf("moved row destination = %q, want the typed value kept", p.routes[1].dest.Value())
	}
	if host.Children()[1] != core.Widget(p.routes[1].box) {
		t.Error("moved row is not stamped last")
	}
	// Deleting drops exactly that row; the survivor keeps its widgets.
	loser := p.routes[0]
	keepED := p.routes[1].ed
	p.deleteRoute(loser)
	if n := len(host.Children()); n != 1 {
		t.Fatalf("stamped rows after delete = %d, want 1", n)
	}
	if p.routes[0].ed != keepED {
		t.Error("surviving row lost its live editor")
	}
	// Adding stamps exactly one row for the blank draft.
	p.addRoute()
	if n := len(host.Children()); n != 2 {
		t.Fatalf("stamped rows after add = %d, want 2", n)
	}
	if p.routes[1].ed == nil || p.routes[1].dest == nil {
		t.Error("added row built no editors")
	}
}
