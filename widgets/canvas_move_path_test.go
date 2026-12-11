package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// canvasLevelMove drives the single node-move mechanism end to end: the
// canvas-level press / threshold / move / release path. It sets the press
// state the onPress hook would, crosses the 8px drag threshold, moves to
// target, then releases — exercising moveDragOver + commitMoveDrag exactly as
// the dispatcher would in the app. (The drag controller no longer participates
// in node-moves.)
func canvasLevelMove(t *testing.T, c *Canvas, nodeID string, target render.Point) {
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
	c.OnMouseMove(&core.MouseMoveEvent{Pos: render.Point{X: press.X + 12, Y: press.Y + 12}, Buttons: left})
	c.OnMouseMove(&core.MouseMoveEvent{Pos: target, Buttons: left})
	c.OnMouseUp(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: target})
}

func childIDs(n *models.NodeJSON) []string {
	if n == nil {
		return nil
	}
	out := make([]string, len(n.Children))
	for i := range n.Children {
		out[i] = n.Children[i].ID
	}
	return out
}

func childHas(c *Canvas, parentID, childID string) bool {
	p := c.doc.FindByID(parentID)
	if p == nil {
		return false
	}
	for _, ch := range p.Children {
		if ch.ID == childID {
			return true
		}
	}
	return false
}

// TestCanvas_SingleMoveMechanismHandlesContainerAndInert guards the unification
// of the two former node-move mechanisms into one (the canvas-level path). It
// must move both a non-inert container AND an inert leaf (Label) — the inert
// case used to be handled by the now-removed drag-controller path.
func TestCanvas_SingleMoveMechanismHandlesContainerAndInert(t *testing.T) {
	build := func() *Canvas {
		c := newTestCanvas(t)
		c.Base().SetLayout(layout.NewVerticalLayout(8))
		c.doc.Root.Children = []models.NodeJSON{
			{Type: "Container", ID: "boxA", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
				Children: []models.NodeJSON{{Type: "Button", ID: "a_btn"}}},
			{Type: "Container", ID: "mover", Props: map[string]interface{}{"layout": "Vertical"},
				Children: []models.NodeJSON{{Type: "Button", ID: "m_btn"}}},
			{Type: "Label", ID: "lbl", Props: map[string]interface{}{"Text": "drag me"}},
		}
		c.Reset(c.doc)
		c.Layout(render.Rect{X: 0, Y: 0, W: 700, H: 420})
		return c
	}

	t.Run("container", func(t *testing.T) {
		c := build()
		ab := c.FindCanvasNode("boxA").Bounds()
		canvasLevelMove(t, c, "mover", render.Point{X: ab.X + ab.W/2, Y: ab.Y + ab.H/2})
		if !childHas(c, "boxA", "mover") {
			t.Errorf("container move did not commit (boxA children=%v)", childIDs(c.doc.FindByID("boxA")))
		}
	})

	t.Run("inert widget (Label)", func(t *testing.T) {
		c := build()
		ab := c.FindCanvasNode("boxA").Bounds()
		canvasLevelMove(t, c, "lbl", render.Point{X: ab.X + ab.W/2, Y: ab.Y + ab.H/2})
		if !childHas(c, "boxA", "lbl") {
			t.Errorf("inert-widget move did not commit (boxA children=%v)", childIDs(c.doc.FindByID("boxA")))
		}
	})
}
