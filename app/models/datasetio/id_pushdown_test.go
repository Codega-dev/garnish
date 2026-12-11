package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// A table's column filters need no binding clauses: the bound Tree hands its
// rules to the gqlsource (an inputs.FilteringSource), which applies them in
// the query over the whole table. bindData therefore emits only the
// dataset's authored Filter — here none — for every column shape. The id
// column also gets no value dropdown (distinct ids are useless as a picker;
// the funnel falls back to free text).
func TestEmitBindData_IdColumnNeedsNoBindingClause(t *testing.T) {
	types := map[string]string{"bugs-table": "Table"}
	datasets := []models.Dataset{{
		Name: "bugsTable", Target: "bugs-table", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "title"},
			{Field: "id"},
		},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if !strings.Contains(got, "Filters: nil") {
		t.Errorf("no authored filter → nil binding filters:\n%s", got)
	}
	if strings.Contains(got, `Key: "id"`) {
		t.Errorf("a column filter must not become a binding clause:\n%s", got)
	}
	if strings.Contains(got, `1: gqlsource.ColumnOptionSpec`) {
		t.Errorf("id column must not get a value-dropdown spec:\n%s", got)
	}
}

// A dotted display path without a relation FilterSource has no filter key
// at all: the gqlsource refuses rules on it (no foreign key to filter), so
// the Tree filters it in memory over the complete row set. bindData emits
// nothing for it either way.
func TestEmitBindData_DottedFieldWithoutRelationHasNoClause(t *testing.T) {
	types := map[string]string{"bugs-table": "Table"}
	datasets := []models.Dataset{{
		Name: "bugsTable", Target: "bugs-table", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "title"},
			{Field: "assignee.name"}, // no FilterSource → no filter key
		},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if strings.Contains(got, `Key: "assignee.name"`) {
		t.Errorf("dotted field must not become a filter key:\n%s", got)
	}
}
