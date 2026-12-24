package pagegen

import "testing"

// TestBinderMarksNumericColumns: a bound column whose DSL base carries numbers
// ("int", "decimal") is marked ValueKind "number" so the table right-aligns it
// by default; a text or date column is left unmarked. The widget's columns and
// the dataset's are index-aligned, so each field's kind is checked positionally
// against the spec field that produced it.
func TestBinderMarksNumericColumns(t *testing.T) {
	spec := PageSpec{
		Entities: []EntitySpec{{
			Kind: EntityTable, Name: "Lines", Fields: []FieldSpec{
				{Name: "label", SQLType: "text"},
				{Name: "quantity", SQLType: "int"},
				{Name: "price", SQLType: "decimal"},
				{Name: "issuedOn", SQLType: "date"},
			},
		}},
		Pages: []PageLayout{{
			Name: "Lines",
			Root: Block{Primitive: "Page", Children: []Block{
				{Primitive: "Table", Entity: "Lines", Fields: []string{"label", "quantity", "price", "issuedOn"}},
			}},
		}},
	}
	page, _, gaps := boundPage(t, spec, LiveSchema{})
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	ds := page.Document.Datasets[0]
	node := page.Document.FindByID(ds.Target)
	if node == nil {
		t.Fatalf("dataset target %q is not in the document", ds.Target)
	}
	widgetCols, _ := node.Props["Columns"].([]any)
	if len(widgetCols) != len(ds.Columns) {
		t.Fatalf("widget has %d columns, dataset has %d", len(widgetCols), len(ds.Columns))
	}
	if len(widgetCols) != 4 {
		t.Fatalf("widget columns = %d, want the 4 spec fields", len(widgetCols))
	}

	// label(text) and issuedOn(date) stay unmarked; quantity(int) and
	// price(decimal) are marked "number".
	wantKinds := []string{"", "number", "number", ""}
	for i, want := range wantKinds {
		col, _ := widgetCols[i].(map[string]any)
		got, _ := col["ValueKind"].(string)
		if got != want {
			t.Errorf("column %d (%v) ValueKind = %q, want %q", i, col["Title"], got, want)
		}
	}
}
