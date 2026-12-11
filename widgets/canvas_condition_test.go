package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
)

// TestCanvasConditionConfigureFields: right-clicking a Condition offers the
// field-list wizard by its own name (a condition has no rows to "configure
// data" for) and opens it — routed by the widget's DataShapeSchema
// declaration, not a type-name list.
func TestCanvasConditionConfigureFields(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Condition", ID: "cond"})
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	opened := ""
	c.OpenBindingWizard = func(id string) { opened = id }

	c.handleContextMenu("cond", render.Point{X: 10, Y: 10})
	var click func()
	for _, it := range c.contextMenu.Items {
		if it.Label == "Configure fields…" {
			click = it.OnClick
		}
	}
	if click == nil {
		t.Fatal("right-clicking a Condition should offer 'Configure fields…'")
	}
	click()
	if opened != "cond" {
		t.Fatalf("Configure fields… opened %q, want cond", opened)
	}
}

// TestCanvasConditionPreviewTakesTheBoundSchema: a Condition bound to a
// field-list dataset shows that schema on the canvas — the field picker the
// built page will show — rather than its unbound free-text default.
func TestCanvasConditionPreviewTakesTheBoundSchema(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Condition", ID: "cond"})
	doc.Datasets = []models.Dataset{{
		Name: "condFields", Target: "cond",
		Op: ops.TableQuery{Field: "bugs"},
		Schema: &models.SchemaSpec{Fields: []models.SchemaField{
			{Field: "status", Label: "Status", Kind: models.SchemaKindChoice, Options: []string{"open", "closed"}},
			{Field: "points", Label: "Points", Kind: models.SchemaKindNumber},
		}},
	}}
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	cn := c.FindCanvasNode("cond")
	if cn == nil {
		t.Fatal("the condition has no canvas node")
	}
	cond, ok := cn.Widget.(*inputs.Condition)
	if !ok {
		t.Fatalf("canvas widget is %T, want *inputs.Condition", cn.Widget)
	}
	s := cond.Schema()
	if s == nil || len(s.Fields()) != 2 {
		t.Fatalf("canvas condition schema = %v, want the dataset's two fields", s)
	}
	if f, ok := s.Field("points"); !ok || f.Kind != predicate.KindNumber {
		t.Errorf("points field = %+v, want a number", f)
	}
}
