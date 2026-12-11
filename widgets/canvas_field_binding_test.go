package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestCanvasColumnFieldBinding covers the data-bound table's column kebab:
// the field picker is offered for a bound table, binding a column stores the
// field in the dataset's Display (index-aligned), the cell-type picker is
// filtered to widgets that render the field's type, and binding a field whose
// type the current cell type can't render auto-unsets that cell type.
func TestCanvasColumnFieldBinding(t *testing.T) {
	doc := models.New()
	reg := catalog.New()
	c := NewCanvas(reg, doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Table"}) {
		t.Fatal("OnDrop should accept the Table payload")
	}
	node := &doc.Root.Children[0]
	// Bind the table to a query and give it two authored columns.
	doc.Datasets = []models.Dataset{{Name: "t", Target: node.ID}}
	tree := underlyingTree(c.FindCanvasNode(node.ID).Widget)
	tree.SetColumns([]inputs.TreeColumn{{Title: "C0"}, {Title: "C1"}})
	c.CellFieldOptions = func(string) []CellFieldOption {
		return []CellFieldOption{{Name: "name", GoType: "string"}, {Name: "active", GoType: "bool"}}
	}

	// The kebab offers a field choice per object field.
	if items := c.columnFieldMenuItems(node.ID, 0); len(items) != 2 {
		t.Fatalf("field menu items = %d, want 2", len(items))
	}
	// Binding stores the field in Columns at the column's index.
	c.setColumnField(node.ID, 0, "name")
	if got := c.boundField(node.ID, 0); got != "name" {
		t.Errorf("col 0 bound to %q, want name", got)
	}
	if ds := c.datasetForNode(node.ID); len(ds.Columns) < 1 || ds.Columns[0].Field != "name" {
		t.Errorf("Columns = %v, want [{name} ...]", c.datasetForNode(node.ID).Columns)
	}

	// The cell-type picker for a bool column offers Checkbox (bool-capable) but
	// not a string-only widget.
	if opts := c.compatibleCellTypes("bool"); !containsStr(opts, "Checkbox") {
		t.Errorf("compatibleCellTypes(bool) = %v, want it to include Checkbox", opts)
	}
	if containsStr(c.compatibleCellTypes("string"), "Checkbox") {
		t.Error("Checkbox renders bool, not string — should not be offered for a string column")
	}

	// Auto-unset: column 1 has a bool-only cell type; rebinding it to a string
	// field clears the now-incompatible cell type.
	cols := tree.Columns()
	cols[1].CellType = "Checkbox"
	tree.SetColumns(cols)
	c.setColumnField(node.ID, 1, "name") // name is string; Checkbox can't render it
	if got := tree.Columns()[1].CellType; got != "" {
		t.Errorf("incompatible CellType should auto-unset, got %q", got)
	}
}

// Binding a column to a field with a FilterSource copies it onto the
// ColumnBinding (the funnel becomes a value-picker); rebinding to a plain field
// clears it.
func TestSetColumnField_CopiesFilterSource(t *testing.T) {
	doc := models.New()
	c := NewCanvas(catalog.New(), doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Table"}) {
		t.Fatal("OnDrop should accept the Table payload")
	}
	node := &doc.Root.Children[0]
	doc.Datasets = []models.Dataset{{Name: "t", Target: node.ID}}
	c.CellFieldOptions = func(string) []CellFieldOption {
		return []CellFieldOption{
			{Name: "name", GoType: "string"},
			{Name: "kind", GoType: "string", FilterSource: &models.ColumnFilterSource{Kind: "enum", EnumValues: []string{"human", "plugin"}}},
		}
	}

	c.setColumnField(node.ID, 0, "kind")
	if fs := c.datasetForNode(node.ID).Columns[0].FilterSource; fs == nil || fs.Kind != "enum" || len(fs.EnumValues) != 2 {
		t.Fatalf("binding enum field: FilterSource = %+v, want enum [human plugin]", c.datasetForNode(node.ID).Columns[0].FilterSource)
	}
	c.setColumnField(node.ID, 0, "name")
	if fs := c.datasetForNode(node.ID).Columns[0].FilterSource; fs != nil {
		t.Errorf("rebinding to a plain field should clear FilterSource, got %+v", fs)
	}
}

func containsStr(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}
