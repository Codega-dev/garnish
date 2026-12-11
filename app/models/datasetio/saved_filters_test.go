package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// scopedContext is bindContext plus the page coordinates the scope key
// derives from: PackageName + "." + Prefix + "/" + target.
func scopedContext(types map[string]string) BindContext {
	bc := bindContext(types)
	bc.PackageName = "pages"
	bc.Prefix = "Tickets"
	return bc
}

// TestEmitBindData_TreeTargetInstallsSavedFilters: a rows dataset
// targeting a Tree emits the saved-filter store install right after its
// SetSource — the same line the committed pages carry by hand.
func TestEmitBindData_TreeTargetInstallsSavedFilters(t *testing.T) {
	types := map[string]string{"Tree1": "Tree"}
	datasets := []models.Dataset{{
		Name: "tree1", Target: "Tree1", Op: ops.TableQuery{Field: "tickets"},
		Columns: []models.ColumnBinding{{Field: "title"}},
	}}
	got, err := EmitBindData(datasets, scopedContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	setSrc := strings.Index(got, "Tree1.SetSource(tree1Src)")
	if setSrc < 0 {
		t.Fatalf("no Tree SetSource:\n%s", got)
	}
	want := "Tree1.SetSavedFilters(savedfilters.ForTree(cfg, \"pages.Tickets/Tree1\"))"
	idx := strings.Index(got, want)
	if idx < 0 {
		t.Fatalf("no saved-filter install %q:\n%s", want, got)
	}
	if idx < setSrc {
		t.Errorf("install comes before SetSource:\n%s", got)
	}
	if !strings.Contains(got, "if !Tree1.Designer.InDesigner {") {
		t.Errorf("install is not guarded on InDesigner:\n%s", got)
	}
}

// TestEmitBindData_NonTreeTargetSkipsSavedFilters: an options target gets
// no store — saved filters restore a table's query, not an option list.
func TestEmitBindData_NonTreeTargetSkipsSavedFilters(t *testing.T) {
	types := map[string]string{"combo": "ComboBox"}
	datasets := []models.Dataset{{
		Name: "combo", Target: "combo", Op: ops.TableQuery{Field: "users"},
		Columns: []models.ColumnBinding{{Field: "name"}},
	}}
	got, err := EmitBindData(datasets, scopedContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if strings.Contains(got, "SetSavedFilters") {
		t.Errorf("non-Tree target must not install a store:\n%s", got)
	}
}

// TestEmitBindData_ChainedTreeInstallsSavedFilters: a levels dataset still
// targets a Tree, so it gets the install with the page's scope key.
func TestEmitBindData_ChainedTreeInstallsSavedFilters(t *testing.T) {
	types := map[string]string{"Tree1": "Tree"}
	datasets := []models.Dataset{{
		Name: "tree1", Target: "Tree1",
		Levels: []models.LevelBinding{
			{Table: "groups", Label: "name"},
			{Table: "memberships", Label: "name", ParentField: "groupId"},
		},
		Columns: []models.ColumnBinding{{Field: "name"}},
	}}
	if err := ValidateLevels(datasets[0]); err != nil {
		t.Fatalf("levels: %v", err)
	}
	got, err := EmitBindData(datasets, scopedContext(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if !strings.Contains(got, "Tree1.SetSavedFilters(savedfilters.ForTree(cfg, \"pages.Tickets/Tree1\"))") {
		t.Errorf("chained Tree has no saved-filter install:\n%s", got)
	}
}

// TestEmitBindData_FuncSourceTreeInstallsSavedFilters: a function-backed
// Tree declares cfg for the store even though it builds no gqlsource, so
// the emitted body still compiles.
func TestEmitBindData_FuncSourceTreeInstallsSavedFilters(t *testing.T) {
	types := map[string]string{"grid": "Tree"}
	datasets := []models.Dataset{{
		Name:       "grid",
		Target:     "grid",
		SourceFunc: &models.FuncSource{Recv: "Variants", Name: "FieldsSource"},
	}}
	bc := scopedContext(types)
	bc.Prefix = "Variants"
	got, err := EmitBindData(datasets, bc)
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if !strings.Contains(got, "grid.SetSavedFilters(savedfilters.ForTree(cfg, \"pages.Variants/grid\"))") {
		t.Errorf("func-source Tree has no saved-filter install:\n%s", got)
	}
	if !strings.Contains(got, "cfg := appsettings.Load()") {
		t.Errorf("func-source-only page must declare cfg for the store:\n%s", got)
	}
}
