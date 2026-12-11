package datasetio

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

func schemaTestDataset() models.Dataset {
	return models.Dataset{
		Name:   "condFields",
		Target: "cond",
		Op:     ops.TableQuery{Field: "bugs"},
		Schema: &models.SchemaSpec{Fields: []models.SchemaField{
			{Field: "status", Label: "Status", Kind: models.SchemaKindChoice, Options: []string{"open", "closed"}},
			{Field: "points", Label: "Points", Kind: models.SchemaKindNumber},
			{Field: "dueAt", Label: "Due At", Kind: models.SchemaKindDate},
			{Field: "urgent", Kind: models.SchemaKindFlag},
			{Field: "title", Label: "Title", Kind: models.SchemaKindText},
		}},
	}
}

// A field-list dataset must survive the dataset-var round trip, kinds and
// choice values included: a condition that loses its fields on save reopens
// as a free-text box.
func TestEmitParse_SchemaDatasetRoundTrip(t *testing.T) {
	want := schemaTestDataset()
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if !reflect.DeepEqual(got[0].Schema, want.Schema) {
		t.Errorf("Schema = %#v, want %#v", got[0].Schema, want.Schema)
	}
	if got[0].Target != "cond" {
		t.Errorf("Target = %q", got[0].Target)
	}
}

// TestEmitSchemaBinding pins the generated wiring: one SetSchema with a static
// literal — every kind mapped to its predicate constant, a choice carrying its
// options — and no source, query or poll, since a schema reads no rows.
func TestEmitSchemaBinding(t *testing.T) {
	out, err := emitSchemaBinding(schemaTestDataset(), "cond")
	if err != nil {
		t.Fatalf("emitSchemaBinding: %v", err)
	}
	for _, want := range []string{
		`cond.SetSchema(predicate.SliceSchema{`,
		`{Ref: "status", Label: "Status", Kind: predicate.KindChoice, Options: []predicate.Option{{Value: "open", Label: "open"}, {Value: "closed", Label: "closed"}}}`,
		`{Ref: "points", Label: "Points", Kind: predicate.KindNumber}`,
		`{Ref: "dueAt", Label: "Due At", Kind: predicate.KindDate}`,
		`{Ref: "urgent", Kind: predicate.KindFlag}`,
		`{Ref: "title", Label: "Title", Kind: predicate.KindText}`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("binding is missing %q\n--- got ---\n%s", want, out)
		}
	}
	for _, never := range []string{"gqlsource.", "Watch(", "OnUpdate", "SetSource("} {
		if strings.Contains(out, never) {
			t.Errorf("a schema binding must read no rows, but emits %q\n%s", never, out)
		}
	}

	empty := schemaTestDataset()
	empty.Schema.Fields = nil
	if _, err := emitSchemaBinding(empty, "cond"); err == nil {
		t.Error("a field list with no fields must refuse to emit")
	}
}

// TestIsSchemaTarget routes by the widget's declaration (DataShapeSchema), not
// by its type name: a schema dataset on anything else is not a schema target.
func TestIsSchemaTarget(t *testing.T) {
	reg := catalog.New()
	ds := schemaTestDataset()
	types := map[string]string{"cond": "Condition", "lbl": "Label"}
	nodeType := func(id string) string { return types[id] }
	if !IsSchemaTarget(ds, reg, nodeType) {
		t.Fatal("a schema dataset on a Condition must be a schema target")
	}
	ds.Target = "lbl"
	if IsSchemaTarget(ds, reg, nodeType) {
		t.Error("a schema dataset on a Label must not route to the schema binding")
	}
	ds.Target, ds.Schema = "cond", nil
	if IsSchemaTarget(ds, reg, nodeType) {
		t.Error("a rows dataset on a Condition is not a schema target")
	}
}
