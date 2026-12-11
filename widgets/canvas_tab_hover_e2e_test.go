package widgets

import (
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// tabHoverPaletteSource is a palette stand-in: a DragSource shipping the
// widget type under the palette MIME. pages.PaletteItem can't be used
// here — pages imports widgets, so referencing it would cycle.
type tabHoverPaletteSource struct {
	*core.BaseWidget
	typ string
}

func (s *tabHoverPaletteSource) StartDrag(_ render.Point) *dnd.Payload {
	return &dnd.Payload{Type: PaletteMime, Data: s.typ}
}

// liveTabHeaderCenter resolves the header button's center fresh on every
// call. Drag frames and the inline ghost reflow the layout mid-gesture,
// so a center captured before the drag can drift off the button.
func liveTabHeaderCenter(t *testing.T, c *Canvas, idx int) render.Point {
	t.Helper()
	tv, ok := c.FindCanvasNode("tabs").Widget.(*inputs.TabView)
	if !ok {
		t.Fatal("tabs node is not a *TabView")
	}
	btn := tv.HeaderButton(idx)
	if btn == nil {
		t.Fatalf("tab %d has no header button", idx)
	}
	b := btn.Bounds()
	return render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
}

func liveTabActive(t *testing.T, c *Canvas) int {
	t.Helper()
	tv, ok := c.FindCanvasNode("tabs").Widget.(*inputs.TabView)
	if !ok {
		t.Fatal("tabs node is not a *TabView")
	}
	return tv.Active()
}

// TestCanvas_PaletteDragHoverOpensTabAndDropsIntoIt is the requested
// gesture end to end through the production DragController: a palette
// drag dwells on the inactive tab's header, the live TabView opens that
// tab without stealing the drop (the canvas stays the target), and the
// release lands the new widget in the newly opened page — not the one
// that was active when the drag started.
func TestCanvas_PaletteDragHoverOpensTabAndDropsIntoIt(t *testing.T) {
	c, _ := tabDropCanvas(t)
	root := core.NewBaseWidget("tab-hover-e2e-root")
	root.SetBounds(render.Rect{X: 0, Y: 0, W: 1200, H: 800})
	srcBase := core.NewBaseWidget("tab-hover-e2e-src")
	srcBase.SetBounds(render.Rect{X: 900, Y: 10, W: 160, H: 40})
	src := &tabHoverPaletteSource{BaseWidget: srcBase, typ: "Button"}
	root.AddChild(c)
	c.SetParent(root)
	root.AddChild(src)
	src.SetParent(root)

	ctrl := dnd.NewController()
	t0 := time.Now()
	ctrl.OnMouseDown(src, render.Point{X: 910, Y: 20})
	ctrl.OnMouseMove(root, render.Point{X: 930, Y: 20}, t0)
	if !ctrl.Active() {
		t.Fatal("setup: palette drag did not activate past threshold")
	}
	// Seven pumps: entering the canvas inflates the drag frames and
	// reflows the layout under the cursor, so the first header hover can
	// strand off the shifted button and only arm the dwell from the
	// second hover on. The centers are re-resolved live every pump.
	for i := 1; i <= 7; i++ {
		ctrl.OnMouseMove(root, liveTabHeaderCenter(t, c, 1), t0.Add(time.Duration(i*100)*time.Millisecond))
	}
	if got := liveTabActive(t, c); got != 1 {
		t.Fatalf("active tab = %d after header dwell, want 1", got)
	}
	if got := ctrl.CurrentTarget(); got != core.Widget(c) {
		t.Fatalf("drop target changed to %v mid-gesture, want the canvas", got)
	}

	pb := c.FindCanvasNode("page1").Bounds()
	drop := render.Point{X: pb.X + pb.W/2, Y: pb.Y + pb.H/2}
	when := t0.Add(900 * time.Millisecond)
	ctrl.OnMouseMove(root, drop, when)
	ctrl.OnMouseUp(drop, when)
	if got := len(c.doc.FindByID("tabs").Children); got != 2 {
		t.Fatalf("tab count = %d, want 2 (the drop must not spawn a tab)", got)
	}
	if got := len(c.doc.FindByID("page1").Children); got != 1 {
		t.Fatalf("page1 children = %d, want 1 (the dropped Button)", got)
	} else if c.doc.FindByID("page1").Children[0].Type != "Button" {
		t.Errorf("page1 child type = %q, want Button", c.doc.FindByID("page1").Children[0].Type)
	}
	if got := len(c.doc.FindByID("page0").Children); got != 1 {
		t.Errorf("page0 children = %d, want 1 (untouched — the drop belongs to page1)", got)
	}
}

// TestCanvas_MoveDragHoverOpensTabAndMovesIntoIt is the same gesture for
// an existing canvas widget. Move-drags bypass the DragController (the
// press lands on a CanvasNode, never arming a DragSource), so the canvas
// fans the cursor out to hover observers itself in moveDragOverAt —
// without that fan-out this drag would never open the tab.
func TestCanvas_MoveDragHoverOpensTabAndMovesIntoIt(t *testing.T) {
	c, _ := tabDropCanvas(t)
	pressCN := c.FindCanvasNode("lbl0")
	if pressCN == nil {
		t.Fatal("setup: no lbl0 node")
	}
	pb := pressCN.Bounds()
	press := render.Point{X: pb.X + pb.W/2, Y: pb.Y + pb.H/2}
	c.movePressID = "lbl0"
	c.movePressAt = press
	c.moveActive = false
	left := core.MouseButtonMask(1 << core.MouseButtonLeft)
	t0 := time.Now()
	c.OnMouseMove(&core.MouseMoveEvent{
		Pos:     render.Point{X: press.X + 12, Y: press.Y + 12},
		Buttons: left, When: t0,
	})
	if !c.moveActive {
		t.Fatal("setup: move drag did not activate past threshold")
	}
	for i := 1; i <= 5; i++ {
		c.OnMouseMove(&core.MouseMoveEvent{
			Pos:     liveTabHeaderCenter(t, c, 1),
			Buttons: left, When: t0.Add(time.Duration(i*100) * time.Millisecond),
		})
	}
	if got := liveTabActive(t, c); got != 1 {
		t.Fatalf("active tab = %d after header dwell, want 1", got)
	}

	dst := c.FindCanvasNode("page1").Bounds()
	target := render.Point{X: dst.X + dst.W/2, Y: dst.Y + dst.H/2}
	c.OnMouseMove(&core.MouseMoveEvent{Pos: target, Buttons: left, When: t0.Add(700 * time.Millisecond)})
	c.OnMouseUp(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: target})
	if !childHas(c, "page1", "lbl0") {
		t.Errorf("lbl0 did not land in page1 (page1 children=%v)", childIDs(c.doc.FindByID("page1")))
	}
	if childHas(c, "page0", "lbl0") {
		t.Errorf("lbl0 still in page0 (page0 children=%v)", childIDs(c.doc.FindByID("page0")))
	}
	if got := len(c.doc.FindByID("tabs").Children); got != 2 {
		t.Errorf("tab count = %d, want 2 (the move must not spawn a tab)", got)
	}
}
