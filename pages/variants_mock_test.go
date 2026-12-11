package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

// TestVariantsMock_BuildConstructs proves the page's Go builder runs without
// panicking and installs the expected widget tree — the "materialise" half of
// the read/write loop (goread parse + gowrite emit are covered by
// pages_test.go's round-trip suite).
func TestVariantsMock_BuildConstructs(t *testing.T) {
	vm := NewVariantsMock()
	if vm == nil {
		t.Fatal("NewVariantsMock returned nil")
	}
	// A representative spine: panel shell, both accordions, and one cell of
	// each archetype (editable string, boolean switch, read-only chip,
	// token combo, numeric).
	for _, id := range []string{
		"vm-panel", "vm-badge", "vm-summary",
		"vm-fields", "vm-fields-table", "vm-style", "vm-style-table",
		"vm-fr2-val", "vm-fr1-val", "vm-fr6-val", "vm-sr2-val", "vm-sr6-val",
	} {
		if core.FindByID(vm, id) == nil {
			t.Errorf("Build: missing widget with id %q", id)
		}
	}
}
