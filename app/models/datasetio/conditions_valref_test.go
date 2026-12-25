package datasetio

import (
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/predicate"
)

// TestConditionRefsIncludeRightSide pins that conditionRefs collects a
// field-to-field comparison's ValRef alongside its Ref.
func TestConditionRefsIncludeRightSide(t *testing.T) {
	when := predicate.Node{Op: predicate.OpEq, Ref: "a", ValRef: "b"}.Canonical()
	got := conditionRefs([]glimcat.Conditional{{When: when}})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("conditionRefs = %v, want [a b]", got)
	}
}
