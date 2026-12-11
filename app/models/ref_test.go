package models

import "testing"

// IsZero/Equal replace == on Ref, which does not compile: Derived is a
// slice. Zero means "names no value" — Kind/Op/OnEmpty zero values are
// meaningful defaults, not unset markers.
func TestRefZeroAndEqual(t *testing.T) {
	if !(Ref{}.IsZero()) {
		t.Error("zero Ref should be zero")
	}
	if !(Ref{Kind: RefKindWidget}.IsZero()) {
		t.Error("kind-only Ref should be zero: widget is the default kind, and no source is named")
	}
	if !RefWidget("w", "v").Equal(RefWidget("w", "v")) {
		t.Error("identical refs should compare equal")
	}
	if RefWidget("w", "v").Equal(RefWidget("w", "x")) {
		t.Error("different fields should not compare equal")
	}
	if RefWidget("w", "v").Equal(Ref{}) {
		t.Error("valued ref should not equal zero ref")
	}
	a := Ref{Kind: RefKindWidget, Source: "w", Derived: []StatePredicate{{Gate: "g"}}}
	b := Ref{Kind: RefKindWidget, Source: "w", Derived: []StatePredicate{{Gate: "g"}}}
	if !a.Equal(b) {
		t.Error("refs with equal predicates should compare equal")
	}
	b.Derived[0].Gate = "h"
	if a.Equal(b) {
		t.Error("refs with different predicates should not compare equal")
	}
}
