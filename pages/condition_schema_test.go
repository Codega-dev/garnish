package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/predicate"
)

// TestConditionSchemaScopedByWhereTheFieldLives: a widget-level field's
// conditions may read other widgets' values and the enclosing record's
// columns (typed from the server schema); a per-row field's read the table's
// columns and row state.
func TestConditionSchemaScopedByWhereTheFieldLives(t *testing.T) {
	d := newTestDesigner(t)
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "statusPick", Props: map[string]interface{}{"Options": []interface{}{"open", "locked"}}})
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "form"})
	doc.AddChild("form", models.NodeJSON{Type: "Button", ID: "saveBtn"})
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "tickets"})
	doc.RecordBindings = []models.RecordBinding{{Op: ops.TableQuery{Field: "tickets"}, Target: "form"}}
	d.canvas.Reset(doc)
	d.schemaFieldsCache = map[string][]schemaColumn{"tickets": {
		{Name: "status", Base: "enum", EnumValues: []string{"open", "closed"}},
		{Name: "points", Base: "int"},
		{Name: "ownerId", Base: "uuid", IsFK: true},
	}}
	d.schemaFieldsDir, d.schemaFieldsDone = ".", true

	s := d.conditionSchema("saveBtn", false)
	if s == nil {
		t.Fatal("a widget-level field has a schema")
	}
	if _, ok := s.Field("saveBtn.value"); ok {
		t.Error("a widget does not compare against itself")
	}
	pick, ok := s.Field("statusPick.value")
	if !ok {
		t.Fatal("another widget's value must be offered")
	}
	if pick.Kind != predicate.KindChoice || len(pick.Options) != 2 {
		t.Errorf("a selector's value is a choice over its options, got %+v", pick)
	}
	status, ok := s.Field("record.status")
	if !ok || status.Kind != predicate.KindChoice || len(status.Options) != 2 {
		t.Errorf("record.status = %+v %v, want a choice over the enum", status, ok)
	}
	if f, ok := s.Field("record.points"); !ok || f.Kind != predicate.KindNumber {
		t.Errorf("record.points = %+v %v, want a number", f, ok)
	}
	if _, ok := s.Field("record.ownerId"); ok {
		t.Error("a foreign key is not offered")
	}

	// Outside a record scope there is no record to read.
	if outside := d.conditionSchema("statusPick", false); outside != nil {
		if _, ok := outside.Field("record.status"); ok {
			t.Error("a widget outside every record scope must not offer record refs")
		}
	}

	// A per-row field reads the table's columns and row state.
	rows := d.conditionSchema("tickets", true)
	if rows == nil {
		t.Fatal("a per-row field on a table has a schema")
	}
	if _, ok := rows.Field("state.selected"); !ok {
		t.Error("row state must be offered to per-row conditions")
	}
}

// TestConditionPickerListsCheckbox: a Checkbox's checkedness is a condition
// input: "apply-discount checked", compared as a flag.
func TestConditionPickerListsCheckbox(t *testing.T) {
	d := newTestDesigner(t)
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Checkbox", ID: "apply-discount", Props: map[string]interface{}{"Options": []interface{}{"Apply discount"}}})
	doc.AddChild("root", models.NodeJSON{Type: "TextInput", ID: "discount-code"})
	d.canvas.Reset(doc)

	s := d.conditionSchema("discount-code", false)
	if s == nil {
		t.Fatal("a widget-level field has a schema")
	}
	f, ok := s.Field("apply-discount.checked")
	if !ok {
		t.Fatal("the Checkbox's checked output is not offered")
	}
	if f.Kind != predicate.KindFlag {
		t.Errorf("checked kind = %v, want Flag", f.Kind)
	}
	if f.Label != "apply-discount checked" {
		t.Errorf("checked label = %q", f.Label)
	}
}
