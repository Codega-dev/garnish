package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestBuildPrintSection_Structure covers the Print section: a header plus
// the before/after break checkboxes, always present (pagination hints are
// meaningful on any block).
func TestBuildPrintSection_Structure(t *testing.T) {
	node := &models.NodeJSON{Type: "Label", ID: "l", Props: map[string]interface{}{}}
	sec := buildPrintSection(node, func() {})
	if sec == nil {
		t.Fatal("expected a Print section")
	}
	if len(sec.Children()) != 3 {
		t.Fatalf("section children = %d, want header + 2 checkboxes", len(sec.Children()))
	}
	for _, id := range []string{"ed_print_hdr", "ed_print_PrintBreakBefore", "ed_print_PrintBreakAfter"} {
		if core.FindByID(sec, id) == nil {
			t.Errorf("Print section missing control %q", id)
		}
	}
}

// TestBuildPrintSection_PrechecksFromProps covers the seeding path: a
// stored true prop pre-checks its box, an absent one leaves it clear.
func TestBuildPrintSection_PrechecksFromProps(t *testing.T) {
	node := &models.NodeJSON{Type: "Label", ID: "l", Props: map[string]interface{}{
		"PrintBreakBefore": true,
	}}
	sec := buildPrintSection(node, func() {})
	before, ok := core.FindByID(sec, "ed_print_PrintBreakBefore").(*inputs.Checkbox)
	if !ok {
		t.Fatal("Break-before control is not a Checkbox")
	}
	if !before.Selected[0] {
		t.Error("Break-before box not pre-checked from stored true prop")
	}
	after, ok := core.FindByID(sec, "ed_print_PrintBreakAfter").(*inputs.Checkbox)
	if !ok {
		t.Fatal("Break-after control is not a Checkbox")
	}
	if after.Selected[0] {
		t.Error("Break-after box checked with no stored prop")
	}
}

// TestBuildPrintSection_NilPropsSafe covers a fresh node with no props map.
func TestBuildPrintSection_NilPropsSafe(t *testing.T) {
	node := &models.NodeJSON{Type: "Label", ID: "l"}
	if sec := buildPrintSection(node, func() {}); sec == nil {
		t.Fatal("expected a Print section for a props-less node")
	}
	if node.Props == nil {
		t.Error("section must initialise the props map it writes to")
	}
}
