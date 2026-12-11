package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// relationDropdownDataset is a table whose assignee column displays a name from
// the joined row but commits the foreign key on this side of the join.
func relationDropdownDataset() []models.Dataset {
	return []models.Dataset{{
		Name: "bugs", Target: "bugs-tree", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "title"},
			{Field: "assignee.name", Dropdown: "options", FilterSource: &models.ColumnFilterSource{
				Kind: "relation", Table: "persons", LabelField: "name", FKField: "assigneeId",
			}},
		},
	}}
}

// TestEmitBindData_CommitPatchesTheRow is the regression for "I picked a new
// assignee and it went back to the old one". The committed value lives in the
// widget, but the row's Record is what a rebuilt cell reads — a column
// invalidation or a re-layout that drops the cell cache would restore the stale
// display. The commit has to write the record too, and for a relation column
// that means both halves: the foreign key it wrote, and the label path it
// shows.
func TestEmitBindData_CommitPatchesTheRow(t *testing.T) {
	got, err := EmitBindData(relationDropdownDataset(), bindContext(map[string]string{"bugs-tree": "Tree"}))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		// the written field
		"gqlsource.SetRecordValue(n.Record, f, text)",
		// the displayed field, resolved through the same option list the cell offered
		`bugs_treeLabelPaths := map[string]string{"assignee.name": "assignee.name"}`,
		"if lp := bugs_treeLabelPaths[field]; lp != \"\" {",
		"gqlsource.SetRecordValue(n.Record, lp, gqlsource.OptionLabel(bugsColumnOptions.For(bugs_treeFieldCols[field]), text))",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("bindData missing %q:\n%s", want, got)
		}
	}
}

// An optimistic patch is only honest if a failed mutation takes it back. The
// mutation error used to be discarded outright, leaving the table showing an
// edit the server rejected.
func TestEmitBindData_FailedCommitReloads(t *testing.T) {
	got, err := EmitBindData(relationDropdownDataset(), bindContext(map[string]string{"bugs-tree": "Tree"}))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	if strings.Contains(got, "_ = bugsSrc.Update(context.Background()") {
		t.Errorf("update error is discarded, so a rejected edit stays on screen:\n%s", got)
	}
	for _, want := range []string{
		"if err := bugsSrc.Update(context.Background(), id, map[string]any{f: text}); err != nil {",
		"bugs_tree.Reload()",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("bindData missing %q:\n%s", want, got)
		}
	}
}

// Only a relation dropdown displays a different field from the one it writes.
// Every other dataset writes one field, so it gets no label-path table to carry
// around.
func TestEmitBindData_NoLabelPathsWithoutRelationDropdown(t *testing.T) {
	datasets := []models.Dataset{{
		Name: "bugs", Target: "bugs-tree", Op: ops.TableQuery{Field: "bugs"},
		Columns: []models.ColumnBinding{
			{Field: "title"},
			{Field: "severity", Dropdown: "options", FilterSource: &models.ColumnFilterSource{
				Kind: "enum", EnumValues: []string{"low", "high"},
			}},
		},
	}}
	got, err := EmitBindData(datasets, bindContext(map[string]string{"bugs-tree": "Tree"}))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if strings.Contains(got, "LabelPaths") {
		t.Errorf("an enum-only table needs no label-path table:\n%s", got)
	}
	if !strings.Contains(got, "gqlsource.SetRecordValue(n.Record, f, text)") {
		t.Errorf("every commit still patches the field it wrote:\n%s", got)
	}
}

// displayPathsFor is index-aligned with the columns, and empty for anything
// that shows the field it writes.
func TestDisplayPathsFor(t *testing.T) {
	ds := relationDropdownDataset()[0]
	got := displayPathsFor(ds)
	if len(got) != 2 || got[0] != "" || got[1] != "assignee.name" {
		t.Errorf("displayPathsFor = %v, want [\"\" \"assignee.name\"]", got)
	}

	plain := models.Dataset{Columns: []models.ColumnBinding{{Field: "title"}}}
	if got := displayPathsFor(plain); got != nil {
		t.Errorf("displayPathsFor(plain) = %v, want nil", got)
	}
}
