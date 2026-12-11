package gqlsource

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// fakeRows is a synchronous in-memory PagedSource[data.Row] for refresh
// tests: no server, no pump, Page invokes done before returning.
type fakeRows struct {
	rows    []data.Row
	changes core.Publisher[data.Change[data.Row]]
}

func (f *fakeRows) Changes() *core.Publisher[data.Change[data.Row]] { return &f.changes }

func (f *fakeRows) Page(_ data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	if offset > len(f.rows) {
		offset = len(f.rows)
	}
	end := len(f.rows)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	done(data.Page[data.Row]{Items: append([]data.Row(nil), f.rows[offset:end]...), Total: len(f.rows)}, nil)
}

func rowOf(key, label string, record map[string]any) data.Row {
	return data.Row{Key: data.Key(key), Label: label, Record: record}
}

func cardNode(r data.Row) *graphs.GraphNode {
	return &graphs.GraphNode{Widget: inputs.NewLabel("n-"+string(r.Key), r.Label)}
}

// TestRefreshGraphStampsNodesAndEdges pins the snapshot contract: every
// keyed node row becomes a node, every edge row naming stamped endpoints
// becomes a labeled edge, and the graph arranges.
func TestRefreshGraphStampsNodesAndEdges(t *testing.T) {
	nodes := &fakeRows{rows: []data.Row{
		rowOf("s1", "Open", map[string]any{"title": "Open"}),
		rowOf("s2", "Done", map[string]any{"title": "Done"}),
	}}
	edges := &fakeRows{rows: []data.Row{
		rowOf("e1", "", map[string]any{"from": "s1", "to": "s2", "verb": "finish"}),
	}}
	g := graphs.NewGraph("g")
	RefreshGraph(g, nodes, edges, cardNode, GraphEdgeFields{FromField: "from", ToField: "to", LabelField: "verb"}, nil, "", "")

	if len(g.Nodes()) != 2 {
		t.Fatalf("nodes = %d, want 2", len(g.Nodes()))
	}
	if len(g.Edges()) != 1 {
		t.Fatalf("edges = %d, want 1", len(g.Edges()))
	}
	e := g.Edges()[0]
	if e.FromID != "s1" || e.ToID != "s2" || e.Label != "finish" {
		t.Errorf("edge = %+v, want s1→s2 labeled finish", e)
	}
	if len(g.NodePositions()) != 2 {
		t.Error("graph did not arrange after refresh")
	}
}

// TestLiveGraphRefreshesOnChange pins the live wiring: a broadcast change on
// either source re-runs the refresh, so table events re-stamp the graph.
func TestLiveGraphRefreshesOnChange(t *testing.T) {
	nodes := &fakeRows{rows: []data.Row{
		rowOf("s1", "Open", map[string]any{"title": "Open"}),
	}}
	edges := &fakeRows{}
	g := graphs.NewGraph("g")
	LiveGraph(g, nodes, edges, cardNode, GraphEdgeFields{}, nil, "", "")
	if len(g.Nodes()) != 1 {
		t.Fatalf("nodes = %d, want 1 after initial refresh", len(g.Nodes()))
	}
	nodes.rows = append(nodes.rows, rowOf("s2", "Done", map[string]any{"title": "Done"}))
	nodes.changes.Publish(data.Change[data.Row]{Kind: data.ChangeReload})
	if len(g.Nodes()) != 2 {
		t.Fatalf("nodes = %d, want 2 after broadcast refresh", len(g.Nodes()))
	}
}

// TestPollGraphSkipsNonPollers pins the pump guard: sources without a Poller
// are skipped rather than panicking the frame update.
func TestPollGraphSkipsNonPollers(t *testing.T) {
	PollGraph(&fakeRows{}, nil)
}

// TestRefreshGraphRestoresPinned pins the layout override: pinned nodes land
// on their captured coordinates after arranging, while unpinned nodes keep
// layered spots.
func TestRefreshGraphRestoresPinned(t *testing.T) {
	nodes := &fakeRows{rows: []data.Row{
		rowOf("s1", "Open", map[string]any{"title": "Open"}),
		rowOf("s2", "Done", map[string]any{"title": "Done"}),
	}}
	g := graphs.NewGraph("g")
	RefreshGraph(g, nodes, nil, cardNode, GraphEdgeFields{},
		map[string]PinnedPoint{"s1": {X: 111, Y: 222}}, "", "")
	pos := g.NodePositions()
	if pos["s1"] != (render.Point{X: 111, Y: 222}) {
		t.Errorf("pinned s1 = %+v, want {111 222}", pos["s1"])
	}
	if _, ok := pos["s2"]; !ok {
		t.Error("unpinned s2 lost its arranged position")
	}
}

