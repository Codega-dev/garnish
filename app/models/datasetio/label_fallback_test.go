package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// A relation column's label fallback has to survive the trip through generated
// source. It is derived from the schema at bind time, and a design reopened
// without it would silently go back to blank options for every row whose
// display column is null.
func TestRoundTripColumnLabelFallback(t *testing.T) {
	ds := models.Dataset{
		Name: "grid", Target: "grid", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "assignee.name", Dropdown: "options", FilterSource: &models.ColumnFilterSource{
				Kind: "relation", Table: "users", LabelField: "name", LabelFallback: "email", FKField: "assigneeId",
			}},
		},
	}

	got := roundTrip(t, ds)
	fs := got.Columns[0].FilterSource
	if fs == nil {
		t.Fatal("FilterSource lost in the round trip")
	}
	if fs.LabelField != "name" || fs.LabelFallback != "email" {
		t.Errorf("label/fallback = %q/%q after round trip, want name/email", fs.LabelField, fs.LabelFallback)
	}
}

// The emitted option spec carries the fallback through to the runtime, or the
// generated app fetches only the primary label and has nothing to fall back to.
func TestEmitColumnOptions_CarriesTheLabelFallback(t *testing.T) {
	datasets := []models.Dataset{{
		Name: "bugs", Target: "bugs-tree", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "assignee.name", FilterSource: &models.ColumnFilterSource{
				Kind: "relation", Table: "users", LabelField: "name", LabelFallback: "email", FKField: "assigneeId",
			}},
		},
	}}
	src, err := EmitBindData(datasets, bindContext(map[string]string{"bugs-tree": "Tree"}))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, src)
	want := `Fallback: "email"`
	if !strings.Contains(src, want) {
		t.Errorf("emitted option spec missing %s:\n%s", want, src)
	}
}
