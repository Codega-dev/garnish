package widgets

import (
	"fmt"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// TestCanvas_ResetPreservesScrollOffset is the regression for "dropping on a
// long page scrolls me to the top." A structural edit (drop / move / undo)
// rebuilds the canvas tree via Reset, which re-materializes every container
// fresh at scroll offset 0. The Theme page wraps its body in an OverflowAuto
// container; without preserving the offset, every edit flung the view to the
// top. Reset must snapshot and restore each scrolled container's offset.
func TestCanvas_ResetPreservesScrollOffset(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	var kids []models.NodeJSON
	for i := 0; i < 12; i++ {
		kids = append(kids, models.NodeJSON{Type: "Button", ID: fmt.Sprintf("b%d", i)})
	}
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Container", ID: "scroller",
		Props:    map[string]interface{}{"layout": "Vertical", "spacing": 4, "OverflowY": "OverflowAuto"},
		Children: kids,
	}}
	c.Reset(c.doc)
	// Small viewport so the 12-button content overflows and can scroll.
	c.Layout(render.Rect{X: 0, Y: 0, W: 300, H: 150})

	sc, ok := c.FindCanvasNode("scroller").Widget.(canvasScrollable)
	if !ok {
		t.Fatal("scroller is not scrollable — OverflowY=OverflowAuto prop not applied on materialize")
	}
	sc.ScrollTo(0, 80)
	_, scrolledTo := sc.ScrollOffset()
	if scrolledTo == 0 {
		t.Fatal("ScrollTo had no effect — content not taller than viewport")
	}

	// A structural edit rebuilds the whole tree through Reset.
	c.Reset(c.doc)

	sc2, ok := c.FindCanvasNode("scroller").Widget.(canvasScrollable)
	if !ok {
		t.Fatal("scroller missing after Reset")
	}
	if _, y := sc2.ScrollOffset(); y != scrolledTo {
		t.Errorf("scroll offset after Reset = %d, want %d — the rebuild flung the page back to the top", y, scrolledTo)
	}
}
