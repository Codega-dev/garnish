package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/uml"
)

// umlStampDoc builds a canvas doc: a Diagram plus a diagram dataset with
// class and association samples.
func umlStampDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Diagram", ID: "diagram"})
	doc.Datasets = []models.Dataset{{
		Name:   "diagram",
		Target: "diagram",
		Op:     ops.TableQuery{Field: "classes"},
		UML:    &models.UMLSpec{ClassField: "name", AttrsField: "attrs"},
		UMLEdges: &models.UMLEdge{
			Table: "associations", FromField: "from", ToField: "to",
			KindField: "kind", LabelField: "verb",
			SampleRows: []map[string]any{
				{"id": "e1", "from": "a", "to": "b", "kind": "association", "verb": "owns"},
				{"id": "e2", "from": "a", "to": "nope", "kind": "dependency"},
			},
		},
		SampleRows: []map[string]any{
			{"id": "a", "name": "Order", "attrs": []any{"id", "total"}},
			{"id": "b", "name": "Customer"},
		},
	}}
	return doc
}

// TestCanvas_DiagramStampsSamplesAndEdges: a bound Diagram renders one class
// per sample row and connects the sampled associations — the canvas shows
// the populated state the runtime binding produces.
func TestCanvas_DiagramStampsSamplesAndEdges(t *testing.T) {
	c := NewCanvas(catalog.New(), umlStampDoc(), func(string) {}, func() {})
	cn := c.FindCanvasNode("diagram")
	if cn == nil {
		t.Fatal("diagram node not materialized")
	}
	d, ok := cn.Widget.(*uml.Diagram)
	if !ok {
		t.Fatalf("diagram widget is %T, want *uml.Diagram", cn.Widget)
	}
	if d.Class("a") == nil || d.Class("b") == nil {
		t.Fatal("classes a/b should be stamped from samples")
	}
	if len(d.Class("a").Fields) != 2 {
		t.Errorf("class a fields = %+v, want [id total]", d.Class("a").Fields)
	}
	if len(d.Graph().Edges()) != 1 {
		t.Fatalf("edges = %d, want 1 (the unknown-endpoint edge drops)", len(d.Graph().Edges()))
	}
	if len(d.Graph().NodePositions()) != 2 {
		t.Error("stamped diagram did not arrange")
	}
}

// TestCanvas_UnboundDiagramStaysEmpty: a Diagram with no diagram dataset
// keeps its authored state — the stamp only runs on what a dataset
// describes.
func TestCanvas_UnboundDiagramStaysEmpty(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Diagram", ID: "diagram"})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	d, ok := c.FindCanvasNode("diagram").Widget.(*uml.Diagram)
	if !ok {
		t.Fatalf("diagram widget is %T, want *uml.Diagram", c.FindCanvasNode("diagram").Widget)
	}
	if d.Class("a") != nil {
		t.Error("unbound diagram should stay empty")
	}
}
