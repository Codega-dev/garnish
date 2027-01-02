package pages

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"example.com/garnish/app/workflowgraph"
	"github.com/ricochet2200/glimmer/canvas"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/gpu"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"

	garnishcards "example.com/garnish/cards"
)

// TestWorkflow_SampleBuildsNodesAndEdges seeds the page from the canned
// graph: every sample state becomes a node and every sample transition an
// edge. Gate detail lives in the state panel now, not in a side list.
func TestWorkflow_SampleBuildsNodesAndEdges(t *testing.T) {
	w := NewWorkflow()
	g, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	if g == nil {
		t.Fatal("workflow-graph missing from the page")
	}
	sample := SampleWorkflowGraph()
	if len(g.Nodes()) != len(sample.States) {
		t.Fatalf("nodes = %d, want %d", len(g.Nodes()), len(sample.States))
	}
	if len(g.Edges()) != len(sample.Edges) {
		t.Fatalf("edges = %d, want %d", len(g.Edges()), len(sample.Edges))
	}
}

// TestWorkflow_ToolbarRhythm pins the toolbar contract: Space(4)
// horizontal / Space(2) vertical padding with a uniform Space(2) gap and
// centre cross-align; the title reads Headline (the page-title role); the kind box runs
// at Small density; Refresh is an icon-only button (Icon variant,
// IconRefresh glyph, plain "Refresh" tooltip, no text label); the status
// label keeps its stretch and wrap. Rendered headless with a theme
// active, the title's text centre, the kind box's visible-box centre and
// the icon button's centre share one Y within a pixel.
func TestWorkflow_ToolbarRhythm(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	w := NewWorkflow()
	w.Layout(render.Rect{X: 0, Y: 0, W: 960, H: 700})
	// Headless render with a theme active: the toolbar (icon button,
	// tooltip, Small combo) must draw without panicking.
	surf := canvas.NewCPUSurface(960, 700)
	w.Draw(surf)

	bar, _ := core.FindByID(w, "workflow-toolbar").(*core.BaseWidget)
	if bar == nil {
		t.Fatal("workflow-toolbar missing")
	}
	tok := theme.Active().Tokens
	if pad := bar.EffectiveStyle().Padding; pad.Left != tok.Space(4) || pad.Right != tok.Space(4) ||
		pad.Top != tok.Space(2) || pad.Bottom != tok.Space(2) {
		t.Errorf("toolbar padding = %+v, want Space(4) horizontal / Space(2) vertical", pad)
	}

	title, _ := core.FindByID(w, "workflow-title").(*inputs.Label)
	if title == nil {
		t.Fatal("workflow-title missing")
	}
	if title.Typography != theme.UITextStyleHeadline {
		t.Errorf("title typography = %v, want Headline (the page-title role)", title.Typography)
	}
	kind, _ := core.FindByID(w, "workflow-kind").(*inputs.ComboBox)
	if kind == nil {
		t.Fatal("workflow-kind missing")
	}
	if kind.Size() != theme.TextInputSizeSmall {
		t.Errorf("kind box size = %v, want Small (toolbar density)", kind.Size())
	}
	refresh, _ := core.FindByID(w, "workflow-refresh").(*inputs.Button)
	if refresh == nil {
		t.Fatal("workflow-refresh missing")
	}
	if refresh.Text != "" {
		t.Errorf("refresh text = %q, want no dead text label (icon-only with tooltip)", refresh.Text)
	}
	if refresh.Variant != theme.ButtonIcon {
		t.Errorf("refresh variant = %v, want ButtonIcon", refresh.Variant)
	}
	if refresh.Label.IconName != theme.IconRefresh {
		t.Errorf("refresh icon = %q, want %q", refresh.Label.IconName, theme.IconRefresh)
	}
	if refresh.Tooltip != "Refresh" {
		t.Errorf("refresh Tooltip field = %q, want Refresh (declared in Build)", refresh.Tooltip)
	}
	tip, _ := core.FindByID(w, "workflow-refresh_tooltip").(*inputs.ToolTip)
	if tip == nil {
		t.Fatal("refresh tooltip missing")
	}
	if tip.Text != "Refresh" {
		t.Errorf("refresh tooltip = %q, want Refresh", tip.Text)
	}
	if p := tip.Parent(); p == nil || p.ID() != "workflow-refresh" {
		t.Errorf("refresh tooltip parent = %v, want the workflow-refresh button hosting it", p)
	}
	for _, c := range bar.Children() {
		if _, ok := c.(*inputs.ToolTip); ok {
			t.Error("workflow-toolbar must not carry a tooltip child; the declared tooltip belongs to the button")
		}
	}
	status, _ := core.FindByID(w, "workflow-status").(*inputs.Label)
	if status == nil {
		t.Fatal("workflow-status missing")
	}
	if !status.Wrap {
		t.Error("status label must keep wrap")
	}
	if h := status.Base().Hints; h.StretchH != 1 || h.StretchV != 0 {
		t.Errorf("status stretch = (%d,%d), want (1,0)", h.StretchH, h.StretchV)
	}

	centreY := func(r render.Rect) float64 { return float64(r.Y) + float64(r.H)/2 }
	diff := func(a, b float64) float64 {
		if a > b {
			return a - b
		}
		return b - a
	}
	// Kind is a Small labelled field, so its bounds include the label row
	// above the box people see. Measure it by its visible box: its bounds
	// less the top and bottom AlignInsets gives at its laid-out width.
	kb := kind.Bounds()
	ab, ok := core.Widget(kind).(core.AlignBoxer)
	if !ok {
		t.Fatalf("workflow-kind %T does not report AlignInsets", kind)
	}
	top, bottom := ab.AlignInsets(kb.W)
	visible := render.Rect{X: kb.X, Y: kb.Y + top, W: kb.W, H: kb.H - top - bottom}
	ty, ky, ry := centreY(title.Bounds()), centreY(visible), centreY(refresh.Bounds())
	if title.Bounds().IsEmpty() || kind.Bounds().IsEmpty() || refresh.Bounds().IsEmpty() {
		t.Fatalf("toolbar widgets never laid out: title=%+v kind=%+v refresh=%+v",
			title.Bounds(), kind.Bounds(), refresh.Bounds())
	}
	if d := diff(ty, ky); d > 1 {
		t.Errorf("title/kind centres drift |%.1f-%.1f| = %.1f, want within a pixel", ty, ky, d)
	}
	if d := diff(ty, ry); d > 1 {
		t.Errorf("title/refresh centres drift |%.1f-%.1f| = %.1f, want within a pixel", ty, ry, d)
	}
	if d := diff(ky, ry); d > 1 {
		t.Errorf("kind/refresh centres drift |%.1f-%.1f| = %.1f, want within a pixel", ky, ry, d)
	}
}

// TestWorkflow_EmptyGraphDraws pins the unconverged-kind contract: an empty
// graph clears the diagram and says so in the status line instead of
// erroring — the GUI shows "no workflow", never a half workflow.
func TestWorkflow_EmptyGraphDraws(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "nope", States: map[string]workflowgraph.State{}}, "")
	g, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	if len(g.Nodes()) != 0 || len(g.Edges()) != 0 {
		t.Fatalf("empty graph should clear the diagram, got %d nodes %d edges",
			len(g.Nodes()), len(g.Edges()))
	}
	status, _ := core.FindByID(w, "workflow-status").(*inputs.Label)
	if status == nil || !strings.Contains(status.Text, "No workflow") {
		t.Fatalf("status = %q, want the no-workflow note", status.Text)
	}
}

