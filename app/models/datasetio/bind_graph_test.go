package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// graphDataset is the fixture the emitter tests share: states stamp labeled
// cards through the template, transitions connect them.
func graphDataset() models.Dataset {
	return models.Dataset{
		Name:   "flow",
		Target: "flow",
		Op:     ops.TableQuery{Field: "workflowStates"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "flow-card", Column: "title", Field: "Text"},
		},
		Edge: &models.EdgeSource{
			Table:      "workflowTransitions",
			FromField:  "fromStateId",
			ToField:    "toStateId",
			LabelField: "name",
		},
	}
}

func graphContext() BindContext {
	bc := bindContext(map[string]string{"flow": "Graph", "flow-card": "Label"})
	bc.EmitItemTemplate = func(ds models.Dataset) (string, string, error) {
		return "\tcard := flow_card\n", "card", nil
	}
	return bc
}

// TestEmitGraphBinding asserts the graph wiring: a nodes source projecting
// the item fields, an edges source over the transitions table, the template
// closure stamping nodes, and the live refresh with arrangement.
func TestEmitGraphBinding(t *testing.T) {
	out, err := EmitBindData([]models.Dataset{graphDataset()}, graphContext())
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, out)
	for _, want := range []string{
		`gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), FlowDataset, gqlsource.FieldsFromNames(FlowDataset.ItemFields()))`,
		`models.Dataset{Op: ops.TableQuery{Field: "workflowTransitions"}}`,
		`buildGraphNode := func(r data.Row) *graphs.GraphNode {`,
		`return &graphs.GraphNode{NodeID: string(r.Key), Widget: card}`,
		`gqlsource.GraphEdgeFields{FromField: "fromStateId", ToField: "toStateId", LabelField: "name"}`,
		`gqlsource.LiveGraph(flow, flowSrc, flowEdges, buildGraphNode, edgeFields, nil, "", "")`,
		`flow.OnUpdate = func() { gqlsource.PollGraph(flowSrc, flowEdges) }`,
		`go flowSrc.Watch(ctx)`,
		`go flowEdges.Watch(ctx)`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted binding is missing %q\n--- got ---\n%s", want, out)
		}
	}
}

// TestEmitGraphBindingPinnedLayout asserts captured positions reach the live
// refresh as a pinned map over the arrangement.
func TestEmitGraphBindingPinnedLayout(t *testing.T) {
	ds := graphDataset()
	ds.Edge = &models.EdgeSource{FromField: "parent", ToField: "id"}
	ds.GraphLayout = map[string]models.NodePosition{"s1": {X: 10, Y: 20}}
	out, err := EmitBindData([]models.Dataset{ds}, graphContext())
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, out)
	if !strings.Contains(out, `"s1": {X: 10, Y: 20}`) {
		t.Errorf("pinned layout missing from emit\n--- got ---\n%s", out)
	}
	if !strings.Contains(out, "edgeFields, map[string]gqlsource.PinnedPoint{") {
		t.Errorf("pinned map missing from LiveGraph call\n--- got ---\n%s", out)
	}
}

// TestEmitGraphBindingPinFields asserts omni-mapped pins reach the live
// refresh as pin field names alongside the static map.
func TestEmitGraphBindingPinFields(t *testing.T) {
	ds := graphDataset()
	ds.Edge = &models.EdgeSource{FromField: "parent", ToField: "id"}
	ds.GraphPins = &models.GraphPinFields{XField: "pin_x", YField: "pin_y"}
	out, err := EmitBindData([]models.Dataset{ds}, graphContext())
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, out)
	if !strings.Contains(out, `edgeFields, nil, "pin_x", "pin_y"`) {
		t.Errorf("pin fields missing from LiveGraph call\n--- got ---\n%s", out)
	}
}

// TestEmitGraphBindingSelfEdges asserts an edges step left on the nodes table
// resolves edges off the node rows: no second source, no second watch.
func TestEmitGraphBindingSelfEdges(t *testing.T) {
	ds := graphDataset()
	ds.Edge = &models.EdgeSource{FromField: "parentId", ToField: "id"}
	out, err := EmitBindData([]models.Dataset{ds}, graphContext())
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, out)
	if strings.Contains(out, "flowEdges") {
		t.Errorf("self-edges must not declare an edges source\n--- got ---\n%s", out)
	}
	for _, want := range []string{
		`gqlsource.LiveGraph(flow, flowSrc, nil, buildGraphNode, edgeFields, nil, "", "")`,
		`gqlsource.GraphEdgeFields{FromField: "parentId", ToField: "id", LabelField: ""}`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted binding is missing %q\n--- got ---\n%s", want, out)
		}
	}
}

// TestEmitGraphBindingRejectsIncompleteDatasets asserts the emitter refuses a
// graph it cannot connect or stamp rather than emitting a diagram that renders
// nothing: edges without endpoints, dynamic filter operands no snapshot can
// honor, and a missing template emitter.
func TestEmitGraphBindingRejectsIncompleteDatasets(t *testing.T) {
	ds := graphDataset()
	ds.Edge.FromField = ""
	if _, err := EmitBindData([]models.Dataset{ds}, graphContext()); err == nil {
		t.Error("edges without FromField must be refused")
	}

	ds = graphDataset()
	ds.Filter = map[string]models.Ref{"kind": {Kind: models.RefKindWidget, Source: "kind-box", Field: "value"}}
	if _, err := EmitBindData([]models.Dataset{ds}, graphContext()); err == nil {
		t.Error("dynamic filter operands must be refused")
	}

	if _, err := EmitBindData([]models.Dataset{graphDataset()}, bindContext(
		map[string]string{"flow": "Graph", "flow-card": "Label"})); err == nil {
		t.Error("a missing template emitter must be refused")
	}
}

// TestEmitGraphBindingEdgeFilter asserts constant edge clauses reach the
// synthetic edges dataset, and a dynamic edge clause is refused rather than
// emitted dead.
func TestEmitGraphBindingEdgeFilter(t *testing.T) {
	ds := graphDataset()
	ds.Edge.Filter = map[string]models.Ref{
		"actor": {Kind: models.RefKindConstant, Source: "human"},
	}
	out, err := EmitBindData([]models.Dataset{ds}, graphContext())
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, out)
	if !strings.Contains(out, `Filter: map[string]models.Ref{"actor": models.RefConstant("human")}`) {
		t.Errorf("edge filter missing from synthetic dataset\n--- got ---\n%s", out)
	}

	ds.Edge.Filter = map[string]models.Ref{
		"actor": {Kind: models.RefKindWidget, Source: "actor-box", Field: "value"},
	}
	if _, err := EmitBindData([]models.Dataset{ds}, graphContext()); err == nil {
		t.Error("dynamic edge filters must be refused")
	}
}

// TestIsGraphTarget pins the target rule: an edge source on a Graph is a
// graph binding; the same source on a Tree, or a Graph without one, is not.
func TestIsGraphTarget(t *testing.T) {
	bc := graphContext()
	nt := bc.NodeType
	if !IsGraphTarget(graphDataset(), bc.Reg, nt) {
		t.Error("edge source on a Graph must read as a graph target")
	}
	noEdge := graphDataset()
	noEdge.Edge = nil
	if IsGraphTarget(noEdge, bc.Reg, nt) {
		t.Error("a Graph without an edge source must not read as a graph target")
	}
	treeBound := graphDataset()
	treeBound.Target = "flow-card"
	if IsGraphTarget(treeBound, bc.Reg, func(string) string { return "Label" }) {
		t.Error("an edge source on a Label must not read as a graph target")
	}
}
