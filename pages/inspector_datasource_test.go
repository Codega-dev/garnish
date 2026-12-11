package pages

import (
	"testing"

	"example.com/garnish/app/models"
)

func TestSetDataSource_CreatesDataset(t *testing.T) {
	doc := models.New()
	if got := dataSourceField(doc, "t1"); got != "" {
		t.Fatalf("unbound node source = %q, want empty", got)
	}
	if !setDataSource(doc, "t1", "persons") {
		t.Fatal("setDataSource(persons) returned false, want a change")
	}
	if got := dataSourceField(doc, "t1"); got != "persons" {
		t.Errorf("source = %q, want persons", got)
	}
	ds := datasetForTarget(doc, "t1")
	if ds == nil {
		t.Fatal("no dataset created for t1")
	}
	if ds.Target != "t1" || ds.Name == "" {
		t.Errorf("dataset Target/Name = %q/%q, want t1 / non-empty", ds.Target, ds.Name)
	}
}

func TestSetDataSource_NoChangeWhenSame(t *testing.T) {
	doc := models.New()
	setDataSource(doc, "t1", "persons")
	if setDataSource(doc, "t1", "persons") {
		t.Error("setDataSource with the same table reported a change")
	}
}

// Changing only the source must not wipe the per-column field bindings the
// column kebab authored — that's the whole point of preserving Columns.
func TestSetDataSource_UpdatesAndPreservesColumns(t *testing.T) {
	doc := models.New()
	setDataSource(doc, "t1", "persons")
	datasetForTarget(doc, "t1").Columns = []models.ColumnBinding{{Field: "name"}, {Field: "email"}}

	if !setDataSource(doc, "t1", "groups") {
		t.Fatal("changing the table returned no change")
	}
	if got := dataSourceField(doc, "t1"); got != "groups" {
		t.Errorf("source = %q, want groups", got)
	}
	cols := datasetForTarget(doc, "t1").Columns
	if len(cols) != 2 || cols[0].Field != "name" || cols[1].Field != "email" {
		t.Errorf("Columns not preserved across source change: %+v", cols)
	}
}

func TestSetDataSource_EmptyRemovesDataset(t *testing.T) {
	doc := models.New()
	setDataSource(doc, "t1", "persons")
	if !setDataSource(doc, "t1", "") {
		t.Fatal("clearing the source returned no change")
	}
	if datasetForTarget(doc, "t1") != nil {
		t.Error("dataset not removed on empty source")
	}
	if setDataSource(doc, "t1", "") {
		t.Error("clearing an already-unbound node reported a change")
	}
}

func TestBuildDataSourceSection_DataReadyOnly(t *testing.T) {
	doc := models.New()
	tree := &models.NodeJSON{Type: "Tree", ID: "t1"}
	if sec := buildDataSourceSection(doc, tree, []string{"persons", "groups"}, func() {}); sec == nil {
		t.Error("expected a Data section for a Tree")
	}
	btn := &models.NodeJSON{Type: "Button", ID: "b1"}
	if sec := buildDataSourceSection(doc, btn, []string{"persons"}, func() {}); sec != nil {
		t.Error("expected no Data section for a Button")
	}
}