// TestWorkflow_SampleSpineIsStraight pins the page's hardcoded flow
// profile: the initial state's path to the successful end state draws as
// one straight vertical line, the rest as appendages. Budget is half a
// pixel, not zero: odd card widths center on half coordinates, so a
// visually straight column still measures up to 0.5.
func TestWorkflow_SampleSpineIsStraight(t *testing.T) {
	w := NewWorkflow()
	g, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	if g == nil {
		t.Fatal("workflow-graph missing from the page")
	}
	spine := spineIDs(SampleWorkflowGraph())
	if len(spine) == 0 {
		t.Fatal("sample graph should yield a spine")
	}
	if dev := g.SpineDeviation(spine); dev > 0.5 {
		t.Errorf("spine deviation = %.1f, want <= 0.5", dev)
	}
}

// TestWorkflow_SpineIDsPreferDeepSuccessTerminal pins deterministic spine
// choice when several done/human states qualify: the deepest end wins, so
// the backbone tracks the success terminal instead of a dismiss shortcut —
// and repeated calls agree, since map iteration order must never leak
// into layout. This is the regression for the run-to-run flap where the
// backbone folded onto dismissed.
func TestWorkflow_SpineIDsPreferDeepSuccessTerminal(t *testing.T) {
	g := workflowgraph.Graph{Kind: "bugs", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "detected", Category: "open", Kind: "human"},
		"s2": {ID: "s2", Name: "confirmed", Category: "in_progress", Kind: "human"},
		"s3": {ID: "s3", Name: "implemented", Category: "done", Kind: "human"},
		"s5": {ID: "s5", Name: "dismissed", Category: "done", Kind: "human"},
	}, Edges: []workflowgraph.Transition{
		{ID: "t1", From: "detected", To: "confirmed"},
		{ID: "t2", From: "confirmed", To: "implemented"},
		{ID: "t5", From: "detected", To: "dismissed"},
	}}
	want := []string{"s1", "s2", "s3"}
	for i := 0; i < 50; i++ {
		if got := spineIDs(g); !reflect.DeepEqual(got, want) {
			t.Fatalf("spineIDs run %d = %v, want %v (stable deep-terminal spine)", i, got, want)
		}
	}
}

// TestWorkflow_SampleDOTMatchesBoard is the cross-boundary pin: the same
// sample the page draws must export valid DOT with every gate mark the
// board lists, so the canvas and the mci autofire dial cannot disagree.
func TestWorkflow_SampleDOTMatchesBoard(t *testing.T) {
	sample := SampleWorkflowGraph()
	dot := sample.DOT()
	if !strings.Contains(dot, "digraph") {
		t.Fatalf("sample DOT must stay valid:\n%s", dot)
	}
	for _, row := range sample.GateBoard() {
		mark := strings.Fields(row)[0]
		if !strings.Contains(dot, mark) {
			t.Errorf("DOT missing gate mark %q from board row %q", mark, row)
		}
	}
}

// TestWorkflow_StateCardsStyledByCategory pins the state-card treatment:
// elevated cards (fill follows elevation one level above the canvas) with
// a category-colored border — Outline for todo/open, Primary for
// in-progress, Success for done — plus a person icon on human states and
// a terminal icon on automated ones. Stored rows are migrated, so the
// page stamps them directly with no display mapping.
func TestWorkflow_StateCardsStyledByCategory(t *testing.T) {
	w := NewWorkflow()
	gr, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	if gr == nil {
		t.Fatal("workflow-graph missing from the page")
	}
	cases := []struct {
		nodeID string
		edge   string
		icon   string
	}{
		{"s1", "Outline", "person"},
		{"s2", "Primary", "person"},
		{"s4", "Success", "person"},
		{"s5", "Success", "person"},
	}
	for _, tc := range cases {
		node := gr.Node(tc.nodeID)
		if node == nil {
			t.Fatalf("node %s missing from the graph", tc.nodeID)
		}
		stateCard, ok := node.Widget.(*garnishcards.WorkflowStateCard)
		if !ok || stateCard == nil {
			t.Fatalf("node %s widget is %T, want *garnishcards.WorkflowStateCard", tc.nodeID, node.Widget)
		}
		card := stateCard.Card()
		if card == nil {
			t.Fatalf("node %s card unresolved", tc.nodeID)
		}
		if card.CardVariant != inputs.CardElevated {
			t.Errorf("%s variant = %v, want Elevated", tc.nodeID, card.CardVariant)
		}
		if !card.Fill.IsZero() {
			t.Errorf("%s fill = %v, want unset (follows elevation)", tc.nodeID, card.Fill)
		}
		if string(card.BorderColor.Token) != tc.edge {
			t.Errorf("%s border = %q, want %q", tc.nodeID, card.BorderColor.Token, tc.edge)
		}
		if card.BorderWidth.Literal <= 0 {
			t.Errorf("%s border width = %d, want > 0", tc.nodeID, card.BorderWidth.Literal)
		}
		if stateCard.ActorIcon() != tc.icon {
			t.Errorf("%s actor icon = %q, want %q", tc.nodeID, stateCard.ActorIcon(), tc.icon)
		}
	}
}

// TestWorkflow_StateCardBindingsAreAddressed pins the node-template
// mapping: every entry names a real WorkflowStateCard data property, so
// the stamping the page does agrees with what a dataset would persist.
func TestWorkflow_StateCardBindingsAreAddressed(t *testing.T) {
	if len(stateCardBindings) == 0 {
		t.Fatal("stateCardBindings is empty — nodes stamp unbound cards")
	}
	e, ok := glimcat.Get("WorkflowStateCard")
	if !ok {
		t.Fatal("WorkflowStateCard not in the glimmer catalog")
	}
	for _, b := range stateCardBindings {
		if b.Field == "" || b.Column == "" {
			t.Errorf("binding %+v names no property or column", b)
			continue
		}
		if _, ok := e.LookupField(b.Field); !ok || e.Group(b.Field) != "Fields" {
			t.Errorf("binding %+v names %q, not a WorkflowStateCard data property", b, b.Field)
		}
	}
}

// TestWorkflow_StampStateCardSkipsMissingColumns: a row missing a column
// stamps a degraded card, never a failure — one thin state must not take
// down the diagram. The name renders once, in the header title.
func TestWorkflow_StampStateCardSkipsMissingColumns(t *testing.T) {
	card := stampStateCard(map[string]any{"name": "detected"})
	if card.Card().Headline() != "" {
		t.Errorf("headline = %q, want empty (name lives in the header title)", card.Card().Headline())
	}
	if card.TitleText() != "Detected" {
		t.Errorf("title = %q, want the prettified state name", card.TitleText())
	}
	if got := card.Card().Supporting(); got != "" {
		t.Errorf("supporting = %q, want empty (no category/kind fed)", got)
	}
}

// TestWorkflow_MeasuresAndLayouts ensures the page survives the shot
// harness path: measure, layout, and non-empty bounds for the graph.
func TestWorkflow_MeasuresAndLayouts(t *testing.T) {
	w := NewWorkflow()
	w.Layout(render.Rect{X: 0, Y: 0, W: 960, H: 700})
	g, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	if g == nil || g.Bounds().IsEmpty() {
		t.Fatal("workflow-graph should have bounds after layout")
	}
}

