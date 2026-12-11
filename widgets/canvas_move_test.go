package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// TestCanvas_MoveWithinRowLandsAtDrop is the regression for "dragging a widget
// already in a layout to a new spot previews correctly but snaps back on
// drop." A forward same-parent move fed moveNode a post-removal index while
// moveNode also compensated for the removal — the double adjustment dropped
// the node back where it started.
func TestCanvas_MoveWithinRowLandsAtDrop(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type:  "Container",
		ID:    "row",
		Props: map[string]interface{}{"layout": "Horizontal", "spacing": 8},
		Children: []models.NodeJSON{
			{Type: "Button", ID: "a", Props: map[string]interface{}{"Text": "A"}},
			{Type: "Button", ID: "b", Props: map[string]interface{}{"Text": "B"}},
			{Type: "Button", ID: "c", Props: map[string]interface{}{"Text": "C"}},
		},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 200})

	bb := c.FindCanvasNode("b").Bounds()
	cc := c.FindCanvasNode("c").Bounds()
	// A point between B and C — dragging A here should land it after B.
	mid := render.Point{X: (bb.X + bb.W + cc.X) / 2, Y: bb.Y + bb.H/2}

	// Drive the canvas-level node-move: press A, drag to the gap between B and C.
	canvasLevelMove(t, c, "a", mid)

	got := childIDsOf(c, "row")
	want := []string{"b", "a", "c"}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("row order after moving A between B and C = %v, want %v", got, want)
	}
}

// TestCanvas_JitterMoveHomeSlotIsNoOp is the "short click teleports a
// widget" regression: a press that barely crosses the 8px threshold and
// releases over the origin slot must cancel — same doc order, no undo
// step, no mutate — instead of committing a real move through the
// post-removal layout the activation just collapsed.
func TestCanvas_JitterMoveHomeSlotIsNoOp(t *testing.T) {
	mutates := 0
	c := NewCanvas(catalog.New(), models.New(), func(string) {}, func() { mutates++ })
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type:  "Container",
		ID:    "row",
		Props: map[string]interface{}{"layout": "Horizontal", "spacing": 8},
		Children: []models.NodeJSON{
			{Type: "Button", ID: "a", Props: map[string]interface{}{"Text": "A"}},
			{Type: "Button", ID: "b", Props: map[string]interface{}{"Text": "B"}},
			{Type: "Button", ID: "c", Props: map[string]interface{}{"Text": "C"}},
		},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 200})

	bb := c.FindCanvasNode("b").Bounds()
	press := render.Point{X: bb.X + bb.W/2, Y: bb.Y + bb.H/2}
	c.movePressID = "b"
	c.movePressAt = press
	c.moveActive = false
	left := core.MouseButtonMask(1 << core.MouseButtonLeft)
	// Barely over threshold (9 px on one axis > 8 px Chebyshev) but still
	// over B's own slot.
	home := render.Point{X: press.X + 9, Y: press.Y}
	c.OnMouseMove(&core.MouseMoveEvent{Pos: home, Buttons: left})
	if !c.moveActive {
		t.Fatal("jitter past 8px should arm the move drag")
	}
	c.OnMouseUp(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: home})

	if got := childIDsOf(c, "row"); len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Errorf("row order after home-slot release = %v, want [a b c] untouched", got)
	}
	if mutates != 0 {
		t.Errorf("home-slot release fired %d mutates, want none", mutates)
	}
	if c.History().CanUndo() {
		t.Error("home-slot release pushed an undo step for a move that changed nothing")
	}
}

func childIDsOf(c *Canvas, parentID string) []string {
	n := c.doc.FindByID(parentID)
	if n == nil {
		return nil
	}
	out := make([]string, len(n.Children))
	for i := range n.Children {
		out[i] = n.Children[i].ID
	}
	return out
}
