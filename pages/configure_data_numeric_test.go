package pages

import (
	"testing"
)

// TestWizardBindMarksNumericColumn: binding a field through the wizard seeds the
// new authored column map with ValueKind "number" when the field's schema base
// carries numbers ("int", "decimal"), and leaves a text or date column
// unmarked. The seeded map carries only the header and the value kind — the
// author's Align is not written, so Auto stays implicit.
func TestWizardBindMarksNumericColumn(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsFor = func(string) []string {
		return []string{"label", "quantity", "price", "issuedOn"}
	}
	cx.columnsMeta = func(string) []schemaColumn {
		return []schemaColumn{
			{Name: "label", Base: "text"},
			{Name: "quantity", Base: "int"},
			{Name: "price", Base: "decimal"},
			{Name: "issuedOn", Base: "date"},
		}
	}
	ct := NewConfigureBinding()
	ct.Configure("grid", cx)

	for _, field := range []string{"label", "quantity", "price", "issuedOn"} {
		ct.toggleField(field, true)
	}

	ds := datasetForTarget(doc, "grid")
	if got := len(ds.Columns); got != 4 {
		t.Fatalf("dataset columns = %d, want 4", got)
	}
	node := doc.FindByID("grid")
	maps := colMaps(node)
	if len(maps) != len(ds.Columns) {
		t.Fatalf("authored maps = %d, dataset columns = %d", len(maps), len(ds.Columns))
	}

	want := map[string]string{
		"label":    "",
		"quantity": "number",
		"price":    "number",
		"issuedOn": "",
	}
	for i, field := range ds.Fields() {
		if got := entryString(maps, i, "ValueKind"); got != want[field] {
			t.Errorf("column %q ValueKind = %q, want %q", field, got, want[field])
		}
		// Seeding writes only ValueKind; no Align is authored, so Auto stays
		// implicit and the author's (absent) choice is preserved.
		if _, ok := mapEntry(maps, i)["Align"]; ok {
			t.Errorf("column %q should not carry an authored Align", field)
		}
	}
}

// TestWizardBindMarksNumericColumn_NoSchema: with no typed schema wired (offline,
// or a host that supplies no columnsMeta), binding still authors the column but
// marks nothing — the numeric hint degrades gracefully rather than guessing.
func TestWizardBindMarksNumericColumn_NoSchema(t *testing.T) {
	doc := tableBindingDoc()
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsMeta = nil
	ct := NewConfigureBinding()
	ct.Configure("grid", cx)

	ct.toggleField("quantity", true)

	ds := datasetForTarget(doc, "grid")
	maps := colMaps(doc.FindByID("grid"))
	if len(maps) != len(ds.Columns) || len(maps) != 1 {
		t.Fatalf("authored maps = %v, want 1", maps)
	}
	if got := entryString(maps, 0, "ValueKind"); got != "" {
		t.Errorf("ValueKind = %q, want no mark without a schema", got)
	}
}

// TestAppendSchemaColumnMarksNumeric: the schema dialog's add path seeds the
// same ValueKind "number" for an "int" or "decimal" column, and leaves a text
// column unmarked. base is the DSL base the form authored.
func TestAppendSchemaColumnMarksNumeric(t *testing.T) {
	doc := tableBindingDoc()
	if !appendSchemaColumn(doc, "grid", "tickets", "price", "decimal", nil) {
		t.Fatal("appendSchemaColumn reported no change for the decimal column")
	}
	if !appendSchemaColumn(doc, "grid", "tickets", "label", "text", nil) {
		t.Fatal("appendSchemaColumn reported no change for the text column")
	}
	maps := colMaps(doc.FindByID("grid"))
	if len(maps) != 2 {
		t.Fatalf("authored maps = %v, want 2", maps)
	}
	if got := entryString(maps, 0, "ValueKind"); got != "number" {
		t.Errorf("decimal column ValueKind = %q, want number", got)
	}
	if got := entryString(maps, 1, "ValueKind"); got != "" {
		t.Errorf("text column ValueKind = %q, want no mark", got)
	}
}
