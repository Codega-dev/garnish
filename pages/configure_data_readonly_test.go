package pages

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// openCategoryDerived is the page-set clause a Tree1-like dataset holds: the
// open states the page derives from workflow states.
func openCategoryDerived() models.Ref {
	return models.Ref{
		Kind:    models.RefKindDerived,
		Op:      models.OpIn,
		OnEmpty: models.EmptyDropClause,
		Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
	}
}

// gatedCategoryDerived is the switch-gated shape of a category clause: the
// gate puts it outside the editable row's shape, so stateId keeps rendering
// it as a read-only caption.
func gatedCategoryDerived() models.Ref {
	return models.Ref{
		Kind:    models.RefKindDerived,
		Op:      models.OpIn,
		OnEmpty: models.EmptyDropClause,
		Derived: []models.StatePredicate{{Gate: "sw", Field: "category", Value: "done"}},
	}
}

// readonlyFilterFixture authors a query-bound tickets Tree with a title
// column whose dataset Filter holds the given entries, then opens the wizard
// on it; columnsFor offers stateId, title and kind.
func readonlyFilterFixture(t *testing.T, filter map[string]models.Ref) (*ConfigureData, *models.Document) {
	t.Helper()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.Datasets = []models.Dataset{{
		Name:    "grid",
		Target:  "grid",
		Op:      ops.TableQuery{Field: "tickets"},
		Columns: []models.ColumnBinding{{Field: "title"}},
		Filter:  filter,
	}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsFor = func(string) []string { return []string{"stateId", "title", "kind"} }
	ct := NewConfigureData()
	ct.Configure("grid", cx)
	return ct, doc
}

// assertNoEditAffordance walks a read-only row's descendants: a caption row
// carries no field combo, operator combo, operand editor or remove button.
func assertNoEditAffordance(t *testing.T, w core.Widget) {
	t.Helper()
	for _, c := range w.Children() {
		switch c.(type) {
		case *inputs.Button, *inputs.ComboBox:
			t.Errorf("read-only row carries an edit affordance: %T", c)
		}
		assertNoEditAffordance(t, c)
	}
}

// TestConfigureData_ShowsDerivedReadOnly: a page-set (Derived) clause renders
// as a read-only caption row after the editable rows — a single Label, the
// last child of the clauses host, with no edit affordance under it.
func TestConfigureData_ShowsDerivedReadOnly(t *testing.T) {
	ct, _ := readonlyFilterFixture(t, map[string]models.Ref{
		"stateId": gatedCategoryDerived(),
		"title":   models.RefConstant("x"),
	})
	if len(ct.clauses) != 1 {
		t.Fatalf("editable rows = %d, want 1 (the constant title clause)", len(ct.clauses))
	}
	label, ok := core.FindByID(ct.clausesHost, "fl-ro-stateId").(*inputs.Label)
	if !ok {
		t.Fatal("fl-ro-stateId read-only row missing from the clauses host")
	}
	if want := "State is in: category = done when sw (set by the page)"; label.Text != want {
		t.Errorf("read-only text = %q, want %q", label.Text, want)
	}
	kids := ct.clausesHost.Children()
	if len(kids) != 2 {
		t.Fatalf("clauses host has %d children, want the editable row and the read-only row", len(kids))
	}
	if kids[len(kids)-1] != core.Widget(label) {
		t.Errorf("read-only row is not the last child of the clauses host")
	}
	assertNoEditAffordance(t, label)
}

// TestConfigureData_ReadOnlyOnlyPageSet: with only a page-set entry the
// editable rows are empty, but the read-only row still renders.
func TestConfigureData_ReadOnlyOnlyPageSet(t *testing.T) {
	ct, _ := readonlyFilterFixture(t, map[string]models.Ref{
		"stateId": gatedCategoryDerived(),
	})
	if len(ct.clauses) != 0 {
		t.Fatalf("editable rows = %d, want none", len(ct.clauses))
	}
	if _, ok := core.FindByID(ct.clausesHost, "fl-ro-stateId").(*inputs.Label); !ok {
		t.Fatal("fl-ro-stateId read-only row missing with no editable rows")
	}
}

// TestConfigureData_ReadOnlyRecordScope: a record-scope operand renders as a
// read-only row naming the runtime record.
func TestConfigureData_ReadOnlyRecordScope(t *testing.T) {
	ct, _ := readonlyFilterFixture(t, map[string]models.Ref{
		"parentId": {Kind: models.RefKindRecord, Source: "scope"},
	})
	label, ok := core.FindByID(ct.clausesHost, "fl-ro-parentId").(*inputs.Label)
	if !ok {
		t.Fatal("fl-ro-parentId read-only row missing from the clauses host")
	}
	if want := "Record scope: the open record's id (known at runtime)"; label.Text != want {
		t.Errorf("read-only text = %q, want %q", label.Text, want)
	}
}

// TestConfigureData_ReadOnlyPersistsAndSkipsAdd: persisting merges the
// read-only entry back untouched, and Add condition takes the next free
// field — never a read-only one.
func TestConfigureData_ReadOnlyPersistsAndSkipsAdd(t *testing.T) {
	original := gatedCategoryDerived()
	ct, doc := readonlyFilterFixture(t, map[string]models.Ref{
		"stateId": original,
		"title":   models.RefConstant("x"),
	})
	ct.addClause()
	ct.persistFilters()
	ds := datasetForTarget(doc, "grid")
	if got := ds.Filter["stateId"]; !reflect.DeepEqual(got, original) {
		t.Errorf("read-only stateId ref changed: %+v, want %+v", got, original)
	}
	added, ok := ds.Filter["kind"]
	if !ok {
		t.Fatalf("Add condition did not take the free field 'kind': %+v", ds.Filter)
	}
	if added.Kind != models.RefKindConstant {
		t.Errorf("added clause on kind has kind %v, want %v", added.Kind, models.RefKindConstant)
	}
	if ref := ds.Filter["stateId"]; ref.Kind != models.RefKindDerived {
		t.Errorf("stateId replaced by a non-derived ref: %+v", ref)
	}
}
