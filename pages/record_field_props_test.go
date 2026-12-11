package pages

import (
	"testing"

	"example.com/garnish/app/models"
)

func propScopeDoc() *models.Document {
	return &models.Document{
		RecordBindings: []models.RecordBinding{{
			Target: "card",
			Fields: []models.RecordFieldBinding{
				{Target: "acc", Column: "name", Field: "Title"},
			},
		}},
	}
}

// One binding per target: writing a property address clears the target's
// primary binding and vice versa, since both feed the same slot and two
// bindings would double-apply.
func TestSetFieldBindingFor_OneBindingPerTarget(t *testing.T) {
	doc := propScopeDoc()
	if !setFieldBindingFor(doc, "card", "acc", "", "title") {
		t.Fatal("writing the primary address should report a change")
	}
	rb := recordForTarget(doc, "card")
	if len(rb.Fields) != 1 || rb.Fields[0].Field != "" || rb.Fields[0].Column != "title" {
		t.Fatalf("primary write should replace the property binding: %+v", rb.Fields)
	}
	if !setFieldBindingFor(doc, "card", "acc", "Title", "name") {
		t.Fatal("writing the property address should report a change")
	}
	rb = recordForTarget(doc, "card")
	if len(rb.Fields) != 1 || rb.Fields[0].Field != "Title" {
		t.Fatalf("property write should replace the primary binding: %+v", rb.Fields)
	}
	// Identical rewrite is a no-op.
	if setFieldBindingFor(doc, "card", "acc", "Title", "name") {
		t.Error("identical rewrite should report no change")
	}
}

// fieldBindingFor reads the exact property match, else a primary binding as
// feeding the conventional primary slot (first Fields property) — display
// grace for legacy docs, never a behavior change.
func TestFieldBindingFor_ExactThenLegacyFallback(t *testing.T) {
	doc := propScopeDoc()
	rb := recordForTarget(doc, "card")
	if col, _, ok := fieldBindingFor(rb, "acc", "Title", "Title"); !ok || col != "name" {
		t.Errorf("exact property match = %q %v, want name/true", col, ok)
	}
	if _, _, ok := fieldBindingFor(rb, "acc", "IconName", "Title"); ok {
		t.Error("unbound property must not match")
	}
	// Legacy primary binding reads as the first property's value.
	setFieldBinding(doc, "card", "acc", "title")
	if col, _, ok := fieldBindingFor(rb, "acc", "Title", "Title"); !ok || col != "title" {
		t.Errorf("legacy primary should display on the first property: %q %v", col, ok)
	}
	if _, _, ok := fieldBindingFor(rb, "acc", "IconName", "Title"); ok {
		t.Error("legacy primary must not display on other properties")
	}
}

// A rewrite carries the replaced entry's reconciliation state: writes
// change the value source, never what refreshRecordFieldOptions owns.
func TestSetFieldBindingFor_CarriesOptions(t *testing.T) {
	doc := propScopeDoc()
	rb := recordForTarget(doc, "card")
	rb.Fields[0].Options = &models.ColumnFilterSource{Kind: "relation", Table: "users"}
	setFieldBindingFor(doc, "card", "acc", "Title", "title")
	if got := recordForTarget(doc, "card").Fields[0].Options; got == nil || got.Table != "users" {
		t.Errorf("rewrite dropped the option source: %+v", recordForTarget(doc, "card").Fields)
	}
}
