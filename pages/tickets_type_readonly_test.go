package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Type column shows the kind's label while the record holds the slug, and
// Created At is a timestamp: neither commits an edit. A column is editable
// only with an Editor, so only Name carries one, and no Mutator guard exists.
func TestTicketsTypeColumnReadOnly(t *testing.T) {
	page := NewTickets()
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("Tree1 missing")
	}
	for _, c := range tree.Columns() {
		switch c.Title {
		case "Name":
			if c.Editor.Kind != inputs.EditText {
				t.Errorf("Name Editor = %v, want EditText", c.Editor.Kind)
			}
		case "Type", "Created At":
			if c.Editor.Kind != inputs.EditNone {
				t.Errorf("%s Editor = %v, want read-only", c.Title, c.Editor.Kind)
			}
		}
	}
	if tree.Editable {
		t.Error("Tree1.Editable is set; editing is per column")
	}
}
