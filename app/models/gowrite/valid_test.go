package gowrite

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// tableOp is a plain table fetch for validity fixtures.
func tableOp(field string) ops.TableQuery { return ops.TableQuery{Field: field} }

// TestValidDatasets_OptionsSurviveOnButtonGroup pins the rail validity
// rule: an options-shaped dataset survives on a ButtonGroup target (each
// row's label becomes one destination button), so a bound rail emits the
// SetSource its widget now takes.
func TestValidDatasets_OptionsSurviveOnButtonGroup(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "rail"})
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "plain"})
	doc.Datasets = []models.Dataset{
		{Name: "d1", Target: "rail", Op: tableOp("tickets"),
			Columns: []models.ColumnBinding{{Field: "title"}}},
		{Name: "d2", Target: "plain", Op: tableOp("tickets"),
			Columns: []models.ColumnBinding{{Field: "title"}}},
	}
	got := validDatasets(doc, catalog.New())
	if len(got) != 1 || got[0].Name != "d1" {
		t.Fatalf("validDatasets = %+v, want only d1", got)
	}
}

// TestValidDatasets_UMLTargetsDiagramOnly pins the diagram validity rule: a
// diagram dataset survives only on a Diagram target, so a mis-bound diagram
// can never emit typed adds its widget cannot take.
func TestValidDatasets_UMLTargetsDiagramOnly(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Diagram", ID: "diagram"})
	doc.AddChild("root", models.NodeJSON{Type: "Graph", ID: "flow"})
	doc.Datasets = []models.Dataset{
		{Name: "d1", Target: "diagram", Op: tableOp("classes"),
			UML: &models.UMLSpec{ClassField: "name"}},
		{Name: "d2", Target: "flow", Op: tableOp("classes"),
			UML: &models.UMLSpec{ClassField: "name"}},
	}
	got := validDatasets(doc, catalog.New())
	if len(got) != 1 || got[0].Name != "d1" {
		t.Fatalf("validDatasets = %+v, want only d1", got)
	}
}

// TestValidDatasets_BoardTargetsKanbanOnly pins the board validity rule: a
// board dataset survives only on a Kanban target, so a mis-bound board can
// never emit a SetSource its widget cannot take.
func TestValidDatasets_BoardTargetsKanbanOnly(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Kanban", ID: "board"})
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	doc.Datasets = []models.Dataset{
		{Name: "b1", Target: "board", Board: &models.BoardSpec{TitleField: "title", ColumnField: "state"}},
		{Name: "b2", Target: "grid", Board: &models.BoardSpec{TitleField: "title", ColumnField: "state"}},
	}
	got := validDatasets(doc, catalog.New())
	if len(got) != 1 || got[0].Name != "b1" {
		t.Fatalf("validDatasets = %+v, want only b1", got)
	}
}

// TestValidDatasets_GraphNeedsTemplateAndEdge pins the graph validity rule:
// a graph dataset survives only on a Graph target carrying an edge source
// and an authored template child to stamp. A Graph target without an edge
// source would fall into the rows flow and emit a SetSource the graph
// cannot take, so it is dropped rather than misrouted.
func TestValidDatasets_GraphNeedsTemplateAndEdge(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Graph", ID: "flow", Children: []models.NodeJSON{
		{Type: "Label", ID: "flow-card"},
	}})
	doc.AddChild("root", models.NodeJSON{Type: "Graph", ID: "bare"})
	doc.AddChild("root", models.NodeJSON{Type: "Graph", ID: "unbound"})
	doc.Datasets = []models.Dataset{
		{Name: "g1", Target: "flow",
			Op:           tableOp("states"),
			ItemBindings: []models.RecordFieldBinding{{Target: "flow-card", Column: "title"}},
			Edge:         &models.EdgeSource{Table: "transitions", FromField: "from", ToField: "to"}},
		{Name: "g2", Target: "bare",
			Op:           tableOp("states"),
			ItemBindings: []models.RecordFieldBinding{{Target: "x", Column: "title"}},
			Edge:         &models.EdgeSource{}},
		{Name: "g3", Target: "unbound", Op: tableOp("states")},
	}
	got := validDatasets(doc, catalog.New())
	if len(got) != 1 || got[0].Name != "g1" {
		t.Fatalf("validDatasets = %+v, want only g1", got)
	}
}

// TestValidDatasets_GraphFuncNodesSurviveFuncBranch pins the ordering rule:
// a function-backed graph is a graph dataset first — the function-source
// branch (container-or-table only) must not eat it.
func TestValidDatasets_GraphFuncNodesSurviveFuncBranch(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Graph", ID: "flow", Children: []models.NodeJSON{
		{Type: "Label", ID: "flow-card"},
	}})
	doc.Datasets = []models.Dataset{{
		Name:       "flow",
		Target:     "flow",
		SourceFunc: &models.FuncSource{Name: "FlowRows"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "flow-card", Column: "title"},
		},
		Edge: &models.EdgeSource{FromField: "parent", ToField: "id"},
	}}
	got := validDatasets(doc, catalog.New())
	if len(got) != 1 || got[0].Name != "flow" {
		t.Fatalf("validDatasets = %+v, want only flow", got)
	}
}
