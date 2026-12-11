package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestSelectableEditHook_WritesCanonicalSlice is the producer half: committing
// an in-place option-label edit on the canvas must store Options as the
// canonical []interface{} (the shape DefaultProps / goread / JSON use), not a
// bare []string the inspector's slice editor can't read.
func TestSelectableEditHook_WritesCanonicalSlice(t *testing.T) {
	doc := models.New()
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "RadioButton"}) {
		t.Fatal("drop rejected")
	}
	node := &doc.Root.Children[0]
	rb, ok := c.FindCanvasNode(node.ID).Widget.(*inputs.RadioButton)
	if !ok {
		t.Fatalf("expected *inputs.RadioButton, got %T", c.FindCanvasNode(node.ID).Widget)
	}

	// Simulate the canvas "first click selects, second click edits" commit.
	rb.SelectableList.BeginEditOption(0)
	rb.SelectableList.CommitEdit()

	opt := node.Props["Options"]
	if _, isStrings := opt.([]string); isStrings {
		t.Fatalf("Options stored as []string; the inspector slice editor can't read it")
	}
	got := nodeops.AsInterfaceSlice(opt)
	if len(got) != 2 {
		t.Errorf("Options after in-place edit = %#v (%T), want 2 elements", opt, opt)
	}
}
