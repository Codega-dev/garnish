package datasetio

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
)

// An edge source must survive the dataset-var round trip: emit the var,
// parse it back, and get the same table, fields, and sample rows. A graph
// that loses its edges on save is the failure this guards.
func TestEmitParse_EdgeSourceRoundTrip(t *testing.T) {
	want := models.Dataset{
		Name:   "flowGraph",
		Target: "graph",
		Edge: &models.EdgeSource{
			Table:      "workflowTransitions",
			FromField:  "fromStateId",
			ToField:    "toStateId",
			LabelField: "name",
			SampleRows: []map[string]any{
				{"id": "e1", "fromStateId": "s1", "toStateId": "s2", "name": "start"},
			},
		},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if !reflect.DeepEqual(got[0].Edge, want.Edge) {
		t.Errorf("Edge = %#v, want %#v", got[0].Edge, want.Edge)
	}
}

// TestEmitParse_EdgeFilterRoundTrip pins constant edge clauses: they survive
// the round trip and reach the synthetic edges dataset in the emit.
func TestEmitParse_EdgeFilterRoundTrip(t *testing.T) {
	want := models.Dataset{
		Name:   "flowGraph",
		Target: "graph",
		Edge: &models.EdgeSource{
			Table: "workflowTransitions", FromField: "fromStateId", ToField: "toStateId",
			Filter: map[string]models.Ref{
				"actor": {Kind: models.RefKindConstant, Source: "human"},
			},
		},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if !reflect.DeepEqual(got[0].Edge.Filter, want.Edge.Filter) {
		t.Errorf("Edge.Filter = %#v, want %#v", got[0].Edge.Filter, want.Edge.Filter)
	}
}

// TestEmitParse_GraphLayoutRoundTrip pins captured positions: the pinned map
// survives the round trip so a hand-arranged graph keeps its layout on save.
func TestEmitParse_GraphLayoutRoundTrip(t *testing.T) {
	want := models.Dataset{
		Name:   "flowGraph",
		Target: "graph",
		Edge:   &models.EdgeSource{},
		GraphLayout: map[string]models.NodePosition{
			"s1": {X: 111, Y: 222},
			"s2": {X: 333, Y: 444},
		},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if !reflect.DeepEqual(got[0].GraphLayout, want.GraphLayout) {
		t.Errorf("GraphLayout = %#v, want %#v", got[0].GraphLayout, want.GraphLayout)
	}
}

// TestEmitParse_GraphPinsRoundTrip pins omni-mapped positions: the pin field
// mapping survives the round trip so a refresh keeps reading rows.
func TestEmitParse_GraphPinsRoundTrip(t *testing.T) {
	want := models.Dataset{
		Name:      "flowGraph",
		Target:    "graph",
		Edge:      &models.EdgeSource{},
		GraphPins: &models.GraphPinFields{XField: "pin_x", YField: "pin_y"},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if !reflect.DeepEqual(got[0].GraphPins, want.GraphPins) {
		t.Errorf("GraphPins = %#v, want %#v", got[0].GraphPins, want.GraphPins)
	}
}

// TestEmitParse_NodesOnlyEdgeRoundTrip pins the empty-but-present edge: a
// nodes-only graph keeps its Edge struct (nil reads as unconfigured and is
// dropped by validity).
func TestEmitParse_NodesOnlyEdgeRoundTrip(t *testing.T) {
	want := models.Dataset{
		Name:   "flowGraph",
		Target: "graph",
		Edge:   &models.EdgeSource{},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if got[0].Edge == nil {
		t.Fatal("Edge came back nil, want a present-but-empty edge source")
	}
	if !reflect.DeepEqual(got[0].Edge, want.Edge) {
		t.Errorf("Edge = %#v, want %#v", got[0].Edge, want.Edge)
	}
}
