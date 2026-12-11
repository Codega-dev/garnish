package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/graphs"
)

// graphStampDoc builds a canvas doc: a Graph with a Label template child and
// a graph dataset with node + edge samples.
func graphStampDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Graph", ID: "flow", Children: []models.NodeJSON{
		{Type: "Label", ID: "flow-card"},
	}})
	doc.Datasets = []models.Dataset{{
		Name:   "flow",
		Target: "flow",
		Op:     ops.TableQuery{Field: "states"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "flow-card", Column: "title"},
		},
		Edge: &models.EdgeSource{
			Table: "transitions", FromField: "from", ToField: "to", LabelField: "verb",
			SampleRows: []map[string]any{
				{"id": "e1", "from": "s1", "to": "s2", "verb": "start"},
				{"id": "e2", "from": "s1", "to": "nope", "verb": "lost"},
			},
		},
		SampleRows: []map[string]any{
			{"id": "s1", "title": "Open"},
			{"id": "s2", "title": "Done"},
		},
	}}
	return doc
}

// TestCanvas_GraphStampsSamplesAndEdges: a bound Graph renders one stamped
// node per sample row and connects the sampled edges — the canvas shows the
// populated state the runtime binding produces.
func TestCanvas_GraphStampsSamplesAndEdges(t *testing.T) {
	c := NewCanvas(catalog.New(), graphStampDoc(), func(string) {}, func() {})
	cn := c.FindCanvasNode("flow")
	if cn == nil {
		t.Fatal("graph node not materialized")
	}
	g, ok := cn.Widget.(*graphs.Graph)
	if !ok {
		t.Fatalf("graph widget is %T, want *graphs.Graph", cn.Widget)
	}
	if len(g.Nodes()) != 2 {
		t.Fatalf("nodes = %d, want 2 stamped from samples", len(g.Nodes()))
	}
	if len(g.Edges()) != 1 {
		t.Fatalf("edges = %d, want 1 (the unknown-endpoint edge drops)", len(g.Edges()))
	}
	e := g.Edges()[0]
	if e.FromID != "s1" || e.ToID != "s2" || e.Label != "start" {
		t.Errorf("edge = %+v, want s1→s2 labeled start", e)
	}
	if len(g.NodePositions()) != 2 {
		t.Error("stamped graph did not arrange")
	}
}

// TestCanvas_GraphTemplateStaysHidden: the template child is a stamping
// prototype, never a canvas node — materializing it would leave a phantom
// selectable node the graph never lays out or draws.
func TestCanvas_GraphTemplateStaysHidden(t *testing.T) {
	c := NewCanvas(catalog.New(), graphStampDoc(), func(string) {}, func() {})
	if cn := c.FindCanvasNode("flow-card"); cn != nil {
		t.Error("template child must not materialize as a canvas node")
	}
}

// TestCanvas_GraphRestoresPinnedLayout: captured positions win over the
// arrangement on the canvas stamp, while unpinned nodes keep layered spots.
func TestCanvas_GraphRestoresPinnedLayout(t *testing.T) {
	doc := graphStampDoc()
	doc.Datasets[0].GraphLayout = map[string]models.NodePosition{
		"s1": {X: 111, Y: 222},
	}
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	g, ok := c.FindCanvasNode("flow").Widget.(*graphs.Graph)
	if !ok {
		t.Fatalf("graph widget is %T, want *graphs.Graph", c.FindCanvasNode("flow").Widget)
	}
	pos := g.NodePositions()
	if pos["s1"].X != 111 || pos["s1"].Y != 222 {
		t.Errorf("pinned s1 = %+v, want {111 222}", pos["s1"])
	}
	if _, ok := pos["s2"]; !ok {
		t.Error("unpinned s2 lost its arranged position")
	}
}

// TestCanvas_UnboundGraphStaysEmpty: a Graph with no graph dataset keeps its
// authored state — the stamp only runs on what a dataset describes.
func TestCanvas_UnboundGraphStaysEmpty(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Graph", ID: "flow", Children: []models.NodeJSON{
		{Type: "Label", ID: "flow-card"},
	}})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	g, ok := c.FindCanvasNode("flow").Widget.(*graphs.Graph)
	if !ok {
		t.Fatalf("graph widget is %T, want *graphs.Graph", c.FindCanvasNode("flow").Widget)
	}
	if len(g.Nodes()) != 0 {
		t.Errorf("unbound graph should stay empty, got %d nodes", len(g.Nodes()))
	}
}
