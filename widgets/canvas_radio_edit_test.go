package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// radioCanvas builds a canvas with a single RadioButton (given options) under
// the root and returns the canvas, its live widget, and the node ID.
func radioCanvas(t *testing.T, opts []string) (*Canvas, *inputs.RadioButton, string) {
	t.Helper()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type:  "RadioButton",
		ID:    "radio",
		Props: map[string]interface{}{"Options": opts},
	})
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	cn := c.FindCanvasNode("radio")
	if cn == nil {
		t.Fatal("radio canvas node missing")
	}
	rb, ok := cn.Widget.(*inputs.RadioButton)
	if !ok {
		t.Fatalf("radio widget is %T, want *inputs.RadioButton", cn.Widget)
	}
	return c, rb, "radio"
}

// TestCanvas_RadioButtonSelectable covers the "can't select the radio group"
// bug: a RadioButton placed on the canvas must be Inert so a click selects the
// node instead of being swallowed by the list to toggle an option.
func TestCanvas_RadioButtonSelectable(t *testing.T) {
	_, rb, _ := radioCanvas(t, []string{"A", "B", "C"})
	if !rb.Base().Inert {
		t.Error("canvas RadioButton must be Inert so the node is selectable")
	}
}

// TestCanvas_RadioButtonOptionEditPersists verifies in-place editing of an
// option label writes the new text back to node.Props["Options"] so it
// round-trips through a save.
func TestCanvas_RadioButtonOptionEditPersists(t *testing.T) {
	c, rb, id := radioCanvas(t, []string{"A", "B", "C"})

	rb.BeginEditOption(1)
	if !rb.IsEditing() {
		t.Fatal("BeginEditOption did not enter edit mode")
	}
	// selectAll is armed on begin; the first printable key replaces the buffer.
	for _, r := range "Beta" {
		rb.OnTextInput(r)
	}
	rb.CommitEdit()
	if rb.IsEditing() {
		t.Error("CommitEdit should leave edit mode")
	}

	node := c.doc.FindByID(id)
	// Options is stored as the canonical []interface{} (so the inspector's
	// slice editor reads it); AsInterfaceSlice normalises either shape.
	opts := nodeops.AsInterfaceSlice(node.Props["Options"])
	if len(opts) != 3 || opts[0] != "A" || opts[1] != "Beta" || opts[2] != "C" {
		t.Errorf("Options = %#v, want [A Beta C]", node.Props["Options"])
	}
}

// TestCanvas_RadioButtonEditCancelDiscards verifies Escape (CancelEdit) leaves
// the original option text untouched.
func TestCanvas_RadioButtonEditCancelDiscards(t *testing.T) {
	_, rb, _ := radioCanvas(t, []string{"A", "B", "C"})
	rb.BeginEditOption(0)
	for _, r := range "zzz" {
		rb.OnTextInput(r)
	}
	rb.CancelEdit()
	if rb.Options[0] != "A" {
		t.Errorf("Options[0] = %q after cancel, want %q", rb.Options[0], "A")
	}
}
