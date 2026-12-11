package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestMaterializeNode_OpaqueIsLabelledPlaceholder pins the headless half of
// opaque-node preview: the node keeps its id, draws as a box whose first
// child names the callee, and still hosts the children the file adds to it.
func TestMaterializeNode_OpaqueIsLabelledPlaceholder(t *testing.T) {
	reg := catalog.New()
	node := models.NodeJSON{
		Type: sourcetrip.OpaqueType, ID: "strip",
		Props: map[string]interface{}{
			sourcetrip.OpaqueCalleeKey: "newAttachmentStrip",
			sourcetrip.OpaqueCallKey:   `newAttachmentStrip("strip")`,
		},
		Children: []models.NodeJSON{{Type: "Button", ID: "btn", Props: map[string]interface{}{"text": "Go"}}},
	}
	w := MaterializeNode(reg, &node, "")
	if w == nil {
		t.Fatal("opaque node materialized to nil")
	}
	if w.Base().ID() != "strip" {
		t.Errorf("placeholder id = %q, want strip", w.Base().ID())
	}
	kids := w.Children()
	if len(kids) != 2 {
		t.Fatalf("placeholder children = %d, want label + button", len(kids))
	}
	lbl, ok := kids[0].(*inputs.Label)
	if !ok || lbl.Text != "newAttachmentStrip" {
		t.Errorf("first child = %#v, want a Label naming the callee", kids[0])
	}
	if core.FindByID(w, "btn") == nil {
		t.Error("the opaque node's own child was dropped")
	}
}
