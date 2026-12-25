package models

import (
	"testing"

	"github.com/ricochet2200/glimmer/predicate"
)

// TestRenameRefsRenamesRightSide pins that renaming a widget rewrites a
// ValRef (the right side of a field-to-field comparison) as well as Ref.
func TestRenameRefsRenamesRightSide(t *testing.T) {
	when := predicate.Node{Op: predicate.OpEq, Ref: "b", ValRef: "a.value"}.Canonical()
	got := renameConditionRefs(when, "a", "x")
	n, err := predicate.Decode(got)
	if err != nil {
		t.Fatalf("decode renamed condition: %v", err)
	}
	if n.ValRef != "x.value" {
		t.Fatalf("ValRef = %q, want x.value", n.ValRef)
	}
	if n.Ref != "b" {
		t.Fatalf("Ref = %q, want b unchanged", n.Ref)
	}
}
