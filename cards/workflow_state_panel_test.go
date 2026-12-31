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
	if p.routeDest(0).Value() != "st-dead" || p.routeDest(1).Value() != "st-applied" {
		t.Errorf("order wrong: %q %q", p.routeDest(0).Value(), p.routeDest(1).Value())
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
	p.routeEd(0).SetNode(outcomeLeaf("failure"))
	p.routeDest(0).SetValue("st-dead")
	p.routeEd(1).SetNode(outcomeLeaf("success"))
	p.routeDest(1).SetValue("st-applied")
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
	p.deleteRouteRow(string(p.routes[0].key))
	if len(p.routes) != 1 || p.routes[0].to != "st-applied" {
		t.Fatalf("after delete: %+v", p.routes)
	}
	p.addRoute()
	// The operator fills the added row through its editor and picker;
	// the row's wires land each edit in its draft.
	typeRouteWhen(t, p.routeEd(1), "Result outcome", "failure")
	pickRouteDest(t, p.routeDest(1), "Dead Letter")
	p.moveRouteUp(string(p.routes[1].key))
	// Order reads live: the moved row re-stamps from its draft, the edit
	// kept.
	if p.routeDest(0).Value() != "st-dead" || p.routeDest(1).Value() != "st-applied" {
		t.Fatalf("after move: %q %q, want [dead applied]", p.routeDest(0).Value(), p.routeDest(1).Value())
	}
	cancel, _ := core.FindByID(p, "panel-routes-cancel").(*inputs.Button)
	cancel.TriggerClick()
	if len(p.routes) != 2 || p.routeDest(0).Value() != "st-dead" {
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
// fewer (one row deleted), then none (empty table, guard collapsed).
// Every row stamps from the one declared template, so rows share the
// template's constant ids; the test asserts the full relative structure
// under each row.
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
		"panel-route", "panel-route-ed", "panel-route-line", "panel-route-arrow",
		"panel-route-dest", "panel-route-up", "panel-route-down", "panel-route-del",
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
	for _, ch := range routesHost.Children() {
		if ch.ID() != "panel-route" {
			t.Fatalf("route row id %q, want the template's constant id", ch.ID())
		}
		row := stampedChildIDs(ch)
		for _, want := range []string{"panel-route-ed", "panel-route-line", "panel-route-arrow", "panel-route-dest", "panel-route-up", "panel-route-down", "panel-route-del"} {
			if !row[want] {
				t.Errorf("route row missing child id %q", want)
			}
		}
	}
	// Order reads live: the first stamped row carries the dead-letter
	// destination.
	if got := p.routeDest(0).Value(); got != "st-dead" {
		t.Errorf("first row destination = %q, want st-dead", got)
	}

	// Fewer: deleting drops exactly that row; the survivor keeps the
	// template structure and its editors.
	p.deleteRouteRow(string(p.routes[0].key))
	if n := len(routesHost.Children()); n != 1 {
		t.Fatalf("stamped route rows after delete = %d, want 1", n)
	}
	if p.routeEd(0) == nil || p.routeDest(0) == nil {
		t.Error("survivor row lost its editors")
	}
	if got := p.routeDest(0).Value(); got != "st-applied" {
		t.Errorf("survivor destination = %q, want st-applied", got)
	}

	// None: the last delete empties the host (hidden until the first
	// route exists) while otherwise keeps the stored fallback and the
	// collapsed guard drops its editor.
	p.deleteRouteRow(string(p.routes[0].key))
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
// add/delete/move riding source deltas. Every row stamps from the one
// declared template under constant ids.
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
	if got := p.routeDest(0).Value(); got != "st-dead" {
		t.Errorf("first row destination = %q, want st-dead", got)
	}
	// Moving re-stamps the row from its draft: a pick typed into the
	// row's picker survives the move into last position.
	pickRouteDest(t, p.routeDest(0), "Changes Requested")
	p.moveRouteDown(string(p.routes[0].key))
	if n := len(host.Children()); n != 2 {
		t.Fatalf("stamped rows after move = %d, want 2", n)
	}
	if got := p.routeDest(1).Value(); got != "st-changes" {
		t.Errorf("moved row destination = %q, want the draft's st-changes kept", got)
	}
	// Deleting drops exactly that row; the survivor keeps its editors.
	loser := p.routes[0]
	p.deleteRouteRow(string(loser.key))
	if n := len(host.Children()); n != 1 {
		t.Fatalf("stamped rows after delete = %d, want 1", n)
	}
	if p.routeEd(0) == nil || p.routeDest(0) == nil {
		t.Error("surviving row lost its editors")
	}
	// Adding stamps exactly one row for the blank draft.
	p.addRoute()
	if n := len(host.Children()); n != 2 {
		t.Fatalf("stamped rows after add = %d, want 2", n)
	}
	if p.routeEd(1) == nil || p.routeDest(1) == nil {
		t.Error("added row built no editors")
	}
}

// typeRouteWhen edits a stamped row's when-editor the way an operator
// does: type a field label into the condition's field picker and commit
// it, then type the operand into its value segment, committing it
// through the value combo as an operator does with Enter. The editor
// publishes Changed, which the row's wire lands in the draft.
func typeRouteWhen(t *testing.T, ed *inputs.RuleEditor, field, value string) {
	t.Helper()
	if ed == nil {
		t.Fatal("row has no when-editor")
	}
	ed.Layout(render.Rect{W: 320, H: 400}) // a frame places the row, which builds the editor's fields
	if field != "" {
		f := findDescendant[*inputs.ComboBox](ed, "-field-")
		if f == nil {
			t.Fatal("when-editor has no field picker")
		}
		f.Trigger().SetText(field)
		f.CommitPendingText()
	}
	if cb := findDescendant[*inputs.ComboBox](ed, "-value-"); cb != nil {
		cb.Trigger().SetText(value)
		cb.CommitPendingText()
		return
	}
	v := findDescendant[*inputs.TextInput](ed, "-value-")
	if v == nil {
		t.Fatal("when-editor has no value field")
	}
	v.SetText(value)
}

// pickRouteDest types a destination label into a stamped row's picker and
// commits it, as an operator does; the picker publishes Changed, which the
// row's wire lands in the draft.
func pickRouteDest(t *testing.T, cb *inputs.ComboBox, label string) {
	t.Helper()
	if cb == nil {
		t.Fatal("row has no destination picker")
	}
	cb.Trigger().SetText(label)
	cb.CommitPendingText()
}

// findDescendant returns the first widget of type T under w whose id
// contains part.
func findDescendant[T core.Widget](w core.Widget, part string) T {
	if x, ok := w.(T); ok && strings.Contains(w.ID(), part) {
		return x
	}
	for _, c := range w.Children() {
		if x := findDescendant[T](c, part); any(x) != any(*new(T)) {
			return x
		}
	}
	return *new(T)
}

// TestWorkflowStatePanel_RouteRowsFollowDrafts pins the row-draft
// contract: a stamped row is the draft made visible. The host stamps one
// row per draft in order; an edit through a row's editor or picker lands
// in its draft; add, delete and move keep the other rows' edits; and a
// moved row shows its draft's when and to.
func TestWorkflowStatePanel_RouteRowsFollowDrafts(t *testing.T) {
	p := NewWorkflowStatePanel()
	st, outgoing, states := routedPanelState()
	p.SetWorkflowState(st, outgoing, states)
	host, _ := core.FindByID(p, "panel-routes-host").(*inputs.Container)
	if host == nil {
		t.Fatal("routes host missing")
	}
	// One row per draft, in order: each row carries its draft's when
	// and to.
	checkRows := func(stage string) {
		t.Helper()
		if n := len(host.Children()); n != len(p.routes) {
			t.Fatalf("%s: stamped rows = %d, want one per draft (%d)", stage, n, len(p.routes))
		}
		for i, d := range p.routes {
			if got, want := p.routeEd(i).Node().Canonical(), d.when.Canonical(); got != want {
				t.Errorf("%s: row %d when = %q, want its draft's %q", stage, i, got, want)
			}
			if got := p.routeDest(i).Value(); got != d.to {
				t.Errorf("%s: row %d to = %q, want its draft's %q", stage, i, got, d.to)
			}
		}
	}
	checkRows("load")
	if got := p.routeDest(0).Value(); got != "st-dead" {
		t.Errorf("first row destination = %q, want st-dead", got)
	}

	// An edit through a row's editor and picker lands in its draft.
	first, second := p.routes[0], p.routes[1]
	typeRouteWhen(t, p.routeEd(0), "", "timeout")
	if got, want := first.when.Canonical(), outcomeLeaf("timeout").Canonical(); got != want {
		t.Errorf("editor edit: draft when = %q, want %q", got, want)
	}
	pickRouteDest(t, p.routeDest(0), "Changes Requested")
	if first.to != "st-changes" {
		t.Errorf("picker edit: draft to = %q, want st-changes", first.to)
	}
	pickRouteDest(t, p.routeDest(1), "Dead Letter")
	if second.to != "st-dead" {
		t.Errorf("picker edit: second draft to = %q, want st-dead", second.to)
	}

	// Add keeps the other rows' edits and stamps one blank row last.
	p.addRoute()
	checkRows("add")
	if first.to != "st-changes" || second.to != "st-dead" {
		t.Errorf("add lost edits: %q %q", first.to, second.to)
	}
	added := p.routes[2]
	typeRouteWhen(t, p.routeEd(2), "Result outcome", "failure")
	pickRouteDest(t, p.routeDest(2), "Applied")
	if added.when.Canonical() != outcomeLeaf("failure").Canonical() || added.to != "st-applied" {
		t.Errorf("added row edit: draft = %q → %q", added.when.Canonical(), added.to)
	}

	// Move: the first row moves last and shows its draft's when and to;
	// the others keep their edits.
	p.moveRouteDown(string(first.key))
	p.moveRouteDown(string(first.key))
	if p.routes[0] != second || p.routes[1] != added || p.routes[2] != first {
		t.Fatal("move did not reorder the drafts")
	}
	checkRows("move")
	if got, want := p.routeEd(2).Node().Canonical(), outcomeLeaf("timeout").Canonical(); got != want {
		t.Errorf("moved row when = %q, want the edited %q", got, want)
	}
	if got := p.routeDest(2).Value(); got != "st-changes" {
		t.Errorf("moved row to = %q, want the picked st-changes", got)
	}

	// Delete keeps the other rows' edits.
	p.deleteRouteRow(string(second.key))
	checkRows("delete")
	if p.routeDest(0).Value() != "st-applied" || p.routeDest(1).Value() != "st-changes" {
		t.Errorf("after delete: %q %q, want [applied changes]", p.routeDest(0).Value(), p.routeDest(1).Value())
	}

	// A cancel reseed follows the stored table, not the draft edits.
	cancel, _ := core.FindByID(p, "panel-routes-cancel").(*inputs.Button)
	cancel.TriggerClick()
	checkRows("cancel")
	if len(p.routes) != 2 || p.routeDest(0).Value() != "st-dead" {
		t.Errorf("after cancel: rows must follow the stored table")
	}
}
