package models

import (
	"testing"
)

// TestVarNamer_DistinctIDsGetDistinctLocals pins the moved namer's contract
// (see gowrite/varname_collision_test.go, whose cases these mirror): every
// rune that can't appear in an identifier folds to '_', so ids the designer
// accepts as distinct can normalise to one name. The first claimant in
// document order keeps the bare name; a later collision takes a numeric
// suffix. Without the suffix the emitted Build() would declare one local
// twice — a file that parses and does not compile.
func TestVarNamer_DistinctIDsGetDistinctLocals(t *testing.T) {
	for _, tc := range []struct{ name, a, b string }{
		{"hyphen vs underscore", "my-btn", "my_btn"},
		{"space vs hyphen", "my btn", "my-btn"},
		{"digit-leading vs underscore-leading", "1a", "_1a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := New()
			doc.AddChild(doc.Root.ID, NodeJSON{Type: "Label", ID: tc.a})
			doc.AddChild(doc.Root.ID, NodeJSON{Type: "Label", ID: tc.b})

			vn := NewVarNamer(doc, "page")
			a, b := vn.Name(tc.a), vn.Name(tc.b)
			if a == b {
				t.Fatalf("ids %q and %q share local %q — the page will not compile", tc.a, tc.b, a)
			}
			if got := vn.Name(tc.a); got != a {
				t.Fatalf("Name(%q) is not stable: %q then %q", tc.a, a, got)
			}
		})
	}
}

// TestVarNamer_CollisionSuffixIsFollowed pins the suffix shape a second
// claimant takes: the bare normalisation, then name_2 — the spelling carried
// text must use to keep naming it.
func TestVarNamer_CollisionSuffixIsFollowed(t *testing.T) {
	doc := New()
	doc.AddChild(doc.Root.ID, NodeJSON{Type: "Label", ID: "my-btn"})
	doc.AddChild(doc.Root.ID, NodeJSON{Type: "Label", ID: "my_btn"})

	vn := NewVarNamer(doc, "page")
	if got := vn.Name("my-btn"); got != "my_btn" {
		t.Errorf("first claimant: Name(my-btn) = %q, want my_btn", got)
	}
	if got := vn.Name("my_btn"); got != "my_btn_2" {
		t.Errorf("second claimant: Name(my_btn) = %q, want my_btn_2", got)
	}
}

// TestVarNamer_RootMapsToReceiver pins that the root carries no construction
// local of its own: its id resolves to the receiver variable.
func TestVarNamer_RootMapsToReceiver(t *testing.T) {
	doc := New()
	vn := NewVarNamer(doc, "page")
	if got := vn.Name(doc.Root.ID); got != "page" {
		t.Errorf("root Name(%q) = %q, want the receiver page", doc.Root.ID, got)
	}
	if !vn.Has(doc.Root.ID) {
		t.Errorf("Has(root id) = false, want true")
	}
}

// TestVarNamer_UnknownIDFallsBackToNormalisation pins the deleted-node case:
// an id the document doesn't carry resolves to the bare normalisation, so a
// wire naming it is emitted as-is and the next round-trip drops it.
func TestVarNamer_UnknownIDFallsBackToNormalisation(t *testing.T) {
	doc := New()
	vn := NewVarNamer(doc, "page")
	if vn.Has("gone") {
		t.Errorf("Has(gone) = true for an id the document doesn't carry")
	}
	if got := vn.Name("gone"); got != "gone" {
		t.Errorf("Name(gone) = %q, want the bare normalisation gone", got)
	}
}

// TestVarNamer_TakenReservesTheReceiver pins that the receiver variable is
// claimed up front, so no construction local shadows it.
func TestVarNamer_TakenReservesTheReceiver(t *testing.T) {
	doc := New()
	vn := NewVarNamer(doc, "page")
	if !vn.Taken("page") {
		t.Errorf("Taken(page) = false, want true: the receiver is reserved")
	}
	if vn.Taken("unclaimed") {
		t.Errorf("Taken(unclaimed) = true, want false")
	}
}
