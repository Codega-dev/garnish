package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/ariadne/layered"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/uml"
)

// waypointDoc builds A ← B (B.a_id → A) with the given persisted
// waypoint entries.
func waypointDoc(entries []models.EdgeWaypoints) *models.Document {
	doc := models.New()
	doc.Tables = append(doc.Tables,
		models.Table{NodeID: "A", Name: "A", X: 0, Y: 0},
		models.Table{NodeID: "B", Name: "B", X: 400, Y: 0, Fields: []models.TableField{
			{Name: "a_id", Type: "uuid", Reference: "A"},
		}},
	)
	doc.EdgeWaypoints = entries
	return doc
}

func fkEdge(t *testing.T, d *uml.Diagram, anchor string) string {
	t.Helper()
	for _, e := range d.Graph().Edges() {
		if e.FromAnchor == anchor {
			return e.EdgeID
		}
	}
	t.Fatalf("setup: no seeded edge with anchor %q", anchor)
	return ""
}

// TestBinder_AppliesPersistedWaypoints: entries keyed by (from, to,
// anchor) land on the matching seeded edge at load; stale entries
// (renamed tables) are ignored, never an error.
func TestBinder_AppliesPersistedWaypoints(t *testing.T) {
	doc := waypointDoc([]models.EdgeWaypoints{
		{FromNodeID: "B", ToNodeID: "A", FromAnchor: "a_id",
			Points: []models.NodePosition{{X: 200, Y: 150}}},
		{FromNodeID: "ghost", ToNodeID: "A", Points: []models.NodePosition{{X: 1, Y: 1}}},
	})
	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)

	id := fkEdge(t, d, "a_id")
	e := d.Graph().Edges()
	var pts []render.Point
	for _, c := range e {
		if c.EdgeID == id {
			pts = c.Waypoints
		}
	}
	if len(pts) != 1 || pts[0] != (render.Point{X: 200, Y: 150}) {
		t.Fatalf("seeded edge waypoints = %v, want [(200,150)]", pts)
	}
}

// TestBinder_WaypointEditPersistsAndDrops: a graph waypoint edit
// upserts the semantic-keyed entry (firing mutate), and emptying the
// points drops it again.
func TestBinder_WaypointEditPersistsAndDrops(t *testing.T) {
	doc := waypointDoc(nil)
	d := uml.NewDiagram("d")
	saves := 0
	NewUMLBinder(d, doc, func() { saves++ }, nil)
	g := d.Graph()

	id := fkEdge(t, d, "a_id")
	g.AddEdgeWaypoint(id, render.Point{X: 200, Y: 150})
	if len(doc.EdgeWaypoints) != 1 {
		t.Fatalf("doc.EdgeWaypoints = %+v, want 1 entry", doc.EdgeWaypoints)
	}
	w := doc.EdgeWaypoints[0]
	if w.FromNodeID != "B" || w.ToNodeID != "A" || w.FromAnchor != "a_id" {
		t.Fatalf("entry key = %+v, want B→A/a_id", w)
	}
	if len(w.Points) != 1 || w.Points[0] != (models.NodePosition{X: 200, Y: 150}) {
		t.Fatalf("entry points = %+v, want [(200,150)]", w.Points)
	}
	if saves != 1 {
		t.Fatalf("saves = %d, want 1 mutate for the edit", saves)
	}

	g.RemoveEdgeWaypoint(id, 0)
	if len(doc.EdgeWaypoints) != 0 {
		t.Fatalf("emptying kept %+v, want the entry dropped", doc.EdgeWaypoints)
	}
	if saves != 2 {
		t.Fatalf("saves = %d, want a mutate for the drop", saves)
	}
}

// TestBinder_EdgeRemovalDropsWaypoints: deleting the edge takes its
// persisted entry with it instead of lingering as a stale row.
func TestBinder_EdgeRemovalDropsWaypoints(t *testing.T) {
	doc := waypointDoc([]models.EdgeWaypoints{
		{FromNodeID: "B", ToNodeID: "A", FromAnchor: "a_id",
			Points: []models.NodePosition{{X: 200, Y: 150}}},
	})
	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)
	g := d.Graph()

	id := fkEdge(t, d, "a_id")
	g.RemoveEdge(id)
	if len(doc.EdgeWaypoints) != 0 {
		t.Fatalf("removal kept %+v, want the entry dropped", doc.EdgeWaypoints)
	}
}

