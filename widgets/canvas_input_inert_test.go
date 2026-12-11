package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// TestCanvas_LeafInputsAreInertForSelection is the regression for "I can't
// select or drag an input on the canvas." An interactive leaf widget (text /
// number input, combobox, button, …) handles its own clicks, which steals the
// press from the CanvasNode that owns node-selection and the move-drag source.
// On the design surface such a leaf must be inert, so a hit-test resolves to
// the CanvasNode (selectable + movable) rather than the widget.
func TestCanvas_LeafInputsAreInertForSelection(t *testing.T) {
	for _, typ := range []string{"TextInput", "NumberInput", "ComboBox", "Button"} {
		t.Run(typ, func(t *testing.T) {
			doc := models.New()
			c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
			c.Base().SetLayout(layout.NewVerticalLayout(0))
			c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
			if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: typ}) {
				t.Fatalf("%s drop rejected", typ)
			}
			node := &doc.Root.Children[0]
			cn := c.FindCanvasNode(node.ID)
			if cn == nil {
				t.Fatalf("no canvas node for %s", typ)
			}
			if !cn.Widget.Base().Inert {
				t.Errorf("%s on the canvas should be inert so the node is selectable/movable", typ)
			}
			b := cn.Bounds()
			hit := dispatch.HitTest(c, render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
			if hit == nil {
				t.Fatalf("HitTest at the %s center returned nil", typ)
			}
			if _, isNode := hit.(*CanvasNode); !isNode {
				t.Errorf("HitTest over the %s landed on %T, not the CanvasNode — selection/move is stolen", typ, hit)
			}
		})
	}
}

// TestCanvas_ContainersStayLive guards the other half: a container must NOT be
// made inert, or its children stop being hit-testable for selection and it
// stops accepting drops.
func TestCanvas_ContainersStayLive(t *testing.T) {
	doc := models.New()
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Container"}) {
		t.Fatal("Container drop rejected")
	}
	cn := c.FindCanvasNode(doc.Root.Children[0].ID)
	if cn.Widget.Base().Inert {
		t.Error("a Container must stay live (not inert) so children stay hit-testable and drops work")
	}
}

// TestCanvas_LabelInertButStillEditable is the regression for "can't drag a
// label." An editable, selectable-by-default Label would capture the press
// (cursor/selection), so the CanvasNode never gets it and the node can't be
// selected or dragged. The canvas Label must be inert — yet in-place text
// editing must still work, routed through the CanvasNode's double-click.
func TestCanvas_LabelInertButStillEditable(t *testing.T) {
	doc := models.New()
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
		t.Fatal("Label drop rejected")
	}
	node := &doc.Root.Children[0]
	cn := c.FindCanvasNode(node.ID)
	lbl, ok := cn.Widget.(*inputs.Label)
	if !ok {
		t.Fatalf("expected *inputs.Label, got %T", cn.Widget)
	}

	if !lbl.Base().Inert {
		t.Error("a canvas Label must be inert so the node can be selected and dragged")
	}
	if cn.onDoubleClick == nil {
		t.Fatal("label double-click edit hook not installed")
	}
	cn.onDoubleClick(node.ID)
	if !lbl.IsEditing() {
		t.Error("double-click should still enter label edit mode")
	}
}
