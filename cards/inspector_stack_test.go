package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestInspectorStackAlignFields(t *testing.T) {
	hasField := func(in *Inspector, name string) bool {
		for _, r := range in.featuresRows() {
			if r.Field.Name == name {
				return true
			}
		}
		return false
	}

	parent := &models.NodeJSON{Type: "Container", ID: "p", Props: map[string]interface{}{"layout": "Stack"}}
	child := &models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{}}

	in := NewInspector()
	in.SetGridParentFor(func(string) (*models.NodeJSON, int) { return parent, 0 })
	in.SetSelection(child)
	if !hasField(in, "StackAlignH") || !hasField(in, "StackAlignV") {
		t.Fatalf("stack child missing align fields")
	}

	vin := NewInspector()
	vparent := &models.NodeJSON{Type: "Container", ID: "vp", Props: map[string]interface{}{"layout": "Vertical"}}
	vchild := &models.NodeJSON{Type: "Button", ID: "vb", Props: map[string]interface{}{}}
	vin.SetGridParentFor(func(string) (*models.NodeJSON, int) { return vparent, 0 })
	vin.SetSelection(vchild)
	if hasField(vin, "StackAlignH") || hasField(vin, "StackAlignV") {
		t.Errorf("vertical child should not show align fields")
	}

	rin := NewInspector()
	rin.SetSelection(&models.NodeJSON{Type: "Container", ID: "root", Props: map[string]interface{}{}})
	rin.SetRootSelected(true)
	if hasField(rin, "StackAlignH") || hasField(rin, "StackAlignV") {
		t.Errorf("root should not show align fields")
	}

	// choosing Center writes the prop
	in.SetSelection(child)
	var row inputs.PropertyRow
	for _, r := range in.featuresRows() {
		if r.Field.Name == "StackAlignH" {
			row = r
		}
	}
	if row.Key == "" {
		t.Fatal("no StackAlignH row")
	}
	centerVal := row.Field.Options[2].Value
	in.OnPropertyEdited(inputs.PropertyEdited{Key: row.Key, Field: "StackAlignH", Value: centerVal})
	if got := child.Props["StackAlignH"]; got != "Center" {
		t.Errorf("StackAlignH = %v, want Center", got)
	}

	// choosing Stretch removes the prop
	stretchVal := row.Field.Options[0].Value
	in.OnPropertyEdited(inputs.PropertyEdited{Key: row.Key, Field: "StackAlignH", Value: stretchVal})
	if _, ok := child.Props["StackAlignH"]; ok {
		t.Errorf("Stretch should remove prop, got %v", child.Props["StackAlignH"])
	}
}
