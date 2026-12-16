package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

func featureLabels(in *Inspector) []string {
	var out []string
	for _, r := range pageProps(in.FeaturesSource(), "").Items {
		out = append(out, r.Label)
	}
	return out
}

func indexOfLabel(labels []string, want string) int {
	for i, l := range labels {
		if l == want {
			return i
		}
	}
	return -1
}

// TestInspectorGroupsValidationRows: a form field shows a Validation heading
// followed by Required, Error message and Validate on, and choosing "Blur and
// save" writes ValidateOn.
func TestInspectorGroupsValidationRows(t *testing.T) {
	in := NewInspector()
	node := &models.NodeJSON{Type: "TextInput", ID: "name", Props: map[string]interface{}{"Label": "Name"}}
	in.SetSelection(node)
	labels := featureLabels(in)
	h := indexOfLabel(labels, "Validation")
	if h < 0 {
		t.Fatalf("no Validation heading in %v", labels)
	}
	for i, want := range []string{"Required", "Error message", "Validate on"} {
		if h+1+i >= len(labels) || labels[h+1+i] != want {
			t.Fatalf("rows after the heading = %v, want Required, Error message, Validate on", labels[h+1:])
		}
	}
	rows := pageProps(in.FeaturesSource(), "").Items
	if msg := rows[h+2]; !strings.Contains(msg.Field.Doc, "Name is required") {
		t.Errorf("message tooltip = %q, want it to name \"Name is required\"", msg.Field.Doc)
	}
	row := rows[h+3]
	if row.Field.Type != catalog.FieldEnum || len(row.Field.Options) != 2 ||
		row.Field.Options[0].Label != "Save" || row.Field.Options[1].Label != "Blur and save" {
		t.Fatalf("Validate on row = %v %+v, want an enum of Save, Blur and save", row.Field.Type, row.Field.Options)
	}
	in.OnPropertyEdited(inputs.PropertyEdited{Key: row.Key, Field: "ValidateOn", Value: row.Field.Options[1].Value})
	if got := node.Props["ValidateOn"]; got != "ValidateOnBlur" {
		t.Errorf("ValidateOn = %v, want ValidateOnBlur", got)
	}
}

// TestInspectorHidesEditableOnTables: a table with declared columns edits per
// column, so its Editable row is gone; a list with no columns keeps it.
func TestInspectorHidesEditableOnTables(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Tree", ID: "t", Props: map[string]interface{}{
		"Columns": []interface{}{map[string]interface{}{"Title": "A"}},
	}})
	if indexOfLabel(featureLabels(in), "Edit labels in place") >= 0 {
		t.Error("table with Columns still shows the Editable row")
	}
	in.SetSelection(&models.NodeJSON{Type: "Tree", ID: "l", Props: map[string]interface{}{}})
	if indexOfLabel(featureLabels(in), "Edit labels in place") < 0 {
		t.Errorf("column-less list lost its Editable row: %v", featureLabels(in))
	}
}
