package widgets

import (
	"fmt"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// autoGridCanvas builds the sheet's dashboard shape: a page
// holding an auto-fit grid (min column Space(55), gap Space(4)) of n Cards,
// laid out at w×h.
func autoGridCanvas(t *testing.T, n, w, h int) *Canvas {
	t.Helper()
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	doc := models.New()
	// A slim page margin: the grid's own padding then leaves 3 columns at 760.
	doc.Root.Props = map[string]interface{}{
		"layout": "Vertical",
		"style":  map[string]interface{}{"padLeft": 1, "padRight": 1},
	}
	doc.AddChild("root", models.NodeJSON{
		Type: "Container",
		ID:   "kpi_grid",
		Props: map[string]interface{}{
			"layout": "Grid", "minCol": "space:55", "spacing": "space:4",
		},
	})
	for i := 0; i < n; i++ {
		doc.AddChild("kpi_grid", models.NodeJSON{Type: "Card", ID: fmt.Sprintf("k%d", i)})
	}
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	return c
}

// TestAutoGridChildHasNoWidthHandle: the track decides an auto-fit grid child's
// width, so only the height handle is offered; a fixed grid's child keeps both.
func TestAutoGridChildHasNoWidthHandle(t *testing.T) {
	c := autoGridCanvas(t, 3, 900, 600)
	w, h := c.draggableAxes(c.FindCanvasNode("k0"))
	if w || !h {
		t.Errorf("auto-fit grid child axes = (w=%v, h=%v), want (false, true)", w, h)
	}
	f := gridDnDCanvas(t, 3, 700, 300)
	w, h = f.draggableAxes(f.FindCanvasNode("t0"))
	if !w || !h {
		t.Errorf("fixed grid child axes = (w=%v, h=%v), want (true, true)", w, h)
	}
}

// TestAutoGridCanvasReflows: resizing the canvas frame reflows the grid with no
// designer code — 4, 3 and 1 columns at 1200, 760 and 420.
func TestAutoGridCanvasReflows(t *testing.T) {
	for _, tc := range []struct{ w, cols int }{{1200, 4}, {760, 3}, {420, 1}} {
		c := autoGridCanvas(t, 6, tc.w, 900)
		g, ok := c.FindCanvasNode("kpi_grid").Widget.Base().LayoutEngine().(*layout.GridLayout)
		if !ok {
			t.Fatal("kpi_grid has no grid layout")
		}
		if got := g.Columns(); got != tc.cols {
			t.Errorf("width %d: Columns() = %d, want %d", tc.w, got, tc.cols)
		}
	}
}