// TestRefreshGraphRestoresRowPins pins the omni read path: rows carrying
// numeric pin fields pin themselves, winning over the static map per node,
// while rows without both values fall back to it.
func TestRefreshGraphRestoresRowPins(t *testing.T) {
	nodes := &fakeRows{rows: []data.Row{
		rowOf("s1", "Open", map[string]any{"title": "Open", "pin_x": 10, "pin_y": 20}),
		rowOf("s2", "Done", map[string]any{"title": "Done"}),
	}}
	g := graphs.NewGraph("g")
	RefreshGraph(g, nodes, nil, cardNode, GraphEdgeFields{},
		map[string]PinnedPoint{"s1": {X: 1, Y: 2}, "s2": {X: 3, Y: 4}}, "pin_x", "pin_y")
	pos := g.NodePositions()
	if pos["s1"] != (render.Point{X: 10, Y: 20}) {
		t.Errorf("row-pinned s1 = %+v, want {10 20}", pos["s1"])
	}
	if pos["s2"] != (render.Point{X: 3, Y: 4}) {
		t.Errorf("unpinned s2 = %+v, want the static {3 4}", pos["s2"])
	}
}

// TestPinnedFromRows pins the projection: keyed rows with both numeric
// fields pin; anything less pins nothing.
func TestPinnedFromRows(t *testing.T) {
	rows := []data.Row{
		{Key: "a", Record: map[string]any{"x": 1, "y": 2.5}},
		{Key: "b", Record: map[string]any{"x": 1}},
		{Key: "", Record: map[string]any{"x": 1, "y": 2}},
		{Key: "c", Record: map[string]any{"x": "wide", "y": 2}},
	}
	got := PinnedFromRows(rows, "x", "y")
	if len(got) != 1 || got["a"] != (PinnedPoint{X: 1, Y: 2}) {
		t.Fatalf("pins = %+v, want only a at {1 2}", got)
	}
	if PinnedFromRows(rows, "", "y") != nil || PinnedFromRows(rows, "x", "") != nil {
		t.Fatal("half-mapped pin fields must pin nothing")
	}
}

// TestRefreshGraphSkipsUnroutable pins the drop rules: empty keys never
// become nodes, duplicate keys keep the first row, and edges naming unknown
// endpoints never connect.
func TestRefreshGraphSkipsUnroutable(t *testing.T) {
	nodes := &fakeRows{rows: []data.Row{
		rowOf("", "Ghost", map[string]any{"title": "Ghost"}),
		rowOf("s1", "Open", map[string]any{"title": "Open"}),
		rowOf("s1", "Open dup", map[string]any{"title": "Open dup"}),
	}}
	edges := &fakeRows{rows: []data.Row{
		rowOf("e1", "", map[string]any{"from": "s1", "to": "nope"}),
		rowOf("e2", "", map[string]any{"from": "", "to": "s1"}),
	}}
	g := graphs.NewGraph("g")
	RefreshGraph(g, nodes, edges, cardNode, GraphEdgeFields{FromField: "from", ToField: "to"}, nil, "", "")

	if len(g.Nodes()) != 1 {
		t.Fatalf("nodes = %d, want 1 (empty key dropped, dup kept first)", len(g.Nodes()))
	}
	if len(g.Edges()) != 0 {
		t.Fatalf("edges = %d, want 0 (unknown/empty endpoints)", len(g.Edges()))
	}
}

// TestRefreshGraphSelfEdges pins the nil-edges path: edge fields read off
// the node rows themselves (an org chart's parent id).
func TestRefreshGraphSelfEdges(t *testing.T) {
	nodes := &fakeRows{rows: []data.Row{
		rowOf("ceo", "CEO", map[string]any{"title": "CEO"}),
		rowOf("cto", "CTO", map[string]any{"title": "CTO", "parent": "ceo"}),
	}}
	g := graphs.NewGraph("g")
	RefreshGraph(g, nodes, nil, cardNode, GraphEdgeFields{FromField: "parent", ToField: "id"}, nil, "", "")
	_ = g
	// "id" is not a record field here, so no edge resolves — the shape under
	// test is that a nil edge source reads node rows without fetching.
	if len(g.Nodes()) != 2 {
		t.Fatalf("nodes = %d, want 2", len(g.Nodes()))
	}
	if len(g.Edges()) != 0 {
		t.Fatalf("edges = %d, want 0 (no row carries id=ceo... yet)", len(g.Edges()))
	}

	withIDs := &fakeRows{rows: []data.Row{
		rowOf("ceo", "CEO", map[string]any{"id": "ceo", "title": "CEO"}),
		rowOf("cto", "CTO", map[string]any{"id": "cto", "title": "CTO", "parent": "ceo"}),
	}}
	g2 := graphs.NewGraph("g2")
	RefreshGraph(g2, withIDs, nil, cardNode, GraphEdgeFields{FromField: "parent", ToField: "id"}, nil, "", "")
	if len(g2.Edges()) != 1 {
		t.Fatalf("edges = %d, want 1 self-edge", len(g2.Edges()))
	}
	if e := g2.Edges()[0]; e.FromID != "ceo" || e.ToID != "cto" {
		t.Errorf("edge = %+v, want ceo→cto", e)
	}
}
