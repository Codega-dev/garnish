package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// TestColumnValuesNoteRoundTrips: a design-time Values note with each of the
// two sources ("schema" with no date/rows, and "data" with a date and row
// count) survives save → reopen with every field intact.
func TestColumnValuesNoteRoundTrips(t *testing.T) {
	ds := models.Dataset{
		Name: "tasks",
		Op:   ops.TableQuery{Field: "tasks"},
		Columns: []models.ColumnBinding{
			{Field: "status", Values: &models.ColumnValues{Source: "schema"}},
			{Field: "priority", Values: &models.ColumnValues{Source: "data", At: "2026-11-27", Rows: 3}},
		},
	}
	got := roundTrip(t, ds)
	assertDatasetEqual(t, got, ds)
	if v := got.Columns[0].Values; v == nil || v.Source != "schema" || v.At != "" || v.Rows != 0 {
		t.Errorf("schema note = %#v, want Source=schema only", v)
	}
	if v := got.Columns[1].Values; v == nil || v.Source != "data" || v.At != "2026-11-27" || v.Rows != 3 {
		t.Errorf("data note = %#v, want Source=data At=2026-11-27 Rows=3", v)
	}
}

// TestColumnValuesNilEmitsNothing: a column with no Values note emits no
// Values key, so a pre-existing dataset is byte-identical to what it emitted
// before the field existed.
func TestColumnValuesNilEmitsNothing(t *testing.T) {
	ds := models.Dataset{
		Name: "tasks",
		Op:   ops.TableQuery{Field: "tasks"},
		Columns: []models.ColumnBinding{
			{Field: "status"},
			{Field: "title", FilterSource: &models.ColumnFilterSource{Kind: "enum", EnumValues: []string{"open", "done"}}},
		},
	}
	src := Emit(ds)
	if strings.Contains(src, "Values: &") {
		t.Fatalf("nil Values emitted a Values key:\n%s", src)
	}
	// Round-tripping must keep the note nil and the emission byte-stable.
	got := roundTrip(t, ds)
	if got.Columns[0].Values != nil || got.Columns[1].Values != nil {
		t.Errorf("round-trip gained a Values note: %#+v / %#+v", got.Columns[0].Values, got.Columns[1].Values)
	}
	if Emit(got) != src {
		t.Errorf("re-emission not byte-identical:\nfirst:  %s\nsecond: %s", src, Emit(got))
	}
}

// TestColumnValuesWithFuncRefused: a Values note is design-time provenance for
// a value list, but a Func column computes its values and an Action column
// renders a button — neither has a list to describe, so both are refused.
func TestColumnValuesWithFuncRefused(t *testing.T) {
	funcDS := models.Dataset{
		Name: "tasks",
		Columns: []models.ColumnBinding{
			{Field: "", Func: &models.FuncCall{Func: "greet", Args: []string{"name"}}, Values: &models.ColumnValues{Source: "schema"}},
		},
	}
	if _, err := emitActionCells(funcDS, "tasks", "recv", "tasks"); err == nil {
		t.Errorf("a Func column with a Values note was accepted, want refusal")
	}
	if err := validateFuncColumn(funcDS, 0, ""); err == nil {
		t.Errorf("validateFuncColumn accepted a Func column with Values, want an error")
	}

	actionDS := models.Dataset{
		Name: "tasks",
		Columns: []models.ColumnBinding{
			{Field: "", Action: &models.ColumnAction{Label: "Delete"}, Values: &models.ColumnValues{Source: "schema"}},
		},
	}
	if err := validateValueNote(actionDS, 0); err == nil {
		t.Errorf("validateValueNote accepted an Action column with Values, want an error")
	}
	if _, err := emitActionCells(actionDS, "tasks", "recv", "tasks"); err == nil {
		t.Errorf("emitActionCells accepted an Action column with Values, want refusal")
	}
}
