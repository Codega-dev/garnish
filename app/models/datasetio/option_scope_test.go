package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// relationScopeDataset is an assignee column narrowed to human users — the
// shape behind "a plugin is a legitimate bug owner but a nonsense assignee".
func relationScopeDataset() models.Dataset {
	return models.Dataset{
		Name: "bugs", Target: "bugs-tree", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "assignee.name", Dropdown: "options", FilterSource: &models.ColumnFilterSource{
				Kind: "relation", Table: "users", LabelField: "name", LabelFallback: "email",
				OptionFilterField: "kind", OptionFilterValue: "human", FKField: "assigneeId",
			}},
		},
	}
}

// The authored option scope has to survive the trip through generated source.
// It is a product decision the schema can't re-derive — nothing about Users.kind
// says which value belongs in an assignee picker — so losing it silently puts
// the service accounts back in the list.
func TestRoundTripColumnOptionScope(t *testing.T) {
	got := roundTrip(t, relationScopeDataset())
	fs := got.Columns[0].FilterSource
	if fs == nil {
		t.Fatal("FilterSource lost in the round trip")
	}
	if fs.OptionFilterField != "kind" || fs.OptionFilterValue != "human" {
		t.Errorf("option scope = %q/%q after round trip, want kind/human",
			fs.OptionFilterField, fs.OptionFilterValue)
	}
}

// The emitted option spec carries the scope through to the runtime, or the
// generated app fetches every row and the narrowing exists only in the designer.
func TestEmitColumnOptions_CarriesTheOptionScope(t *testing.T) {
	src, err := EmitBindData([]models.Dataset{relationScopeDataset()},
		bindContext(map[string]string{"bugs-tree": "Tree"}))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, src)
	for _, want := range []string{`FilterField: "kind"`, `FilterValue: "human"`} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted option spec missing %s:\n%s", want, src)
		}
	}
}

// A column with no authored scope must emit none — an empty FilterField would
// otherwise render a filter arg against a field named "", failing the query.
func TestEmitColumnOptions_OmitsAbsentOptionScope(t *testing.T) {
	ds := relationScopeDataset()
	ds.Columns[0].FilterSource.OptionFilterField = ""
	ds.Columns[0].FilterSource.OptionFilterValue = ""
	src, err := EmitBindData([]models.Dataset{ds}, bindContext(map[string]string{"bugs-tree": "Tree"}))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	if strings.Contains(src, "FilterField:") {
		t.Errorf("unscoped column emitted a filter:\n%s", src)
	}
}
