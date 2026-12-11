package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// selectDragCanvas stages a Button nested one level deep — the shape where
// "drag the selected widget" and "click again to reach the parent" collide.
func selectDragCanvas(t *testing.T) *widgets.Canvas {
	t.Helper()
	doc := models.New()
	doc.Root.Props["layout"] = "Vertical"
	doc.Root.Children = []models.NodeJSON{
		{Type: "Container", ID: "outer", Props: map[string]interface{}{"layout": "Vertical"},
			Children: []models.NodeJSON{
				{Type: "Button", ID: "btn"},
				{Type: "TextInput", ID: "sib"},
			}},
	}
	c := widgets.NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	return c
}

func centerOf(t *testing.T, c *widgets.Canvas, id string) render.Point {
	t.Helper()
	cn := c.FindCanvasNode(id)
	if cn == nil {
		t.Fatalf("no canvas node %q", id)
	}
	b := cn.Bounds()
	return render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
}

// TestCanvasGesture_DraggingASelectedNodeKeepsItSelected is the regression for
// "click a widget, then drag it, and the designer selects and drags its
// parent." Selection used to commit on mouse-DOWN, and a press on the
// already-selected node looked identical to a repeat click — which is the
// gesture that walks selection up the ancestor chain. So the press that STARTS
// a drag escalated the selection to the parent before the drag had moved a
// pixel.
//
// Driven through the real dispatcher (gestureHarness), because the bug lives in
// how down / move / up are paired, not in any single handler.
func TestCanvasGesture_DraggingASelectedNodeKeepsItSelected(t *testing.T) {
	c := selectDragCanvas(t)
	g := newGestureHarness(t, c, 600, 400)
	g.frame()

	btn := centerOf(t, c, "btn")
	g.click(btn)
	if got := c.Selected(); got != "btn" {
		t.Fatalf("after one click selection = %q, want btn", got)
	}

	// Now drag the selected node. Selection must not move — on ANY frame. A
	// post-drop re-selection would hide a mid-drag escalation that the user
	// sees plainly as the ring and the inspector jumping to the parent.
	var seen []string
	g.onFrame = func() {
		if sel := c.Selected(); len(seen) == 0 || seen[len(seen)-1] != sel {
			seen = append(seen, sel)
		}
	}
	from := centerOf(t, c, "btn")
	sib := centerOf(t, c, "sib")
	g.drag(from, render.Point{X: sib.X, Y: sib.Y + 4}, 6)
	g.onFrame = nil
	for _, sel := range seen {
		if sel != "btn" {
			t.Errorf("selection became %q mid-drag (sequence %v) — the press that starts a drag must not change selection", sel, seen)
			break
		}
	}

	if got := c.Selected(); got != "btn" {
		t.Errorf("after dragging the selected node, selection = %q, want btn — the drag's press was treated as a repeat click and walked up to the parent", got)
	}
}

// TestCanvasGesture_ClickCyclesToParent keeps the idiom the above must not
// break: repeat CLICKS (no drag) still walk selection up the ancestor chain,
// which is how a parent covered by its children is reachable.
func TestCanvasGesture_ClickCyclesToParent(t *testing.T) {
	c := selectDragCanvas(t)
	g := newGestureHarness(t, c, 600, 400)
	g.frame()

	btn := centerOf(t, c, "btn")
	g.click(btn)
	if got := c.Selected(); got != "btn" {
		t.Fatalf("click 1: selection = %q, want btn", got)
	}
	g.click(btn)
	if got := c.Selected(); got != "outer" {
		t.Errorf("click 2: selection = %q, want outer (repeat clicks walk up)", got)
	}
	g.click(btn)
	if got := c.Selected(); got != c.Doc().Root.ID {
		t.Errorf("click 3: selection = %q, want the root (the walk continues)", got)
	}
}

// TestCanvasGesture_DraggingAnUnselectedNodeSelectsIt covers the other half:
// pressing a node that is NOT selected selects it right away, so the ring is
// on the thing you are about to move rather than appearing only on release.
func TestCanvasGesture_DraggingAnUnselectedNodeSelectsIt(t *testing.T) {
	c := selectDragCanvas(t)
	g := newGestureHarness(t, c, 600, 400)
	g.frame()

	sib := centerOf(t, c, "sib")
	g.click(sib)
	if got := c.Selected(); got != "sib" {
		t.Fatalf("precondition: selection = %q, want sib", got)
	}

	// Drag a DIFFERENT, unselected node.
	btn := centerOf(t, c, "btn")
	g.drag(btn, render.Point{X: btn.X + 40, Y: btn.Y + 60}, 6)
	if got := c.Selected(); got != "btn" {
		t.Errorf("after dragging an unselected node, selection = %q, want btn", got)
	}
}

// TestCanvasGesture_DragThenClickStartsAFreshCycle guards the interaction
// between the two: a drag must not leave the ancestor-walk half-armed, or the
// first click after a drag would jump straight to the parent.
func TestCanvasGesture_DragThenClickStartsAFreshCycle(t *testing.T) {
	c := selectDragCanvas(t)
	g := newGestureHarness(t, c, 600, 400)
	g.frame()

	btn := centerOf(t, c, "btn")
	g.click(btn)
	// Aim below sib's midline, read from the live layout: the drop must move
	// btn past sib whatever height the theme gives a field.
	sib := centerOf(t, c, "sib")
	g.drag(centerOf(t, c, "btn"), render.Point{X: btn.X + 30, Y: sib.Y + 4}, 6)
	if got := c.Selected(); got != "btn" {
		t.Fatalf("precondition: selection = %q, want btn after the drag", got)
	}
	if moved, still := centerOf(t, c, "btn"), centerOf(t, c, "sib"); moved.Y <= still.Y {
		t.Fatalf("precondition: btn at y=%d, sib at y=%d — the drag did not move btn below sib", moved.Y, still.Y)
	}
	g.click(centerOf(t, c, "btn"))
	if got := c.Selected(); got != "btn" {
		t.Errorf("the first click after a drag = %q, want btn — the drag left the ancestor walk armed", got)
	}
}
