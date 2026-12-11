package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// TestCanvas_TabDropGhostRoutesToCanvas is the regression for "the ghost draws
// over the tab but it doesn't drop." During a palette drag the canvas inserts a
// live inline preview into the tab page; if that preview is an interactive
// widget (a TextInput) and is hit-testable, a hit-test over it can divert the
// DragController's mouse-up away from the canvas, so OnDrop never fires. The
// preview must be inert, so hit-testing over it falls through to the page,
// whose parent chain reaches the *Canvas DropTarget that accepts the drop.
func TestCanvas_TabDropGhostRoutesToCanvas(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "TabView", ID: "tabs", Props: map[string]interface{}{"tabLabels": []interface{}{"One"}}})
	doc.AddChild("tabs", models.NodeJSON{Type: "Container", ID: "page0", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8}})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	tb := c.FindCanvasNode("tabs").Bounds()
	pos := render.Point{X: tb.X + tb.W/2, Y: tb.Y + tb.H/2}

	c.OnDragEnter(&core.DragEvent{PayloadType: PaletteMime, Payload: "TextInput"})
	ev := &core.DragEvent{PayloadType: PaletteMime, Payload: "TextInput", Pos: pos}
	c.OnDragOver(ev)
	if c.dragGhost == nil || !ev.PreviewPainted {
		t.Fatalf("no inline ghost inserted (dragGhost=%v previewPainted=%v)", c.dragGhost != nil, ev.PreviewPainted)
	}

	// Hit-test at the ghost's own center, the way the DragController does on
	// mouse-up, and walk to the nearest accepting DropTarget.
	gb := c.dragGhost.Bounds()
	gp := render.Point{X: gb.X + gb.W/2, Y: gb.Y + gb.H/2}
	hit := dispatch.HitTest(c, gp)
	if hit == nil {
		t.Fatal("HitTest over the ghost returned nil")
	}
	reached := false
	for w := hit; w != nil; w = w.Parent() {
		if _, ok := w.(*Canvas); ok {
			reached = true
		}
		if dt, isDT := w.(dnd.DropTarget); isDT {
			for _, at := range dt.AcceptedTypes() {
				if at == PaletteMime && reached {
					return // canvas is the nearest accepting target — mouse-up drops
				}
			}
		}
	}
	t.Errorf("over the ghost (%T), routing never reached the Canvas DropTarget — mouse-up there won't drop", hit)
}