// edgeGroupGraph stamps a workflow with an outcome-routed edge (t1), a
// guarded parallel edge between the same states (t2), and a plain edge
// (t3) for the edge-group tests.
func edgeGroupGraph() workflowgraph.Graph {
	return workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "plugin", Handler: "mci.bugs.fix", Outcomes: map[string]string{"success": "s2"}},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human"},
		"s3": {ID: "s3", Name: "c", Category: "done", Kind: "human"},
	}, Edges: []workflowgraph.Transition{
		{ID: "t1", From: "a", To: "b", Name: "Apply", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "a", To: "b", Name: "Retry", Roles: []string{"kind:human"}, Guard: `v2:{"op":"eq","ref":"actor.kind","val":"human"}`},
		{ID: "t3", From: "b", To: "c", Name: "Close", Roles: []string{"kind:human"}},
	}}
}

// TestWorkflow_EdgeGroupsBuiltForOutcomesAndGuards pins group coverage:
// outcome-routed and guarded edges get groups (parallel edges stay
// distinct by transition id), plain edges get none.
func TestWorkflow_EdgeGroupsBuiltForOutcomesAndGuards(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(edgeGroupGraph(), "")
	gr, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	if gr == nil {
		t.Fatal("workflow-graph missing from the page")
	}
	for _, e := range gr.Edges() {
		if e.EdgeID == "" {
			t.Errorf("edge %s→%s lost its transition id", e.FromID, e.ToID)
		}
	}
	for _, id := range []string{"edgegrp-t1", "edgegrp-t2"} {
		if _, ok := core.FindByID(w, id).(*inputs.ButtonGroup); !ok {
			t.Errorf("%s missing: outcome and guarded edges need groups", id)
		}
	}
	if _, ok := core.FindByID(w, "edgegrp-t3").(*inputs.ButtonGroup); ok {
		t.Error("plain edge t3 should build no group")
	}
}

// TestWorkflow_CommitOutcomeDropHomeAcceptsWithoutPersist pins the
// no-churn path: dropping an outcome where it already routes accepts
// without a save round-trip — but says so on the status line, so a
// release back onto its own cluster never reads as a dead drop.
func TestWorkflow_CommitOutcomeDropHomeAcceptsWithoutPersist(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(edgeGroupGraph(), "")
	ev := &core.DropEvent{
		PayloadType: workflowgraph.OutcomeMime("s1"),
		Payload:     "success",
	}
	if !w.commitOutcomeDrop("s1", "s2", ev) {
		t.Fatal("home drop should accept")
	}
	if len(w.pending) != 0 {
		t.Error("home drop must not persist anything")
	}
	status, _ := core.FindByID(w, "workflow-status").(*inputs.Label)
	if status == nil {
		t.Fatal("workflow-status missing")
	}
	if !strings.Contains(status.Text, "already routes to") {
		t.Errorf("home drop status = %q, want the already-routes note", status.Text)
	}
}

// TestWorkflow_OutcomeDragArmsFromEdgeIcon pins the live failure where
// edge icons rendered but never dragged: a press on the outcome badge,
// moved past the drag threshold, must arm a same-state drag carrying
// the outcome word. Driven through the real runtime loop
// (gestureHarness) — the direct-call tests passed while the gesture was
// dead, because the frame swallowed the press before any DragSource
// armed. The drop lands home (t2 also leads to b): accepted with no
// save queued.
func TestWorkflow_OutcomeDragArmsFromEdgeIcon(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(edgeGroupGraph(), "")
	g := newGestureHarness(t, w, 960, 700)
	// Edge frames position from live routes during Draw, and clearance
	// converges T over post-Draw frames — settle both so the press
	// below lands on the badge, not where the group was.
	settleWorkflow(w)

	src, _ := core.FindByID(w, "edgegrp-t1").(*inputs.ButtonGroup)
	dst, _ := core.FindByID(w, "edgegrp-t2").(*inputs.ButtonGroup)
	if src == nil || dst == nil {
		t.Fatal("edge groups for t1/t2 missing")
	}
	if sb := src.Bounds(); sb.W <= 0 || sb.H <= 0 {
		t.Fatalf("edge group t1 has no native size after draw: %+v", sb)
	}
	// Press the success badge itself: t1's group also carries the
	// trio-filled failure/crash badges, so the group center no longer
	// implies any one word. t2's group holds the gate.
	successIdx := -1
	for i := 0; i < src.Len(); i++ {
		if btn := src.Button(i); btn != nil && btn.ID() == "edgegrp-t1-success" {
			successIdx = i
		}
	}
	if successIdx < 0 {
		t.Fatal("t1 success badge missing")
	}
	from := badgeScreenPoint(t, w, src, successIdx)
	fb := edgeFrameBounds(t, w, "edgegrp-t2")
	to := render.Point{X: fb.X + fb.W/2, Y: fb.Y + fb.H/2}

	ctrl, ok := g.mw.Dispatcher().DragLayer().(*dnd.DragController)
	if !ok {
		t.Fatal("no drag controller on the dispatcher")
	}
	var armedWith any
	g.onFrame = func() {
		if ctrl.Active() && armedWith == nil {
			armedWith = ctrl.PayloadVal().Data
		}
	}
	g.drag(from, to, 6)
	if armedWith != "success" {
		t.Errorf("drag payload = %v, want success (press on the badge must arm its outcome)", armedWith)
	}
	if ctrl.Active() {
		t.Error("drag should have dropped on release over the sibling group")
	}
	if len(w.pending) != 0 {
		t.Error("home drop must not queue a save")
	}
}

// TestWorkflow_RerouteDropReachesCommit is a delivery probe: dragging a
// success badge onto a sibling edge group that leads elsewhere must reach
// commitOutcomeDrop, which synchronously marks status Saving… before the
// async persist. A drop that never arrives leaves status untouched —
// distinguishing dead delivery from a failing save.
func TestWorkflow_RerouteDropReachesCommit(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "plugin", Handler: "mci.bugs.fix", Outcomes: map[string]string{"success": "s2"}},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human"},
		"s3": {ID: "s3", Name: "c", Category: "done", Kind: "human"},
	}, Edges: []workflowgraph.Transition{
		{ID: "t1", From: "a", To: "b", Name: "Apply", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "a", To: "c", Name: "Escalate", Roles: []string{"kind:human"}, Guard: `v2:{"op":"eq","ref":"actor.kind","val":"human"}`},
	}}, "")
	g := newGestureHarness(t, w, 960, 700)
	settleWorkflow(w)

	src, _ := core.FindByID(w, "edgegrp-t1").(*inputs.ButtonGroup)
	dst, _ := core.FindByID(w, "edgegrp-t2").(*inputs.ButtonGroup)
	dstHalo, _ := core.FindByID(w, "edgegrp-t2-halo").(*dropHalo)
	if src == nil || dst == nil || dstHalo == nil {
		t.Fatal("edge groups for t1/t2 missing")
	}
	if sb := src.Bounds(); sb.W <= 0 || sb.H <= 0 {
		t.Fatalf("edge group t1 has no native size after draw: %+v", sb)
	}
	fb := edgeFrameBounds(t, w, "edgegrp-t2")
	status, _ := core.FindByID(w, "workflow-status").(*inputs.Label)
	if status == nil {
		t.Fatal("workflow-status missing")
	}
	before := status.Text
	g.drag(
		badgePointOutside(t, w, src, fb),
		render.Point{X: fb.X + fb.W/2, Y: fb.Y + fb.H/2},
		6,
	)
	if status.Text == before {
		t.Errorf("status unchanged after cross-edge drop (was %q): the drop never reached commit", before)
	} else {
		t.Logf("status after drop: %q", status.Text)
	}
}

