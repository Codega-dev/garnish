package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// splitterDropCanvas builds a laid-out canvas whose root holds a single empty
// Splitter (both panes nil), stretched to fill — the shape produced by dropping
// a Splitter from the palette. Returns the canvas and the splitter's bounds.
func splitterDropCanvas(t *testing.T) (*Canvas, render.Rect) {
	t.Helper()
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{Type: "Splitter", ID: "split"}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	return c, c.FindCanvasNode("split").Bounds()
}

// TestCanvas_DropFillsEmptySplitterPane is the regression for "I can't drop
// widgets into a splitter." An empty Splitter has no pane canvas nodes, and it
// used to be excluded as a drop target outright, so every drop fell through to
// an ancestor and the splitter stayed forever empty. While a pane is empty the
// splitter must accept the drop into its next slot.
func TestCanvas_DropFillsEmptySplitterPane(t *testing.T) {
	c, sb := splitterDropCanvas(t)
	center := render.Point{X: sb.X + sb.W/2, Y: sb.Y + sb.H/2}

	// First drop fills First.
	paletteDrop(c, "Button", center)
	if got := len(c.doc.FindByID("split").Children); got != 1 {
		t.Fatalf("after first drop splitter has %d children, want 1 (the drop fell through instead of filling a pane)", got)
	}

	// Second drop fills Second — the splitter is now full.
	paletteDrop(c, "TextInput", render.Point{X: sb.X + sb.W/2, Y: sb.Y + sb.H/2})
	kids := childTypesOf(c, "split")
	if len(kids) != 2 {
		t.Fatalf("after second drop splitter has %d children, want 2: %v", len(kids), kids)
	}
	if kids[0] != "Button" || kids[1] != "TextInput" {
		t.Errorf("splitter panes = %v, want [Button TextInput] (panes fill First then Second)", kids)
	}
}

// TestCanvas_FullSplitterRejectsThirdChild guards the invariant: once both
// panes are filled the splitter stops being a drop target, so a further drop
// must NOT add a forbidden third child — it falls through to an ancestor.
func TestCanvas_FullSplitterRejectsThirdChild(t *testing.T) {
	c, sb := splitterDropCanvas(t)
	center := render.Point{X: sb.X + sb.W/2, Y: sb.Y + sb.H/2}
	paletteDrop(c, "Button", center)
	paletteDrop(c, "Button", center)
	if got := len(c.doc.FindByID("split").Children); got != 2 {
		t.Fatalf("precondition: splitter should have 2 children, has %d", got)
	}

	beforeRoot := len(c.doc.Root.Children)
	paletteDrop(c, "Button", center)
	if got := len(c.doc.FindByID("split").Children); got != 2 {
		t.Errorf("splitter gained a third child (%d) — a full splitter must reject drops", got)
	}
	// The drop must land somewhere (the root), not vanish.
	if got := len(c.doc.Root.Children); got != beforeRoot+1 {
		t.Errorf("root children = %d, want %d — the rejected drop should fall through to the root", got, beforeRoot+1)
	}
}

// TestCanvas_DropIntoFilledSplitterPaneContainer keeps the fall-through path
// working: when a pane holds a Container, a drop over that pane lands inside the
// Container (innermost wins), not back into the splitter.
func TestCanvas_DropIntoFilledSplitterPaneContainer(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Splitter", ID: "split",
		Children: []models.NodeJSON{
			{Type: "Container", ID: "left", Props: map[string]interface{}{"layout": "Vertical"}},
			{Type: "Container", ID: "right", Props: map[string]interface{}{"layout": "Vertical"}},
		},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	lb := c.FindCanvasNode("left").Bounds()
	paletteDrop(c, "Button", render.Point{X: lb.X + lb.W/2, Y: lb.Y + lb.H/2})

	if got := len(c.doc.FindByID("left").Children); got != 1 {
		t.Errorf("left pane Container has %d children, want 1 (drop should land in the pane container)", got)
	}
	if got := len(c.doc.FindByID("split").Children); got != 2 {
		t.Errorf("splitter children = %d, want 2 (the drop must not re-home into the splitter)", got)
	}
}
