package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// TestEmitBindData_ButtonGroupOptions covers the rail's query binding: an
// options-shaped dataset targeting a ButtonGroup projects the single label
// field through a StringAdapter into the group's SetSource seam — the same
// shape a ComboBox gets.
func TestEmitBindData_ButtonGroupOptions(t *testing.T) {
	types := map[string]string{"rail": "ButtonGroup"}
	datasets := []models.Dataset{{
		Name: "rail", Target: "rail", Op: ops.TableQuery{Field: "tickets"},
		Columns: []models.ColumnBinding{{Field: "title"}},
	}}
	got, err := EmitBindData(datasets, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if !strings.Contains(got, "gqlsource.NewStringAdapter(") {
		t.Errorf("rail binding should project rows through a StringAdapter:\n%s", got)
	}
	if !strings.Contains(got, "rail.SetSource(railOptions)") {
		t.Errorf("rail binding should drive the group's SetSource seam:\n%s", got)
	}
	if !strings.Contains(got, `FieldsFromNames([]string{"title"})`) {
		t.Errorf("rail binding should project the label field:\n%s", got)
	}
}

// TestIsOptionsTarget_ButtonGroup covers the gate: a ButtonGroup resolves as
// an options sink alongside the ComboBox and the SelectableList family.
func TestIsOptionsTarget_ButtonGroup(t *testing.T) {
	types := map[string]string{"rail": "ButtonGroup", "combo": "ComboBox", "grid": "Tree"}
	bc := bindContext(types)
	for _, target := range []string{"rail", "combo"} {
		ds := models.Dataset{Name: target, Target: target, Op: ops.TableQuery{Field: "tickets"}}
		if !IsOptionsTarget(ds, bc.Reg, bc.NodeType) {
			t.Errorf("IsOptionsTarget(%s) = false, want true", target)
		}
	}
	ds := models.Dataset{Name: "grid", Target: "grid", Op: ops.TableQuery{Field: "tickets"}}
	if IsOptionsTarget(ds, bc.Reg, bc.NodeType) {
		t.Error("IsOptionsTarget(grid Tree) = true, want false (rows sink, not options)")
	}
}