// TestWorkflow_EdgeGroupBadgesAreIconOnly pins the badge rule: every
// outcome badge is an icon-only glyph — no text chips. The trio renders
// its toned verdict glyph (green check for success). A stale custom word
// ("found") builds no badge at all: only trio words badge, so a legacy
// key can never fan out another circled check beside the trio (its
// routing stays stored verbatim, just unbadged).
func TestWorkflow_EdgeGroupBadgesAreIconOnly(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "plugin", Outcomes: map[string]string{"success": "s2", "found": "s3"}},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human"},
		"s3": {ID: "s3", Name: "c", Category: "done", Kind: "human"},
	}, Edges: []workflowgraph.Transition{
		{ID: "t1", From: "a", To: "b", Name: "Apply", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "a", To: "c", Name: "Mark", Roles: []string{"kind:plugin"}},
	}}, "")
	byID := func(id string) *inputs.Button {
		b, _ := core.FindByID(w, id).(*inputs.Button)
		return b
	}
	if b := byID("edgegrp-t1-success"); b == nil {
		t.Fatal("t1 success badge missing")
	} else {
		if b.Text != "" {
			t.Errorf("canonical success badge should be icon-only, got text %q", b.Text)
		}
		if b.Label.IconName != theme.IconCheck {
			t.Errorf("success icon = %q, want %q", b.Label.IconName, theme.IconCheck)
		}
		if b.TextColor != theme.TokenColor(theme.ColorSuccess) {
			t.Errorf("success tone = %v, want success token", b.TextColor)
		}
	}
	if b := byID("edgegrp-t2-found"); b != nil {
		t.Errorf("stale custom word built a badge: only trio words badge, got %+v", b)
	}
}

// TestWorkflow_EdgeGroupBadgesHoverAndCompact pins the badge row geometry
// and interaction: every badge (outcome and gate alike) is an Icon-variant
// button — compact container hugging the glyph — and none is Flat, so the
// circular hover/pressed wash is visible. The group gap is the tight
// edgeGroupGap, which reads as the glyph gap.
func TestWorkflow_EdgeGroupBadgesHoverAndCompact(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(edgeGroupGraph(), "")
	grp, ok := core.FindByID(w, "edgegrp-t1").(*inputs.ButtonGroup)
	if !ok {
		t.Fatal("edgegrp-t1 missing")
	}
	if grp.Gap != edgeGroupGap {
		t.Errorf("edge group Gap = %d, want %d", grp.Gap, edgeGroupGap)
	}
	for _, id := range []string{"edgegrp-t1-success", "edgegrp-t2-gate"} {
		b, ok := core.FindByID(w, id).(*inputs.Button)
		if !ok {
			t.Fatalf("%s missing", id)
		}
		if b.Variant != theme.ButtonIcon {
			t.Errorf("%s Variant = %v, want ButtonIcon (compact, hover wash)", id, b.Variant)
		}
		if b.Flat {
			t.Errorf("%s is Flat: hover would shift only the tint, showing no hover state", id)
		}
	}
}

// TestWorkflow_BadgeDensityStaysResting pins the world-space badge
// contract from the page side: zoom never rewrites badge density —
// badges stay at their resting Icon-variant Small glyph and group gap,
// and the diagram's edge frames scale them. Update runs no per-frame
// badge work.
func TestWorkflow_BadgeDensityStaysResting(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(edgeGroupGraph(), "")
	gr, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	if gr == nil {
		t.Fatal("workflow-graph missing from the page")
	}
	byID := func(id string) *inputs.Button {
		b, _ := core.FindByID(w, id).(*inputs.Button)
		return b
	}
	grp, _ := core.FindByID(w, "edgegrp-t1").(*inputs.ButtonGroup)
	if grp == nil {
		t.Fatal("edgegrp-t1 missing")
	}
	restGlyph := theme.Active().Tokens.Space(theme.IconUnitSm)
	for _, zoom := range []float64{2, 0.5, 1} {
		gr.SetZoom(zoom)
		w.Update()
		if b := byID("edgegrp-t1-success"); b == nil {
			t.Fatal("t1 success badge missing")
		} else if b.IconSize != restGlyph {
			t.Errorf("zoom %v glyph = %d, want resting %d (frames scale, Update never rewrites)", zoom, b.IconSize, restGlyph)
		}
		if grp.Gap != edgeGroupGap {
			t.Errorf("zoom %v gap = %d, want resting %d (frames scale, Update never rewrites)", zoom, grp.Gap, edgeGroupGap)
		}
	}
}

// TestWorkflow_EdgeGroupHaloWrapsGroup pins the drop-halo structure:
// each edge group sits centered in a transparent halo that owns the
// single drop wiring, so reroutes land even when the release misses the
// dense 16px badges. The group keeps its own id (badges stay findable),
// and the halo advertises the same-state outcome MIME.
func TestWorkflow_EdgeGroupHaloWrapsGroup(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(edgeGroupGraph(), "")
	halo, ok := core.FindByID(w, "edgegrp-t1-halo").(*dropHalo)
	if !ok {
		t.Fatal("edgegrp-t1-halo missing")
	}
	if grp, ok := core.FindByID(w, "edgegrp-t1").(*inputs.ButtonGroup); !ok {
		t.Fatal("edgegrp-t1 group missing inside its halo")
	} else if grp != halo.group {
		t.Error("halo does not wrap the edge group")
	}
	// Default (inherit) shape: the halo reports no custom rounding —
	// its ring follows the theme shape like the group chrome it frames.
	if halo.Shape() != render.ShapeInherit {
		t.Errorf("halo shape = %v, want the default inherit (no custom rounding)", halo.Shape())
	}
	// Drop delivery walks button → group → content → halo via Parent():
	// without SetSelf on the wrapper the content Container parents to
	// the inner BaseWidget and badge hits never resolve (releases over
	// group padding, which hit the halo directly, still worked —
	// hiding the break). The Container sits between group and halo but
	// is no DropTarget, so findAcceptingTarget skips it and the walk
	// still lands on the halo.
	if grp, ok := core.FindByID(w, "edgegrp-t1").(*inputs.ButtonGroup); ok {
		if grp.Parent() != core.Widget(halo.content) {
			t.Errorf("group parent = %T, want the halo's content Container", grp.Parent())
		}
		if halo.content == nil || halo.content.Parent() != core.Widget(halo) {
			var p core.Widget
			if halo.content != nil {
				p = halo.content.Parent()
			}
			t.Errorf("content parent = %T, want the halo wrapper (missing SetSelf)", p)
		}
		kids := grp.Children()
		if len(kids) == 0 {
			t.Fatal("edge group has no button to walk from")
		}
		wantType := workflowgraph.OutcomeMime("s1")
		var found core.Widget
		for node := kids[0]; node != nil && found == nil; node = node.Parent() {
			dt, ok := node.(dnd.DropTarget)
			if !ok {
				continue
			}
			for _, mt := range dt.AcceptedTypes() {
				if mt == wantType {
					found = node
					break
				}
			}
		}
		if found != core.Widget(halo) {
			t.Errorf("drop-target walk from first badge = %T, want the halo wrapper", found)
		}
	}
	mimes := halo.AcceptedTypes()
	if len(mimes) != 1 || mimes[0] != workflowgraph.OutcomeMime("s1") {
		t.Errorf("halo mimes = %v, want [OutcomeMime(s1)]", mimes)
	}
}

