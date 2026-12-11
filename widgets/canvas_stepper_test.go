package widgets

import (
	"strconv"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// TestCanvas_StepperMaterializeAppliesLabels covers the Stepper-as-labeled-
// child-host path: loading a document whose Stepper node has children carrying
// a stepLabel prop must attach each child as a step with that label on the live
// widget (via the nodeops.StepContainer branch of materializeNode → ApplyStepsInOrder),
// so a saved page reopens with the authored step labels intact.
func TestCanvas_StepperMaterializeAppliesLabels(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Stepper",
		ID:   "stepper",
		Children: []models.NodeJSON{
			{Type: "Container", ID: "s0", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Account"}},
			{Type: "Container", ID: "s1", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Address"}},
			{Type: "Container", ID: "s2", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Review"}},
		},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	st, ok := c.FindCanvasNode("stepper").Widget.(*inputs.Stepper)
	if !ok {
		t.Fatal("stepper node is not a *inputs.Stepper")
	}
	if st.Count() != 3 {
		t.Fatalf("live Stepper has %d steps, want 3", st.Count())
	}
	for i, want := range []string{"Account", "Address", "Review"} {
		if got := st.StepLabel(i); got != want {
			t.Errorf("step %d label: got %q, want %q", i, got, want)
		}
	}
}

// TestCanvas_StepperMaterializeAppliesKeys covers the workflow-bound path: a
// step child carrying a stepKey prop (its workflow state's id, seeded when a
// ticket table is bound) must pin that key on the live step, so the rail can
// navigate and sync by key after a reopen. A child without one stays unkeyed.
func TestCanvas_StepperMaterializeAppliesKeys(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Stepper",
		ID:   "stepper",
		Children: []models.NodeJSON{
			{Type: "Container", ID: "s0", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Detected", "stepKey": "st-detected"}},
			{Type: "Container", ID: "s1", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Fixed", "stepKey": "st-fixed"}},
			{Type: "Container", ID: "s2", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Notes"}},
		},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	st, ok := c.FindCanvasNode("stepper").Widget.(*inputs.Stepper)
	if !ok {
		t.Fatal("stepper node is not a *inputs.Stepper")
	}
	if got := st.StepKey(0); got != "st-detected" {
		t.Errorf("step 0 key: got %q, want st-detected", got)
	}
	if got := st.IndexOfStepKey("st-fixed"); got != 1 {
		t.Errorf("IndexOfStepKey(st-fixed) = %d, want 1", got)
	}
	if got := st.StepKey(2); got != "" {
		t.Errorf("step 2 key: got %q, want \"\" (unkeyed manual step)", got)
	}
}

// stepperCanvas builds a laid-out canvas holding a Stepper with three content
// Containers, one per step.
func stepperCanvas(t *testing.T) (*Canvas, *inputs.Stepper) {
	t.Helper()
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Stepper",
		ID:   "stepper",
		Children: []models.NodeJSON{
			{Type: "Container", ID: "s0", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "One"}},
			{Type: "Container", ID: "s1", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Two"}},
			{Type: "Container", ID: "s2", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Three"}},
		},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	st, ok := c.FindCanvasNode("stepper").Widget.(*inputs.Stepper)
	if !ok {
		t.Fatal("stepper node is not a *inputs.Stepper")
	}
	return c, st
}

// TestCanvas_StepperClickAdvancesAndSelectsContent covers the designer's
// click-to-advance affordance: the materialized Stepper is put in designer mode
// (every step clickable), and advancing the active step — what a click on a
// step's number node does — relayouts and selects that step's content node so
// the user can immediately edit the UI at that step.
func TestCanvas_StepperClickAdvancesAndSelectsContent(t *testing.T) {
	c, st := stepperCanvas(t)

	if !st.InDesigner {
		t.Fatal("materialized Stepper should have InDesigner=true so every step is navigable")
	}
	// Advancing (what a step-node click triggers via the StepChanged hook)
	// selects that step's content node.
	st.SetActiveStep(2)
	if c.selected != "s2" {
		t.Errorf("after advancing to step 2, selected = %q, want \"s2\" (its content node)", c.selected)
	}
	if st.Active() != 2 {
		t.Errorf("live Stepper Active() = %d, want 2", st.Active())
	}
}

// TestCanvas_ResetPreservesActiveStep is the regression for "dropping a widget on
// the Stepper snaps me back to the first step". A drop / move / undo rebuilds the
// whole canvas tree via Reset, which re-materializes every Stepper fresh at step
// 0. The single-node refreshNodeWidget path already restored the shown step; the
// full-tree Reset path did not, so a drop reset it. Reset must snapshot and
// restore the active step too.
func TestCanvas_ResetPreservesActiveStep(t *testing.T) {
	c, st := stepperCanvas(t)
	st.SetActiveStep(2)
	if st.Active() != 2 {
		t.Fatalf("setup: Active() = %d, want 2", st.Active())
	}

	// A structural edit (drop / move / undo) rebuilds the whole tree via Reset.
	c.Reset(c.doc)

	st2, ok := c.FindCanvasNode("stepper").Widget.(*inputs.Stepper)
	if !ok {
		t.Fatal("stepper node missing after Reset")
	}
	if st2.Active() != 2 {
		t.Errorf("after Reset Active() = %d, want 2 — the drop snapped back to step 0", st2.Active())
	}
}

// TestCanvas_StepperRefreshPreservesActiveStep is the regression for "editing a
// step label snaps the canvas back to the first step": an inspector edit rebuilds
// the Stepper from Props via refreshNodeWidget; a fresh Stepper defaults to step
// 0, so the previously-shown step must be restored across the rebuild.
func TestCanvas_StepperRefreshPreservesActiveStep(t *testing.T) {
	c, st := stepperCanvas(t)
	st.SetActiveStep(2)
	if st.Active() != 2 {
		t.Fatalf("setup: Active() = %d, want 2", st.Active())
	}

	c.refreshNodeWidget("stepper") // what an inspector step-header edit triggers

	st2, ok := c.FindCanvasNode("stepper").Widget.(*inputs.Stepper)
	if !ok {
		t.Fatal("stepper node is not a *inputs.Stepper after refresh")
	}
	if st2.Active() != 2 {
		t.Errorf("after refresh Active() = %d, want 2 — the rebuild snapped back to step 0", st2.Active())
	}
	if !st2.InDesigner {
		t.Error("rebuilt Stepper lost InDesigner — steps would no longer be navigable")
	}
}

// TestCanvas_StepperDropSeedsSteps is the regression for "I drag a Stepper into
// a container and nothing lands". A Stepper's steps are child nodes, not a
// scalar prop, so catalog.DefaultProps could not seed them: the dropped Stepper
// held zero steps, measured 0×0, and the user saw an empty container. The drop
// now seeds the steps through catalog.DefaultChildren, and each seed goes
// through the Stepper's own AddStep routing, so the labels ride on the child
// nodes exactly as a hand-added step's would.
func TestCanvas_StepperDropSeedsSteps(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Container", ID: "box",
		Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	c.dropTarget = "box"
	if !c.OnDrop(&core.DropEvent{Payload: "Stepper"}) {
		t.Fatal("OnDrop(Stepper) refused the drop")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	box := c.doc.FindByID("box")
	if len(box.Children) != 1 {
		t.Fatalf("container holds %d children after the drop, want 1", len(box.Children))
	}
	dropped := box.Children[0]
	if dropped.Type != "Stepper" {
		t.Fatalf("dropped node is a %s, want Stepper", dropped.Type)
	}
	if len(dropped.Children) != 3 {
		t.Fatalf("dropped Stepper has %d step nodes, want 3 — it landed empty and renders as nothing", len(dropped.Children))
	}
	for i, want := range []string{"Step 1", "Step 2", "Step 3"} {
		if got := nodeops.StepLabelOf(dropped.Children[i]); got != want {
			t.Errorf("seeded step %d label: got %q, want %q", i, got, want)
		}
	}

	cn := c.FindCanvasNode(dropped.ID)
	if cn == nil {
		t.Fatal("dropped Stepper has no CanvasNode")
	}
	st, ok := cn.Widget.(*inputs.Stepper)
	if !ok {
		t.Fatalf("dropped widget is %T, want *inputs.Stepper", cn.Widget)
	}
	if st.Count() != 3 {
		t.Errorf("live Stepper has %d steps, want 3", st.Count())
	}
	if b := cn.Bounds(); b.W <= 0 || b.H <= 0 {
		t.Errorf("dropped Stepper bounds %+v — an empty footprint is unselectable and invisible", b)
	}
}

// TestCanvas_StepperDragPreviewGoesInline is the regression for "the preview
// isn't working". insertGhostAt only keeps a preview that picked up real bounds
// from the layout pass, so a step-less (0×0) Stepper preview was always
// rejected: the drag fell back to a bare 80×32 outline floating at the cursor
// with nothing drawn inside it. With the preview seeded the same way the drop
// is, the ghost goes live in the target container and the user sees the actual
// Stepper reflow the siblings around it.
func TestCanvas_StepperDragPreviewGoesInline(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Container", ID: "box",
		Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	b := c.FindCanvasNode("box").Bounds()
	pos := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	c.OnDragEnter(&core.DragEvent{Pos: pos, Payload: "Stepper"})
	ev := &core.DragEvent{Pos: pos, Payload: "Stepper"}
	c.OnDragOver(ev)

	if c.dragGhostParentID != "box" {
		t.Fatalf("inline preview host = %q, want \"box\" — the ghost was rejected as zero-sized", c.dragGhostParentID)
	}
	if !ev.PreviewPainted {
		t.Error("PreviewPainted = false — the drag controller still paints its own cursor ghost on top")
	}
	if gb := c.dragGhost.Bounds(); gb.W <= 0 || gb.H <= 0 {
		t.Errorf("preview bounds %+v — nothing is drawn at the drop site", gb)
	}
	if st, ok := c.dragGhost.preview.(*inputs.Stepper); !ok {
		t.Errorf("preview widget is %T, want *inputs.Stepper", c.dragGhost.preview)
	} else if st.Count() != 3 {
		t.Errorf("preview Stepper has %d steps, want 3 — the preview must match what the drop commits", st.Count())
	}
}

// TestCanvas_DropIntoStepperLandsInTheShownStep pins the Stepper's drop rule: a
// drag anywhere over a Stepper resolves to the Container of the step being
// shown, never to the Stepper itself and never to a step the user cannot see.
//
// The Stepper used to take drops directly and insert a step at whichever rail
// slot the cursor picked. A rail slot is a couple of dozen pixels wide and names
// a step that is not the one on screen, so the two end slots were reachable and
// the middle ones were not. Steps are added, removed and renamed from the
// inspector's header gear instead — the same single entry point the other
// collection widgets use.
func TestCanvas_DropIntoStepperLandsInTheShownStep(t *testing.T) {
	c, st := stepperCanvas(t)
	stepperCN := c.FindCanvasNode("stepper")

	if c.isDropTarget("stepper") {
		t.Fatal("the Stepper takes drops directly — a drop can then land on a step nobody is looking at")
	}

	// Sweep the whole widget, rail included. Whatever the cursor is over, the
	// drop must resolve to the shown step or to something outside the Stepper —
	// never into a hidden one.
	shown := c.doc.FindByID("stepper").Children[st.Active()].ID
	hidden := map[string]bool{}
	for i, ch := range c.doc.FindByID("stepper").Children {
		if i != st.Active() {
			hidden[ch.ID] = true
		}
	}
	b := stepperCN.Bounds()
	landedInShown := false
	for y := b.Y; y < b.Y+b.H; y += 4 {
		for _, x := range []int{b.X + 4, b.X + b.W/2, b.X + b.W - 4} {
			target, _ := c.resolveDrop(render.Point{X: x, Y: y}, "")
			if target == "stepper" {
				t.Fatalf("a drop at (%d,%d) resolved to the Stepper itself — it would insert a step at a rail slot", x, y)
			}
			if hidden[target] {
				t.Fatalf("a drop at (%d,%d) resolved to step %q, which is not the step being shown", x, y, target)
			}
			if target == shown {
				landedInShown = true
			}
		}
	}
	if !landedInShown {
		t.Error("no cursor position over the Stepper resolved into the step being shown — the shown step must be droppable")
	}
}

// TestCanvas_DropIntoStepperAddsNoStep is the other half of the rule: a drop the
// Stepper region accepts goes *inside* a step, so the step count never changes.
func TestCanvas_DropIntoStepperAddsNoStep(t *testing.T) {
	c, st := stepperCanvas(t)
	before := st.Count()

	b := c.FindCanvasNode("stepper").Bounds()
	pos := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	c.OnDragEnter(&core.DragEvent{Pos: pos, Payload: "Button"})
	c.OnDragOver(&core.DragEvent{Pos: pos, Payload: "Button"})
	if !c.OnDrop(&core.DropEvent{Payload: "Button", Pos: pos}) {
		t.Fatal("OnDrop over the Stepper refused the drop")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	if st.Count() != before {
		t.Errorf("the Stepper has %d steps after a drop, want %d — dropping must not add a step", st.Count(), before)
	}
	shown := c.doc.FindByID("stepper").Children[st.Active()]
	found := false
	for _, ch := range shown.Children {
		if ch.Type == "Button" {
			found = true
		}
	}
	if !found {
		t.Errorf("the dropped Button is not in the shown step %q (its children: %v)", shown.ID, childIDs(&shown))
	}
}

// starvedStepperCanvas builds a laid-out canvas holding a vertical 12-step
// Stepper in a 100px-tall canvas: the shared content pane (TabView split —
// the active step fills the pane at full height) is a floor strip, so the
// test exercises starvation. Mirrors the training page that surfaced the
// starved-step drops.
func starvedStepperCanvas(t *testing.T) *Canvas {
	t.Helper()
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	labels := []string{"spec", "planning", "generating", "holdout", "baseline",
		"budget", "misfits", "comparing", "mining", "training", "done", "withdrawn"}
	var steps []models.NodeJSON
	for i, lb := range labels {
		steps = append(steps, models.NodeJSON{
			Type: "Container", ID: "step" + strconv.Itoa(i),
			Props: map[string]interface{}{"layout": "Vertical", "stepLabel": lb},
		})
	}
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Stepper", ID: "stepper", Children: steps,
	}}
	c.Reset(c.doc)
	c.FindCanvasNode("stepper").Widget.(*inputs.Stepper).Orientation = inputs.StepperVertical
	c.Layout(render.Rect{X: 0, Y: 0, W: 1200, H: 100})
	return c
}

// TestCanvas_StepperDropExpandsStarvedStep is the regression for "dragging a
// Chat into the spec step flickers and needs pixel-perfect positioning": with
// only the one-rail-row floor alive the step is a ~24px strip, so a ±15px
// cursor move already escapes to the root and the preview bounces in and out.
// While a palette drag hovers the step, the canvas transiently grows the
// stepper to fit the preview: the strip becomes a fat target that holds the
// cursor, and the/Min accommodation is restored on leave/drop.
func TestCanvas_StepperDropExpandsStarvedStep(t *testing.T) {
	c := starvedStepperCanvas(t)
	s0 := c.FindCanvasNode("step0")
	if h := s0.Bounds().H; h > 40 {
		t.Fatalf("setup: starved step is %dpx tall, want a floor strip (<=40) so the test exercises starvation", h)
	}
	preMin := c.FindCanvasNode("stepper").Base().Hints.Min.H
	pos := render.Point{X: s0.Bounds().X + s0.Bounds().W/2, Y: s0.Bounds().Y + s0.Bounds().H/2}

	c.OnDragEnter(&core.DragEvent{Pos: pos, Payload: "Chat"})
	c.OnDragOver(&core.DragEvent{Pos: pos, Payload: "Chat"})

	// The step opens to fit the Chat preview instead of staying a strip.
	if h := c.FindCanvasNode("step0").Bounds().H; h < 100 {
		t.Fatalf("hovered starved step is %dpx tall, want >= 100 (room for the Chat preview)", h)
	}
	// Re-aim at the opened step, the way a user tracks the grown target, and
	// sweep around it: the opened step must hold the cursor.
	b := c.FindCanvasNode("step0").Bounds()
	pos = render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	for dy := -40; dy <= 40; dy += 10 {
		p := render.Point{X: pos.X, Y: pos.Y + dy}
		if target, _ := c.resolveDrop(p, ""); target != "step0" {
			t.Fatalf("cursor %+dpx from the opened step center resolves to %q, want \"step0\" - the target flips", dy, target)
		}
	}
	// The drop commits into the step.
	if !c.OnDrop(&core.DropEvent{Payload: "Chat", Pos: pos}) {
		t.Fatal("OnDrop refused the Chat drop into the expanded step")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 1200, H: 450})
	committed := false
	for _, ch := range c.doc.FindByID("step0").Children {
		if ch.Type == "Chat" {
			committed = true
		}
	}
	if !committed {
		t.Fatalf("the dropped Chat is not in the shown step (its children: %v)", childIDs(c.doc.FindByID("step0")))
	}
	// Leaving a drag restores the transient accommodation.
	c.OnDragEnter(&core.DragEvent{Pos: pos, Payload: "Chat"})
	c.OnDragOver(&core.DragEvent{Pos: pos, Payload: "Chat"})
	c.OnDragLeave(&core.DragEvent{Pos: pos, Payload: "Chat"})
	if got := c.FindCanvasNode("stepper").Base().Hints.Min.H; got != preMin {
		t.Errorf("stepper Min.H = %d after drag-leave, want restored %d - the expansion leaked", got, preMin)
	}
}

// TestCanvas_ChatDropIntoStarvedStepStaysInStep is the cross-boundary
// regression for "I don't seem to be able to drag chat onto a stepper
// step" on the training page: a vertical 12-step stepper in a short canvas
// leaves no room for the active step's content, the leftover budget hits
// zero, and the drop must still resolve into the shown step's Container —
// never fall through to the page root. Fails while glimmer collapses the
// starved content to 0px (see TestStepper_VerticalStarvedContentStaysAlive).
func TestCanvas_ChatDropIntoStarvedStepStaysInStep(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	labels := []string{"spec", "planning", "generating", "holdout", "baseline",
		"budget", "misfits", "comparing", "mining", "training", "done", "withdrawn"}
	var steps []models.NodeJSON
	for i, lb := range labels {
		steps = append(steps, models.NodeJSON{
			Type: "Container", ID: "step" + strconv.Itoa(i),
			Props: map[string]interface{}{"layout": "Vertical", "stepLabel": lb},
		})
	}
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Stepper", ID: "stepper", Children: steps,
	}}
	c.Reset(c.doc)
	c.FindCanvasNode("stepper").Widget.(*inputs.Stepper).Orientation = inputs.StepperVertical
	// Shorter than the 12-node rail alone needs: the content budget is zero.
	c.Layout(render.Rect{X: 0, Y: 0, W: 1200, H: 450})

	s0 := c.doc.FindByID("step0")
	if s0 == nil {
		t.Fatal("shown step has no doc node")
	}
	b := c.FindCanvasNode("step0").Bounds()
	if b.H <= 0 {
		t.Fatalf("starved step content is %dpx tall - the step is a dead surface", b.H)
	}
	pos := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	c.OnDragEnter(&core.DragEvent{Pos: pos, Payload: "Chat"})
	ev := &core.DragEvent{Pos: pos, Payload: "Chat"}
	c.OnDragOver(ev)
	target, _ := c.resolveDrop(pos, "")
	if target != "step0" {
		t.Fatalf("Chat over the shown step resolves to %q, want \"step0\" - the drop escapes the step", target)
	}
	if !c.OnDrop(&core.DropEvent{Payload: "Chat", Pos: pos}) {
		t.Fatal("OnDrop refused the Chat drop into the starved step")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 1200, H: 450})
	for _, ch := range c.doc.FindByID("step0").Children {
		if ch.Type == "Chat" {
			return
		}
	}
	t.Errorf("the dropped Chat is not in the shown step (its children: %v)", childIDs(s0))
}

// TestCanvas_ChatDropIntoStepperLandsInShownStep is the regression for "I
// don't seem to be able to drag chat onto a stepper step": a Chat dragged
// over a Stepper must resolve into the shown step's Container and commit
// there, adding no step — the same rule every other leaf follows.
func TestCanvas_ChatDropIntoStepperLandsInShownStep(t *testing.T) {
	c, st := stepperCanvas(t)
	before := st.Count()

	b := c.FindCanvasNode("stepper").Bounds()
	pos := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	c.OnDragEnter(&core.DragEvent{Pos: pos, Payload: "Chat"})
	ev := &core.DragEvent{Pos: pos, Payload: "Chat"}
	c.OnDragOver(ev)
	if !ev.Accept {
		t.Fatal("OnDragOver refused the Chat drag over the Stepper")
	}
	if !c.OnDrop(&core.DropEvent{Payload: "Chat", Pos: pos}) {
		t.Fatal("OnDrop over the Stepper refused the Chat drop")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	if st.Count() != before {
		t.Errorf("the Stepper has %d steps after a Chat drop, want %d — dropping must not add a step", st.Count(), before)
	}
	shown := c.doc.FindByID("stepper").Children[st.Active()]
	found := false
	for _, ch := range shown.Children {
		if ch.Type == "Chat" {
			found = true
		}
	}
	if !found {
		t.Errorf("the dropped Chat is not in the shown step %q (its children: %v)", shown.ID, childIDs(&shown))
	}
}
