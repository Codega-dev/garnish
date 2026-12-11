package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// The canvas installs a funnel value-picker preview on data-bound tables: an
// enum column serves its schema values synchronously (no server), so the
// designer is WYSIWYG. A plain column (which needs a server fetch) degrades to
// nil — free text — when no server is configured, rather than crashing.
func TestColumnFilterPreview_EnumOptionsAndGracefulPlain(t *testing.T) {
	doc := models.New()
	c := NewCanvas(catalog.New(), doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Table"}) {
		t.Fatal("OnDrop should accept the Table payload")
	}
	node := &doc.Root.Children[0]
	doc.Datasets = []models.Dataset{{
		Name: "t", Target: node.ID, Op: ops.TableQuery{Field: "users"},
		Columns: []models.ColumnBinding{
			{Field: "kind", FilterSource: &models.ColumnFilterSource{Kind: "enum", EnumValues: []string{"human", "plugin"}}},
			{Field: "name"}, // plain → distinct (needs a server)
		},
	}}

	tree := underlyingTree(c.FindCanvasNode(node.ID).Widget)
	if tree.Designer.ColumnFilterOptionsFor == nil {
		t.Fatal("canvas Tree should install ColumnFilterOptionsFor for the funnel preview")
	}
	if got := tree.Designer.ColumnFilterOptionsFor(0); len(got) != 2 || got[0].Value != "human" || got[1].Value != "plugin" {
		t.Errorf("enum funnel preview = %+v, want options human, plugin", got)
	}
	if got := tree.Designer.ColumnFilterOptionsFor(1); len(got) != 0 {
		t.Errorf("plain column without a server should preview as free text (nil), got %+v", got)
	}
}