// TestWorkflow_DropOnHaloPaddingReachesCommit pins the forgiveness the
// halo exists for: releasing over halo padding — inside the halo bounds
// but outside every badge — still reaches commitOutcomeDrop (status
// marks Saving…), instead of dying silently on route line or
// background. Drives the real runtime loop like the drag-arming test.
func TestWorkflow_DropOnHaloPaddingReachesCommit(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "plugin", Handler: "mci.bugs.fix", Outcomes: map[string]string{"success": "s2"}},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human"},
		"s3": {ID: "s3", Name: "c", Category: "done", Kind: "human"},
	}, Edges: []workflowgraph.Transition{
		{ID: "t1", From: "a", To: "b", Name: "Apply", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "a", To: "c", Name: "Escalate", Roles: []string{"kind:human"}, Guard: `v2:{"op":"eq","ref":"actor.kind","val":"human"}`},
	}}, "")
	g := newGestureHarness(t, w, 960, 700)
	settleWorkflow(w)

	src, _ := core.FindByID(w, "edgegrp-t1").(*inputs.ButtonGroup)
	halo, _ := core.FindByID(w, "edgegrp-t2-halo").(*dropHalo)
	grp2, _ := core.FindByID(w, "edgegrp-t2").(*inputs.ButtonGroup)
	if src == nil || halo == nil || grp2 == nil {
		t.Fatal("edge groups for t1/t2 missing")
	}
	if sb := src.Bounds(); sb.W <= 0 || sb.H <= 0 {
		t.Fatalf("edge group t1 has no native size after draw: %+v", sb)
	}
	// Screen-space geometry through the t2 edge frame: the frame owns the
	// screen rect, the group sits centered inside it in frame-local
	// coordinates.
	fw, ok := core.FindByID(w, "__graph_edge_edgegrp-t2").(interface {
		LocalToScreen(local render.Point) render.ScreenPoint
	})
	if !ok || fw == nil {
		t.Fatal("badge frame for edgegrp-t2 missing")
	}
	fb := edgeFrameBounds(t, w, "edgegrp-t2")
	gb := grp2.Bounds()
	screenPt := func(lx, ly int) render.Point {
		sp := fw.LocalToScreen(render.Point{X: lx, Y: ly})
		return render.Point{X: sp.X, Y: sp.Y}
	}
	gbTopLeft := screenPt(gb.X, gb.Y)
	gbBottomRight := screenPt(gb.X+gb.W, gb.Y+gb.H)
	from := badgePointOutside(t, w, src, fb)
	// Left padding strip: inside the frame, outside the centered group.
	pad := render.Point{X: fb.X + 2, Y: fb.Y + fb.H/2}
	if pad.X < fb.X || pad.X >= fb.X+fb.W || pad.Y < fb.Y || pad.Y >= fb.Y+fb.H {
		t.Fatalf("pad point %+v outside frame bounds %+v", pad, fb)
	}
	if pad.X >= gbTopLeft.X && pad.X < gbBottomRight.X && pad.Y >= gbTopLeft.Y && pad.Y < gbBottomRight.Y {
		t.Fatalf("pad point %+v inside group screen rect %+v — not padding", pad, render.Rect{X: gbTopLeft.X, Y: gbTopLeft.Y, W: gbBottomRight.X - gbTopLeft.X, H: gbBottomRight.Y - gbTopLeft.Y})
	}
	status, _ := core.FindByID(w, "workflow-status").(*inputs.Label)
	if status == nil {
		t.Fatal("workflow-status missing")
	}
	// The hover ring must light while the compatible drag is over the
	// halo (the guidance the user steers by) and clear on drop, and
	// the drag start must narrate itself on the status line.
	var sawHover, sawHint bool
	g.onFrame = func() {
		if halo.hovered {
			sawHover = true
		}
		if strings.Contains(status.Text, "Dragging") {
			sawHint = true
		}
	}
	before := status.Text
	g.drag(from, pad, 6)
	if !sawHover {
		t.Error("halo never lit its hover ring during the drag")
	}
	if !sawHint {
		t.Error("drag start never narrated itself on the status line")
	}
	if halo.hovered {
		t.Error("halo hover ring stuck on after drop")
	}
	if status.Text == before {
		t.Errorf("status unchanged after padding drop (was %q): the drop never reached commit", before)
	} else if !strings.Contains(status.Text, "Saving") {
		t.Errorf("status after padding drop = %q, want the Saving mark", status.Text)
	}
}

// TestWorkflow_ValidHalosArmDuringDrag pins origin-scoped arming: while
// an s1 badge drags, s1's halos light and s2's stay dark — the diagram
// teaches the same-state rule instead of inviting a cross-state release
// that dies silently. Releasing over empty space drops nothing: no save
// queues and every halo disarms.
func TestWorkflow_ValidHalosArmDuringDrag(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "plugin", Handler: "mci.bugs.fix", Outcomes: map[string]string{"success": "s2"}},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human", Outcomes: map[string]string{"failure": "s3"}},
		"s3": {ID: "s3", Name: "c", Category: "done", Kind: "human"},
	}, Edges: []workflowgraph.Transition{
		{ID: "t1", From: "a", To: "b", Name: "Apply", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "b", To: "c", Name: "Close", Roles: []string{"kind:human"}},
	}}, "")
	g := newGestureHarness(t, w, 960, 700)
	settleWorkflow(w)

	src, _ := core.FindByID(w, "edgegrp-t1").(*inputs.ButtonGroup)
	halo1, _ := core.FindByID(w, "edgegrp-t1-halo").(*dropHalo)
	halo2, _ := core.FindByID(w, "edgegrp-t2-halo").(*dropHalo)
	gr, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	if src == nil || halo1 == nil || halo2 == nil || gr == nil {
		t.Fatal("edge groups or graph missing")
	}
	if halo1.from != "s1" || halo2.from != "s2" {
		t.Fatalf("halo scopes = %q/%q, want s1/s2", halo1.from, halo2.from)
	}
	cards := map[string]*garnishcards.WorkflowStateCard{}
	for _, n := range gr.Nodes() {
		if c, ok := n.Widget.(*garnishcards.WorkflowStateCard); ok {
			cards[n.NodeID] = c
		}
	}
	if len(cards) != 3 {
		t.Fatalf("cards found = %d, want 3 (one per state)", len(cards))
	}
	var sawArmed1, sawArmed2 bool
	var sawCardArmed, sawUnconnectedCardArmed, sawSelfCardArmed bool
	g.onFrame = func() {
		if halo1.armed {
			sawArmed1 = true
		}
		if halo2.armed {
			sawArmed2 = true
		}
		// s2 connects from s1; s3 does not — only the connected card
		// may light.
		if cards["s2"].DropArmed() {
			sawCardArmed = true
		}
		if cards["s3"].DropArmed() {
			sawUnconnectedCardArmed = true
		}
		if cards["s1"].DropArmed() {
			sawSelfCardArmed = true
		}
	}
	g.drag(badgePointOutside(t, w, src, edgeFrameBounds(t, w, "edgegrp-t2")), render.Point{X: 30, Y: 650}, 6)
	if !sawArmed1 {
		t.Error("s1 halo never armed during an s1 badge drag")
	}
	if sawArmed2 {
		t.Error("s2 halo armed during an s1 drag — arming must be origin-scoped")
	}
	if !sawCardArmed {
		t.Error("connected s2 card never armed during an s1 badge drag")
	}
	if sawUnconnectedCardArmed {
		t.Error("unconnected s3 card armed during an s1 drag — only connected states are targets")
	}
	if sawSelfCardArmed {
		t.Error("s1's own card armed during an s1 drag — a self-route is never a reroute")
	}
	if halo1.armed || halo2.armed {
		t.Error("halos still armed after the drag ended")
	}
	for id, c := range cards {
		if c.DropArmed() {
			t.Errorf("card %s still armed after the drag ended", id)
		}
	}
	if len(w.pending) != 0 {
		t.Error("a drop onto empty space must not queue a save")
	}
}

