package models

import (
	"reflect"
	"testing"
)

// TestEdgeSourceEdgeFields pins the edges projection: from/to/label deduped,
// empties dropped.
func TestEdgeSourceEdgeFields(t *testing.T) {
	s := EdgeSource{FromField: "from", ToField: "to", LabelField: "from"}
	if got := s.EdgeFields(); !reflect.DeepEqual(got, []string{"from", "to"}) {
		t.Errorf("EdgeFields = %v, want [from to]", got)
	}
	if got := (EdgeSource{}).EdgeFields(); len(got) != 0 {
		t.Errorf("empty EdgeFields = %v, want none", got)
	}
}

// TestDatasetIsGraph pins the wizard-authors invariant: presence (even
// empty, for nodes-only) reads as a graph dataset; absence reads as
// unconfigured.
func TestDatasetIsGraph(t *testing.T) {
	if (Dataset{}).IsGraph() {
		t.Error("zero Dataset must not read as a graph")
	}
	if !(Dataset{Edge: &EdgeSource{}}).IsGraph() {
		t.Error("present-but-empty Edge must read as a (nodes-only) graph")
	}
}

// TestEdgeSourceEffectiveFilter pins the blank-placeholder rule: a clause
// with no field or no value constrains nothing and never reaches the query.
func TestEdgeSourceEffectiveFilter(t *testing.T) {
	s := EdgeSource{Filter: map[string]Ref{
		"actor": {Kind: RefKindConstant, Source: "human"},
		"blank": {Kind: RefKindConstant},
		"":      {Kind: RefKindConstant, Source: "x"},
	}}
	got := s.EffectiveFilter()
	if len(got) != 1 || got["actor"].Source != "human" {
		t.Errorf("EffectiveFilter = %+v, want only actor=human", got)
	}
	if (EdgeSource{}).EffectiveFilter() != nil {
		t.Error("empty filter should stay nil")
	}
}
