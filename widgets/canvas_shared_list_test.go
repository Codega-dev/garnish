package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// Two RadioButtons that are Targets of one static list dataset both render its
// StaticItems live on the canvas — the shared source drives them, neither owns
// the labels.
func TestCanvas_SharedStaticListDrivesBothRadios(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "RadioButton", ID: "r1"})
	doc.AddChild("root", models.NodeJSON{Type: "RadioButton", ID: "r2"})
	doc.Datasets = []models.Dataset{{
		Name:        "kinds",
		StaticItems: []string{"Bugs", "Features", "Chores"},
		Targets:     []string{"r1", "r2"},
	}}

	c := NewCanvas(catalog.New(), doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	for _, id := range []string{"r1", "r2"} {
		cn := c.FindCanvasNode(id)
		if cn == nil {
			t.Fatalf("%s not materialized", id)
		}
		rb, ok := cn.Widget.(*inputs.RadioButton)
		if !ok {
			t.Fatalf("%s live widget is %T, want *inputs.RadioButton", id, cn.Widget)
		}
		if got := rb.Options; len(got) != 3 || got[0] != "Bugs" || got[2] != "Chores" {
			t.Errorf("%s options = %v, want the shared list [Bugs Features Chores]", id, got)
		}
	}
}

// After the dataset's StaticItems change, refreshing the target rebuilds it from
// the updated shared list (the designer's rebuild-on-commit reactivity).
func TestCanvas_SharedListRefreshPicksUpEdit(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "RadioButton", ID: "r1"})
	doc.Datasets = []models.Dataset{{
		Name:        "kinds",
		StaticItems: []string{"A", "B"},
		Targets:     []string{"r1"},
	}}
	c := NewCanvas(catalog.New(), doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})

	doc.Datasets[0].StaticItems = []string{"A", "B", "C"}
	c.refreshNodeWidget("r1")

	rb := c.FindCanvasNode("r1").Widget.(*inputs.RadioButton)
	if len(rb.Options) != 3 || rb.Options[2] != "C" {
		t.Errorf("after edit + refresh, options = %v, want [A B C]", rb.Options)
	}
}