// settleWorkflow pumps Update+Draw until the deferred fit lands, so
// coordinates read afterwards stay valid for a scripted drag: SetGraph
// leaves pendingFit set, and the first pumped frames would otherwise
// ZoomToFit mid-gesture (moving every badge from under pre-read
// points). Edge frames seat deterministically every draw, so a few
// rounds suffice — coordinates must be still, or drags press where the
// badge was instead of where it is.
func settleWorkflow(w *Workflow) {
	img := ebiten.NewImage(960, 700)
	surf := gpu.NewEbitenSurface(img)
	prev := map[string]render.Rect{}
	for i := 0; i < 30; i++ {
		w.Update()
		w.Draw(surf)
		cur := map[string]render.Rect{}
		for _, tr := range w.graphData.Edges {
			if fw, ok := core.FindByID(w, "__graph_edge_edgegrp-"+tr.ID).(core.Widget); ok && fw != nil {
				cur[tr.ID] = fw.Bounds()
			}
		}
		if i > 0 && len(cur) > 0 {
			same := len(cur) == len(prev)
			for k, v := range cur {
				if pv, ok := prev[k]; !ok || pv != v {
					same = false
					break
				}
			}
			if same {
				return
			}
		}
		prev = cur
	}
}

// edgeFrameBounds returns one edge group's frame bounds in screen space:
// edge frames composite their native-size subtree scaled by Zoom, so the
// frame — not the hosted group — owns the screen rect.
func edgeFrameBounds(t *testing.T, w *Workflow, groupID string) render.Rect {
	t.Helper()
	fw, ok := core.FindByID(w, "__graph_edge_"+groupID).(core.Widget)
	if !ok || fw == nil {
		t.Fatalf("badge frame for %s missing", groupID)
	}
	return fw.Bounds()
}

// badgeScreenPoint maps one badge button to screen space through its edge
// frame's own LocalToScreen: inner button bounds are frame-local (the
// frame lays its subtree out once at native size and composites it
// scaled), so only the frame knows the on-screen point a press must land
// on. The button index addresses the group's drag-source slot.
func badgeScreenPoint(t *testing.T, w *Workflow, grp *inputs.ButtonGroup, idx int) render.Point {
	t.Helper()
	fw, ok := core.FindByID(w, "__graph_edge_"+grp.ID()).(interface {
		LocalToScreen(local render.Point) render.ScreenPoint
	})
	if !ok || fw == nil {
		t.Fatalf("badge frame for %s missing", grp.ID())
	}
	btn := grp.Button(idx)
	if btn == nil {
		t.Fatalf("badge %d of %s missing", idx, grp.ID())
	}
	b := btn.Bounds()
	sp := fw.LocalToScreen(render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	return render.Point{X: sp.X, Y: sp.Y}
}

// badgePointOutside returns the screen-space center of one of grp's badges
// that lies outside avoid (usually a neighbor frame): parallel edge groups
// can sit close enough near a shared node that a group's center falls
// inside the neighbor's frame, where a press would die instead of arming
// this group's drag. Any badge works for reroute probes — every trio word
// reroutes when the stored map points elsewhere.
func badgePointOutside(t *testing.T, w *Workflow, grp *inputs.ButtonGroup, avoid render.Rect) render.Point {
	t.Helper()
	for i := 0; i < grp.Len(); i++ {
		if btn := grp.Button(i); btn == nil {
			continue
		}
		p := badgeScreenPoint(t, w, grp, i)
		if p.X < avoid.X || p.X >= avoid.X+avoid.W || p.Y < avoid.Y || p.Y >= avoid.Y+avoid.H {
			return p
		}
	}
	t.Fatal("no badge outside the neighbor halo")
	return render.Point{}
}

// TestWorkflow_CardDropReroutes pins the card as a reroute target:
// dragging an s1 badge onto s2's card reaches commitOutcomeDrop with
// (s1, s2) and marks Saving… — so a state with a single outgoing edge
// still has somewhere to receive a badge. The drop point converts
// through the live viewport (node world rect → screen), never raw
// node coords.
func TestWorkflow_CardDropReroutes(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "plugin", Handler: "mci.bugs.fix", Outcomes: map[string]string{"success": "s2"}},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human"},
		"s3": {ID: "s3", Name: "c", Category: "done", Kind: "human"},
	}, Edges: []workflowgraph.Transition{
		{ID: "t1", From: "a", To: "b", Name: "Apply", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "a", To: "c", Name: "Escalate", Roles: []string{"kind:human"}, Guard: `v2:{"op":"eq","ref":"actor.kind","val":"human"}`},
	}}, "")
	g := newGestureHarness(t, w, 960, 700)
	settleWorkflow(w)

	src, _ := core.FindByID(w, "edgegrp-t1").(*inputs.ButtonGroup)
	gr, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	halo2, _ := core.FindByID(w, "edgegrp-t2-halo").(*dropHalo)
	if src == nil || gr == nil || halo2 == nil {
		t.Fatal("edge group, halo, or graph missing")
	}
	from := badgePointOutside(t, w, src, edgeFrameBounds(t, w, "edgegrp-t2"))
	// The pressed badge varies with layout (whichever trio badge lands
	// outside the neighbor frame), so read its word back by matching the
	// press point against each badge's screen point, and drop on a card
	// it does NOT already route to: success routes to s2 in this graph,
	// so a success press reroutes onto s3 instead. Dropping success on
	// s2 would be a home no-op, not a reroute.
	word := ""
	for i := 0; i < src.Len(); i++ {
		if btn := src.Button(i); btn != nil {
			if p := badgeScreenPoint(t, w, src, i); p == from {
				word, _ = strings.CutPrefix(btn.ID(), src.ID()+"-")
			}
		}
	}
	if word == "" {
		t.Fatal("press point hit no badge")
	}
	targetCard := "s2"
	if word == "success" {
		targetCard = "s3"
	}
	var dst *graphs.GraphNode
	for _, n := range gr.Nodes() {
		if n.NodeID == targetCard {
			dst = n
		}
	}
	if dst == nil {
		t.Fatalf("%s node missing", targetCard)
	}
	gb, zb := gr.Bounds(), gr.Zoom
	to := render.Point{
		X: gb.X + int(math.Round((float64(dst.X)+float64(dst.W)/2-gr.PanX)*zb)),
		Y: gb.Y + int(math.Round((float64(dst.Y)+float64(dst.H)/2-gr.PanY)*zb)),
	}
	status, _ := core.FindByID(w, "workflow-status").(*inputs.Label)
	if status == nil {
		t.Fatal("workflow-status missing")
	}
	before := status.Text
	g.drag(from, to, 6)
	if status.Text == before {
		t.Errorf("status unchanged after card drop (was %q): the drop never reached commit", before)
	} else if !strings.Contains(status.Text, "Saving") {
		t.Errorf("status after card drop = %q, want the Saving mark", status.Text)
	}
}

