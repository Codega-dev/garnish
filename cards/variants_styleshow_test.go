package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
)

// toggleVariantStyleShow is a pure opt-in list edit: adding a style field lists
// it (surfacing it in the inspector), removing it delists it, and it never
// expands to "all fields" the way the content toggle does.
func TestToggleVariantStyleShow(t *testing.T) {
	v := &catalog.Variant{}

	toggleVariantStyleShow(v, "Fill", true)
	if len(v.InspectorFields) != 1 || v.InspectorFields[0] != "Fill" {
		t.Fatalf("after opt-in Fill: want [Fill], got %v", v.InspectorFields)
	}

	// Opting in a second style field appends; content fields are untouched.
	toggleVariantStyleShow(v, "Accent", true)
	if len(v.InspectorFields) != 2 {
		t.Fatalf("after opt-in Accent: want 2 fields, got %v", v.InspectorFields)
	}

	// Re-opting an already-listed field is idempotent (no duplicate).
	toggleVariantStyleShow(v, "Fill", true)
	if len(v.InspectorFields) != 2 {
		t.Fatalf("re-opt-in Fill must not duplicate: got %v", v.InspectorFields)
	}

	// Opting out removes just that field.
	toggleVariantStyleShow(v, "Fill", false)
	if len(v.InspectorFields) != 1 || v.InspectorFields[0] != "Accent" {
		t.Fatalf("after opt-out Fill: want [Accent], got %v", v.InspectorFields)
	}

	// Opting out the last field clears the list to nil (not an empty slice).
	toggleVariantStyleShow(v, "Accent", false)
	if v.InspectorFields != nil {
		t.Fatalf("after opt-out all: want nil, got %v", v.InspectorFields)
	}
}
