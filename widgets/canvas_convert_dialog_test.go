package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/render"
)

// TestCanvas_ConvertRootToDialog_RetypesInPlace covers the dialog-authoring
// flow: right-click the root, "Convert to Dialog". Unlike TabView/StackedWidget
// (which nest because the Build receiver can't be them), a Dialog CAN be the
// root type — the page struct embeds *dialogs.Dialog — so the convert RETYPES
// the root in place, keeps its children and layout, and the live root renders
// inline (DesignMode).
func TestCanvas_ConvertRootToDialog_RetypesInPlace(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})

	rootID := c.doc.Root.ID
	// The default root carries a Vertical layout; it must survive the convert.
	c.doc.Root.Props["layout"] = "Vertical"

	if !c.ConvertNodeType(rootID, "Dialog") {
		t.Fatalf("ConvertNodeType(root → Dialog) should succeed")
	}
	// Retype, not nest: the root itself becomes a Dialog.
	if c.doc.Root.Type != "Dialog" {
		t.Errorf("root type = %q, want Dialog (retyped in place)", c.doc.Root.Type)
	}
	// The dropped Button survives as a direct child (no nesting wrapper).
	if len(c.doc.Root.Children) != 1 || c.doc.Root.Children[0].Type != "Button" {
		t.Fatalf("root children after convert = %v, want one Button", c.doc.Root.Children)
	}
	// Dialog is a layout host: layout/spacing are kept, not stripped.
	if c.doc.Root.Props["layout"] != "Vertical" {
		t.Errorf("root layout = %v, want Vertical kept on the Dialog host", c.doc.Root.Props["layout"])
	}
	// The live root widget is a real Dialog rendering inline (DesignMode).
	cn := c.FindCanvasNode(rootID)
	if cn == nil {
		t.Fatal("root CanvasNode missing after convert")
	}
	dlg, ok := cn.Widget.(*dialogs.Dialog)
	if !ok {
		t.Fatalf("live root widget = %T, want *dialogs.Dialog", cn.Widget)
	}
	if !dlg.DesignMode {
		t.Errorf("Dialog root should have DesignMode set so it paints inline on the canvas")
	}
}

// TestCanvas_ConvertChildToDialog_Rejected verifies Dialog is a root-only
// convert target: a non-root container must not be convertible to a Dialog
// (it would be an overlay with no trigger and no inline paint).
func TestCanvas_ConvertChildToDialog_Rejected(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	// A non-root Container child.
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Container", ID: "panel",
		Props: map[string]interface{}{"layout": "Vertical"},
	}}
	c.Reset(c.doc)

	if c.ConvertNodeType("panel", "Dialog") {
		t.Errorf("converting a non-root node to Dialog must be rejected (root-only)")
	}
	if c.doc.FindByID("panel").Type != "Container" {
		t.Errorf("rejected convert must leave the node unchanged")
	}
}
