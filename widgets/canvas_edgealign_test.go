package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// dragToEdge drives a move-drag of nodeID toward (targetX, its own row Y),
// exercising the canvas press / threshold / move path exactly as the dispatcher
// would. When dwell is true it ticks the per-frame Update long enough to arm the
// edge-align gesture (a stationary cursor fires no move events, so arming lives
// in Update). When release is true it finishes with a mouse-up.
func dragToEdge(t *testing.T, c *Canvas, nodeID string, targetX int, dwell, release bool) {
	t.Helper()
	cn := c.FindCanvasNode(nodeID)
	if cn == nil {
		t.Fatalf("no canvas node %q", nodeID)
	}
	b := cn.Bounds()
	press := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	c.movePressID = nodeID
	c.movePressAt = press
	c.moveActive = false
	left := core.MouseButtonMask(1 << core.MouseButtonLeft)
	// Cross the 8px threshold (activates the move), then move to the edge band.
	c.OnMouseMove(&core.MouseMoveEvent{Pos: render.Point{X: press.X + 12, Y: press.Y + 12}, Buttons: left})
	target := render.Point{X: targetX, Y: press.Y}
	c.OnMouseMove(&core.MouseMoveEvent{Pos: target, Buttons: left})
	if dwell {
		for i := 0; i < edgeAlignDwellFrames; i++ {
			c.Update()
		}
	}
	if release {
		c.OnMouseUp(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: target})
	}
}

func countNodeType(n *models.NodeJSON, typ string) int {
	count := 0
	if n.Type == typ {
		count++
	}
	for i := range n.Children {
		count += countNodeType(&n.Children[i], typ)
	}
	return count
}

func edgeAlignCanvas(t *testing.T) *Canvas {
	t.Helper()
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(8))
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Button", ID: "btnA"},
		{Type: "Button", ID: "btnB"},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 700, H: 420})
	return c
}

// TestCanvas_EdgeAlign_WrapsRight dwells a button against the right edge of its
// vertical parent and asserts it is wrapped in a Horizontal container with the
// spacer on the left (so the button pins right), landing in its original slot.
func TestCanvas_EdgeAlign_WrapsRight(t *testing.T) {
	c := edgeAlignCanvas(t)
	dragToEdge(t, c, "btnB", 680, true, true)

	parentID := canvasDocFindParentID(&c.doc.Root, "btnB")
	if parentID == "" || parentID == c.doc.Root.ID {
		t.Fatalf("btnB was not wrapped (parent=%q)", parentID)
	}
	wrap := c.doc.FindByID(parentID)
	if wrap == nil || wrap.Type != "Container" {
		t.Fatalf("wrapper is not a Container: %+v", wrap)
	}
	if got, _ := wrap.Props["layout"].(string); got != "Horizontal" {
		t.Errorf("wrapper layout = %q, want Horizontal", got)
	}
	if len(wrap.Children) != 2 || wrap.Children[0].Type != "Spacer" || wrap.Children[1].ID != "btnB" {
		t.Fatalf("right-align children = %v, want [Spacer, btnB]", childIDs(wrap))
	}
	if c.doc.Root.Children[1].ID != parentID {
		t.Errorf("wrapper not at btnB's original slot; root = %v", childIDs(&c.doc.Root))
	}
	if c.Selected() != "btnB" {
		t.Errorf("selection = %q, want btnB after wrap", c.Selected())
	}
}

// TestCanvas_EdgeAlign_WrapsLeft dwells against the left edge; the spacer goes on
// the right so the button pins left.
func TestCanvas_EdgeAlign_WrapsLeft(t *testing.T) {
	c := edgeAlignCanvas(t)
	dragToEdge(t, c, "btnB", 20, true, true)

	parentID := canvasDocFindParentID(&c.doc.Root, "btnB")
	wrap := c.doc.FindByID(parentID)
	if wrap == nil || wrap.Type != "Container" {
		t.Fatalf("btnB was not wrapped: %+v", wrap)
	}
	if len(wrap.Children) != 2 || wrap.Children[0].ID != "btnB" || wrap.Children[1].Type != "Spacer" {
		t.Fatalf("left-align children = %v, want [btnB, Spacer]", childIDs(wrap))
	}
}

// TestCanvas_EdgeAlign_QuickDragIgnored guards the deliberateness gate: a drag
// that reaches the edge but releases before the dwell arms must NOT wrap — it is
// treated as a no-op so an accidental flick leaves the tree untouched.
func TestCanvas_EdgeAlign_QuickDragIgnored(t *testing.T) {
	c := edgeAlignCanvas(t)
	dragToEdge(t, c, "btnB", 680, false /* no dwell */, true)

	if n := countNodeType(&c.doc.Root, "Spacer"); n != 0 {
		t.Errorf("quick edge drag created %d spacer(s); want 0", n)
	}
	if ids := childIDs(&c.doc.Root); len(ids) != 2 || ids[0] != "btnA" || ids[1] != "btnB" {
		t.Errorf("quick edge drag disturbed the tree: root = %v, want [btnA, btnB]", ids)
	}
}

// TestCanvas_EdgeAlign_SkipsHorizontalParent asserts the gesture is inert for a
// widget already in a horizontal layout — no double-wrapping; it only applies to
// vertical parents.
func TestCanvas_EdgeAlign_SkipsHorizontalParent(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(8))
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Container", ID: "row", Props: map[string]interface{}{"layout": "Horizontal"},
			Children: []models.NodeJSON{{Type: "Button", ID: "btnA"}, {Type: "Button", ID: "btnB"}}},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 700, H: 420})

	// Dwell but do not release, so we can observe that the gesture never armed.
	dragToEdge(t, c, "btnB", 680, true, false)
	if c.edgeArmed {
		t.Errorf("edge-align armed inside a horizontal parent; want inert")
	}
	if c.edgeDwellSide != 0 {
		t.Errorf("edge-align entered a band inside a horizontal parent (side=%d)", c.edgeDwellSide)
	}
	if n := countNodeType(&c.doc.Root, "Spacer"); n != 0 {
		t.Errorf("edge-align created %d spacer(s) in a horizontal parent; want 0", n)
	}
}