// TestBinder_MultiAnchorDisambiguation: two FK columns over the same
// pair seed two edges; a waypoint entry lands only on its anchored one.
func TestBinder_MultiAnchorDisambiguation(t *testing.T) {
	doc := models.New()
	doc.Tables = append(doc.Tables,
		models.Table{NodeID: "A", Name: "A", X: 0, Y: 0},
		models.Table{NodeID: "B", Name: "B", X: 400, Y: 0, Fields: []models.TableField{
			{Name: "owner_user_id", Type: "uuid", Reference: "A"},
			{Name: "assignee_id", Type: "uuid", Reference: "A"},
		}},
	)
	doc.EdgeWaypoints = []models.EdgeWaypoints{
		{FromNodeID: "B", ToNodeID: "A", FromAnchor: "assignee_id",
			Points: []models.NodePosition{{X: 200, Y: 150}}},
	}
	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)

	for _, e := range d.Graph().Edges() {
		switch e.FromAnchor {
		case "assignee_id":
			if len(e.Waypoints) != 1 {
				t.Errorf("assignee edge waypoints = %v, want 1 point", e.Waypoints)
			}
		case "owner_user_id":
			if len(e.Waypoints) != 0 {
				t.Errorf("owner edge waypoints = %v, want none", e.Waypoints)
			}
		default:
			t.Errorf("unexpected edge anchor %q", e.FromAnchor)
		}
	}
}

// TestBinder_AutoArrangeClearsPersistedWaypoints: a full arrange owns
// its routes — the graph drops the points and the persisted entries go
// through the same edit path.
func TestBinder_AutoArrangeClearsPersistedWaypoints(t *testing.T) {
	doc := waypointDoc([]models.EdgeWaypoints{
		{FromNodeID: "B", ToNodeID: "A", FromAnchor: "a_id",
			Points: []models.NodePosition{{X: 200, Y: 150}}},
	})
	d := uml.NewDiagram("d")
	NewUMLBinder(d, doc, nil, nil)
	g := d.Graph()

	id := fkEdge(t, d, "a_id")
	if len(g.Edges()) == 0 {
		t.Fatal("setup: no edges")
	}
	g.AutoArrange(layered.Options{Direction: layered.TopDown, ReverseEdges: true})
	if len(doc.EdgeWaypoints) != 0 {
		t.Fatalf("arrange kept %+v, want entries cleared", doc.EdgeWaypoints)
	}
	for _, e := range g.Edges() {
		if e.EdgeID == id && len(e.Waypoints) != 0 {
			t.Fatalf("arrange kept graph points %v", e.Waypoints)
		}
	}
}

// TestArrangeVisible_KeepsWaypoints: the filter reflow tidies cards but
// must not nuke hand-tuned edges — waypoints stay on the graph and in
// the document.
func TestArrangeVisible_KeepsWaypoints(t *testing.T) {
	doc := models.New()
	u := filterFixture(t, doc)
	g := u.binder.diagram.Graph()
	// Hang an FK edge off the fixture tables: C.b_id → B.
	for i := range doc.Tables {
		if doc.Tables[i].NodeID == "C" {
			doc.Tables[i].Fields = []models.TableField{{Name: "b_id", Type: "uuid", Reference: "B"}}
		}
	}
	u.binder.SetDocument(doc)
	var id string
	for _, e := range g.Edges() {
		if e.FromID == "C" && e.ToID == "B" {
			id = e.EdgeID
		}
	}
	if id == "" {
		t.Fatal("setup: no C→B FK edge after reseed")
	}
	g.AddEdgeWaypoint(id, render.Point{X: 200, Y: 150})
	if len(doc.EdgeWaypoints) != 1 {
		t.Fatalf("setup: doc.EdgeWaypoints = %+v, want the edit persisted", doc.EdgeWaypoints)
	}

	u.arrangeVisible()

	e := g.Edges()
	found := false
	for _, c := range e {
		if c.EdgeID == id && len(c.Waypoints) == 1 {
			found = true
		}
	}
	if !found {
		t.Error("filter reflow dropped the graph waypoint")
	}
	if len(doc.EdgeWaypoints) != 1 {
		t.Errorf("filter reflow dropped the persisted entry: %+v", doc.EdgeWaypoints)
	}
}
