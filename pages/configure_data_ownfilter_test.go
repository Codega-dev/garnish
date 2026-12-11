package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// wizardBoundTableFixture authors a query-bound tickets Tree with two display
// columns (title, status) and the given props + filterable schema columns,
// then opens the wizard on it. The Filter step authors the dataset's
// server-side Filter only — it never seeds funnel clauses.
func wizardBoundTableFixture(t *testing.T, props map[string]any, filterable []string) (*ConfigureData, *models.Document) {
	t.Helper()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "tickets-table", Props: props})
	doc.Datasets = []models.Dataset{{
		Name:    "tickets",
		Target:  "tickets-table",
		Op:      ops.TableQuery{Field: "tickets"},
		Columns: []models.ColumnBinding{{Field: "title"}, {Field: "status"}},
	}}
	committed := 0
	cx := testBindingContext(doc, "tickets-table", bindRows, &committed)
	cx.columnsFor = func(string) []string { return filterable }
	ct := NewConfigureData()
	ct.Configure("tickets-table", cx)
	return ct, doc
}

// TestConfigureData_DoesNotSeedOwnFilters: opening the wizard on a bound,
// funnel-enabled table seeds nothing. The table's own column funnels reach
// the source through the Tree (inputs.FilteringSource), not dataset
// clauses; the Filter step authors the dataset's own Filter only.
func TestConfigureData_DoesNotSeedOwnFilters(t *testing.T) {
	for _, props := range []map[string]any{
		{"ShowFilter": true},
		{},
	} {
		ct, doc := wizardBoundTableFixture(t, props, []string{"title", "status"})
		if ds := datasetForTarget(doc, "tickets-table"); len(ds.Filter) != 0 {
			t.Errorf("props %v: wizard must not seed funnel clauses, got %+v", props, ds.Filter)
		}
		if len(ct.clauses) != 0 {
			t.Errorf("props %v: wizard must show no clause rows, got %d", props, len(ct.clauses))
		}
	}
}

// TestConfigureData_PassesThroughDerived: a switch-gated derived clause (the
// bugs page's exclusion) survives the wizard alongside an edited constant
// clause on another field.
func TestConfigureData_PassesThroughDerived(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.Datasets = []models.Dataset{{
		Name:    "grid",
		Target:  "grid",
		Op:      ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{{Field: "title"}},
		Filter: map[string]models.Ref{
			"stateId": {
				Kind: models.RefKindDerived, Op: models.OpNin, OnEmpty: models.EmptyDropClause,
				Derived: []models.StatePredicate{{Gate: "hide-done", Field: "category", Value: "done"}},
			},
		},
	}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.columnsFor = func(string) []string { return []string{"title", "stateId"} }
	ct := NewConfigureData()
	ct.Configure("grid", cx)

	if len(ct.clauses) != 0 {
		t.Fatalf("derived clause must not render a row, got %d", len(ct.clauses))
	}
	ct.addClause() // constant clause on an unfiltered field coexists with it
	ct.persistFilters()
	ds := datasetForTarget(doc, "grid")
	ref, ok := ds.Filter["stateId"]
	if !ok || ref.Kind != models.RefKindDerived || len(ref.Derived) != 1 || ref.Derived[0].Gate != "hide-done" {
		t.Errorf("derived clause did not survive: %+v", ds.Filter)
	}
	if _, ok := ds.Filter["title"]; !ok {
		t.Errorf("added constant clause missing: %+v", ds.Filter)
	}
}

// TestConfigureData_WidgetOperandRoundTrips: a clause whose operand is
// another widget's output — the master-detail case the Data tab used to own —
// persists a RefKindWidget ref with the widget's single output field and the
// chosen empty policy, and rebuilds into a row showing that pick.
func TestConfigureData_WidgetOperandRoundTrips(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.AddChild("root", models.NodeJSON{Type: "TextInput", ID: "search"})
	doc.Datasets = []models.Dataset{{
		Name:   "grid",
		Target: "grid",
		Op:     ops.TableQuery{Field: "tickets"},
		Filter: map[string]models.Ref{
			"title": {Kind: models.RefKindWidget, Source: "search", Field: "text", Op: models.OpSearch, OnEmpty: models.EmptyDropClause},
		},
	}}
	committed := 0
	cx := testBindingContext(doc, "grid", bindRows, &committed)
	cx.refable = func() []refableWidget {
		return []refableWidget{{ID: "search", Fields: []string{"text"}}}
	}
	ct := NewConfigureData()
	ct.Configure("grid", cx)

	if len(ct.clauses) != 1 {
		t.Fatalf("expected 1 clause row, got %d", len(ct.clauses))
	}
	row := ct.clauses[0]
	if row.kindCombo.Selected != 1 {
		t.Fatalf("widget clause row kind = %d, want 1 (a control's value)", row.kindCombo.Selected)
	}
	if row.widgetCombo == nil || row.widgetCombo.Value() != "search" {
		t.Fatal("widget clause row should show the search widget picked")
	}

	// The row persists back losslessly through persistFilters.
	ct.persistFilters()
	ref := datasetForTarget(doc, "grid").Filter["title"]
	if ref.Kind != models.RefKindWidget || ref.Source != "search" || ref.Field != "text" {
		t.Fatalf("persisted ref = %+v, want widget search.text", ref)
	}
	if ref.Op != models.OpSearch {
		t.Errorf("persisted op = %v, want OpSearch", ref.Op)
	}
	if committed == 0 {
		t.Error("persistFilters must run the host commit hook")
	}
}

// TestConfigureData_ContextOperandRoundTrips: a context-key operand persists
// a RefKindContext ref — the page-context case (e.g. current user id).
func TestConfigureData_ContextOperandRoundTrips(t *testing.T) {
	doc := tableBindingDoc()
	doc.Datasets[0].Filter = map[string]models.Ref{
		"ownerId": {Kind: models.RefKindContext, Source: "userId", Field: "value"},
	}
	committed := 0
	ct := NewConfigureData()
	ct.Configure("grid", testBindingContext(doc, "grid", bindRows, &committed))

	if len(ct.clauses) != 1 {
		t.Fatalf("expected 1 clause row, got %d", len(ct.clauses))
	}
	row := ct.clauses[0]
	if row.kindCombo.Selected != 2 {
		t.Fatalf("context clause row kind = %d, want 2 (a context value)", row.kindCombo.Selected)
	}

	ct.persistFilters()
	ref := datasetForTarget(doc, "grid").Filter["ownerId"]
	if ref.Kind != models.RefKindContext || ref.Source != "userId" {
		t.Fatalf("persisted ref = %+v, want context userId", ref)
	}
}