// TestWorkflow_OutcomeTargetsScopeCards pins the move adjacency built
// at SetGraph: outcomes reroute along existing moves only. s1 reaches
// s2 and s3 here; s2 reaches s3; s3 reaches nowhere.
func TestWorkflow_OutcomeTargetsScopeCards(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(edgeGroupGraph(), "")
	// edgeGroupGraph runs a→b twice (t1 plain, t2 guarded) then b→c:
	// adjacency dedupes the parallel moves, and s3 reaches nowhere.
	if !w.outcomeTargets["s1"]["s2"] || len(w.outcomeTargets["s1"]) != 1 {
		t.Errorf("s1 targets = %v, want exactly {s2}", w.outcomeTargets["s1"])
	}
	if !w.outcomeTargets["s2"]["s3"] || len(w.outcomeTargets["s2"]) != 1 {
		t.Errorf("s2 targets = %v, want exactly {s3}", w.outcomeTargets["s2"])
	}
	if len(w.outcomeTargets["s3"]) != 0 {
		t.Errorf("s3 targets = %v, want none", w.outcomeTargets["s3"])
	}
}

// TestWorkflow_UnconnectedCardDropRejects pins card-level decline: an
// s1 badge dragged onto s3's card (no move connects them) never lights
// the card and queues no save — the decline happens at hover/accept,
// so the commit guard below is only reached by direct callers.
func TestWorkflow_UnconnectedCardDropRejects(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "plugin", Handler: "mci.bugs.fix", Outcomes: map[string]string{"success": "s2"}},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human"},
		"s3": {ID: "s3", Name: "c", Category: "done", Kind: "human"},
	}, Edges: []workflowgraph.Transition{
		{ID: "t1", From: "a", To: "b", Name: "Apply", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "b", To: "c", Name: "Close", Roles: []string{"kind:human"}, Guard: `v2:{"op":"eq","ref":"actor.kind","val":"human"}`},
	}}, "")
	g := newGestureHarness(t, w, 960, 700)
	settleWorkflow(w)

	src, _ := core.FindByID(w, "edgegrp-t1").(*inputs.ButtonGroup)
	gr, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	halo2, _ := core.FindByID(w, "edgegrp-t2-halo").(*dropHalo)
	if src == nil || gr == nil || halo2 == nil {
		t.Fatal("edge group, halo, or graph missing")
	}
	var dst *graphs.GraphNode
	var card3 *garnishcards.WorkflowStateCard
	for _, n := range gr.Nodes() {
		if n.NodeID == "s3" {
			dst = n
			card3, _ = n.Widget.(*garnishcards.WorkflowStateCard)
		}
	}
	if dst == nil || card3 == nil {
		t.Fatal("s3 node/card missing")
	}
	gb, zb := gr.Bounds(), gr.Zoom
	to := render.Point{
		X: gb.X + int(math.Round((float64(dst.X)+float64(dst.W)/2-gr.PanX)*zb)),
		Y: gb.Y + int(math.Round((float64(dst.Y)+float64(dst.H)/2-gr.PanY)*zb)),
	}
	var sawHover bool
	g.onFrame = func() {
		if card3.DropHovered() {
			sawHover = true
		}
	}
	g.drag(badgePointOutside(t, w, src, edgeFrameBounds(t, w, "edgegrp-t2")), to, 6)
	if sawHover {
		t.Error("unconnected card lit hover during an s1 drag")
	}
	if card3.DropHovered() {
		t.Error("unconnected card hover stuck on after the drag")
	}
	if len(w.pending) != 0 {
		t.Error("unconnected drop must not queue a save")
	}
}

// TestWorkflow_CommitOutcomeDropUnconnectedRejects pins the commit
// guard directly: a route with no connecting move declines with an
// explanatory status and queues no save — instead of persisting a
// route the diagram cannot draw. Reached by direct callers; the live
// card declines earlier (see above).
func TestWorkflow_CommitOutcomeDropUnconnectedRejects(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "plugin", Handler: "mci.bugs.fix", Outcomes: map[string]string{"success": "s2"}},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human"},
		"s3": {ID: "s3", Name: "c", Category: "done", Kind: "human"},
	}, Edges: []workflowgraph.Transition{
		{ID: "t1", From: "a", To: "b", Name: "Apply", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "b", To: "c", Name: "Close", Roles: []string{"kind:human"}},
	}}, "")
	ev := &core.DropEvent{
		PayloadType: workflowgraph.OutcomeMime("s1"),
		Payload:     "success",
	}
	if w.commitOutcomeDrop("s1", "s3", ev) {
		t.Fatal("unconnected route should reject")
	}
	if len(w.pending) != 0 {
		t.Error("unconnected route must not queue a save")
	}
	status, _ := core.FindByID(w, "workflow-status").(*inputs.Label)
	if status == nil {
		t.Fatal("workflow-status missing")
	}
	if !strings.Contains(status.Text, "can't route") {
		t.Errorf("status after unconnected commit = %q, want the no-move note", status.Text)
	}
}

// TestEdgeFramesHoldStill pins the deterministic seating: after settling,
// ten more Update+Draw rounds move no badge frame. The graph seats each
// frame from the live route every draw — the same inputs seat the frame
// identically, with no page-side nudging.
func TestEdgeFramesHoldStill(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(edgeGroupGraph(), "")
	newGestureHarness(t, w, 960, 700)
	settleWorkflow(w)

	snapB := map[string]render.Rect{}
	for _, tr := range w.graphData.Edges {
		fw, ok := core.FindByID(w, "__graph_edge_edgegrp-"+tr.ID).(core.Widget)
		if !ok || fw == nil {
			continue
		}
		snapB[tr.ID] = fw.Bounds()
	}
	if len(snapB) == 0 {
		t.Fatal("no badge frames to check")
	}
	img := ebiten.NewImage(960, 700)
	surf := gpu.NewEbitenSurface(img)
	for i := 0; i < 10; i++ {
		w.Update()
		w.Draw(surf)
	}
	for id, want := range snapB {
		fw, ok := core.FindByID(w, "__graph_edge_edgegrp-"+id).(core.Widget)
		if !ok || fw == nil {
			t.Errorf("badge frame for %s vanished", id)
			continue
		}
		if got := fw.Bounds(); got != want {
			t.Errorf("frame %s drifted %+v → %+v after converge — badges must hold still", id, want, got)
		}
	}
}

// TestWorkflow_CardHighlightSurvivesFrameCache pins the production
// compositing path for the drop highlight: node frames rasterise the
// card into an exactly-sized cache, and the border paints from the
// inner Container's self-layer — which repaints only on its own flag.
// Marking just the outer composite re-rasterises the frame around a
// stale layer: every flag, field, and acceptance check passes, yet
// nothing appears. Draws a real card through a real graph node frame
// headless and demands Primary border pixels while armed, none while
// resting.
func TestWorkflow_CardHighlightSurvivesFrameCache(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	card := garnishcards.NewWorkflowStateCard()
	card.SetStateID("s2")
	sz := card.Measure(render.Constraints{MaxW: 400, MaxH: 400})

	gr := graphs.NewGraph("highlight-probe")
	_ = gr.AddNode(&graphs.GraphNode{NodeID: "s2", Widget: card, W: sz.W, H: sz.H})
	gr.Measure(render.Constraints{MaxW: 500, MaxH: 500})
	gr.Layout(render.Rect{X: 0, Y: 0, W: 500, H: 500})

	paint := func() *image.RGBA {
		surf := canvas.NewCPUSurface(500, 500)
		surf.FillRect(image.Rect(0, 0, 500, 500), theme.Active().Tokens.Surface)
		gr.Draw(surf)
		return surf.Image()
	}
	primary := theme.Active().Tokens.Primary
	close := func(a, b color.RGBA) bool {
		dr := int(a.R) - int(b.R)
		dg := int(a.G) - int(b.G)
		db := int(a.B) - int(b.B)
		return dr*dr+dg*dg+db*db < 40*40
	}
	countPrimary := func(img *image.RGBA) int {
		n := 0
		for y := 0; y < 500; y++ {
			for x := 0; x < 500; x++ {
				if px := img.RGBAAt(x, y); px.A >= 0x80 && close(px, primary) {
					n++
				}
			}
		}
		return n
	}
	if got := countPrimary(paint()); got != 0 {
		t.Fatalf("resting frame painted %d Primary pixels", got)
	}
	card.SetArmed(true)
	if got := countPrimary(paint()); got == 0 {
		t.Fatal("armed frame painted no Primary pixels — highlight lost in frame cache")
	}
	card.SetArmed(false)
	if got := countPrimary(paint()); got != 0 {
		t.Fatalf("disarmed frame still paints %d Primary pixels", got)
	}
}

// TestWorkflow_OpenGuardGUISelectsAndExpands pins gate-badge clicks:
// the source state selects and that transition's guard editor opens in
// the side panel.
func TestWorkflow_OpenGuardGUISelectsAndExpands(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(edgeGroupGraph(), "")
	w.openGuardGUI("s1", "t2")
	gr, _ := core.FindByID(w, "workflow-graph").(*graphs.Graph)
	sel := gr.SelectedIDs()
	if len(sel) != 1 || sel[0] != "s1" {
		t.Errorf("selected = %v, want exactly [s1]", sel)
	}
	if host, _ := core.FindByID(w, "panel-guards-host").(*inputs.Container); host == nil || !host.IsVisible() {
		t.Error("guard editor host should be visible with t2 expanded")
	}
	if core.FindByID(w, "panel-guard-ed") == nil {
		t.Error("guard editor for t2 should be expanded in the panel")
	}
}

// TestWorkflow_ExecutorEditReachesSetStateBinding pins the card
// executor save: an executor pick persists through SetStateBinding with
// only the executor set, leaving the model unset. Driven through the
// page's query-func seam (saveBindingField) so no network is involved.
func TestWorkflow_ExecutorEditReachesSetStateBinding(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "plugin"},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human"},
	}}, "")
	b, ok := w.bindingFieldPatch("s1", "executor", "opencode")
	if !ok {
		t.Fatal("bindingFieldPatch should accept executor")
	}
	if b.Executor != "opencode" || b.Model != "" || b.Handler != "" {
		t.Fatalf("patch = %+v, want only the executor set", b)
	}
	var doc string
	var vars map[string]any
	q := func(_ context.Context, d string, v map[string]any) (json.RawMessage, error) {
		doc, vars = d, v
		return json.Marshal(map[string]any{"data": map[string]any{"updateWorkflowStates": map[string]any{"id": "s1"}}})
	}
	if err := w.saveBindingField(q, "s1", "executor", "opencode"); err != nil {
		t.Fatalf("saveBindingField: %v", err)
	}
	if !strings.Contains(doc, "updateWorkflowStates") {
		t.Errorf("mutation doc = %q, want the binding patch shape", doc)
	}
	in, _ := vars["in"].(map[string]any)
	if in["executor"] != "opencode" {
		t.Errorf("input = %v, want executor patched through", vars["in"])
	}
	if _, ok := in["model"]; ok {
		t.Errorf("input = %v, want only the executor in the patch", vars["in"])
	}
	if vars["id"] != "s1" {
		t.Errorf("vars = %v, want the state id", vars)
	}
}

// TestWorkflow_StateCardsSeedExecutorModel pins the stamping path: cards
// stamped from rows carrying executor/model seed their pickers, offer
// the workflow's distinct values as options, and publish edits through
// OnBindingFieldChanged.
func TestWorkflow_StateCardsSeedExecutorModel(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "plugin", Handler: "h", Executor: "opencode", Model: "m1"},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human"},
	}}, "")
	card := w.stateCards["s1"]
	if card == nil {
		t.Fatal("s1 card missing")
	}
	if got := card.Executor(); got != "opencode" {
		t.Errorf("Executor = %q, want the stored binding", got)
	}
	if got := card.Model(); got != "m1" {
		t.Errorf("Model = %q, want the stored binding", got)
	}
	if card.OnBindingFieldChanged == nil {
		t.Error("card should wire OnBindingFieldChanged")
	}
}

// TestWorkflow_LevelEditReachesSetStateBinding pins the card level save:
// level 2 sends level: 2, "Ticket's own level" sends level: null, both in
// the updateWorkflowStates mutation; a value outside 1 to 4 is refused.
func TestWorkflow_LevelEditReachesSetStateBinding(t *testing.T) {
	w := NewWorkflow()
	w.SetGraph(workflowgraph.Graph{Kind: "t", States: map[string]workflowgraph.State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "plugin"},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human"},
	}}, "")
	send := func(value string) (string, map[string]any) {
		var doc string
		var vars map[string]any
		q := func(_ context.Context, d string, v map[string]any) (json.RawMessage, error) {
			doc, vars = d, v
			return json.Marshal(map[string]any{"data": map[string]any{"updateWorkflowStates": map[string]any{"id": "s1"}}})
		}
		if err := w.saveBindingField(q, "s1", "level", value); err != nil {
			t.Fatalf("saveBindingField(%q): %v", value, err)
		}
		in, _ := vars["in"].(map[string]any)
		return doc, in
	}
	doc, in := send("2")
	if !strings.Contains(doc, "updateWorkflowStates") {
		t.Errorf("mutation doc = %q, want the binding patch shape", doc)
	}
	if in["level"] != 2 {
		t.Errorf("input = %v, want level: 2", in)
	}
	if _, in = send(""); in["level"] != nil {
		t.Errorf("input = %v, want level: null", in)
	} else if _, ok := in["level"]; !ok {
		t.Errorf("input = %v, want the level key present as null", in)
	}
	for _, bad := range []string{"0", "5", "x"} {
		if _, ok := w.bindingFieldPatch("s1", "level", bad); ok {
			t.Errorf("bindingFieldPatch accepted level %q", bad)
		}
	}
}
