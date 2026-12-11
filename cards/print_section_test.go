package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestPrintSection_AssemblesInOrder pins the print-section template:
// header plus the before/after checkboxes, in section order under the
// stable section id.
func TestPrintSection_AssemblesInOrder(t *testing.T) {
	node := &models.NodeJSON{Type: "Label", ID: "l", Props: map[string]interface{}{}}
	sec := NewPrintSection(node, func() {})
	if sec.ID() != "ed_printSection" {
		t.Errorf("section id = %q, want the stable section id", sec.ID())
	}
	kids := sec.Children()
	if len(kids) != 3 {
		t.Fatalf("section children = %d, want header + 2 checkboxes", len(kids))
	}
	want := []string{"ed_print_hdr", "ed_print_PrintBreakBefore", "ed_print_PrintBreakAfter"}
	for i, id := range want {
		if kids[i].ID() != id {
			t.Errorf("child %d id = %q, want %q", i, kids[i].ID(), id)
		}
		if core.FindByID(sec, id) == nil {
			t.Errorf("section missing control %q", id)
		}
	}
	if _, ok := core.FindByID(sec, "ed_print_PrintBreakBefore").(*inputs.Checkbox); !ok {
		t.Error("Break-before control is not a Checkbox")
	}
	if _, ok := core.FindByID(sec, "ed_print_PrintBreakAfter").(*inputs.Checkbox); !ok {
		t.Error("Break-after control is not a Checkbox")
	}
}

// TestPrintSection_ChildIDsStableAcrossSelections builds the section for
// two different selections and asserts the child ids (and order) never
// move: per-selection differences ride checked-state wiring, not rebuilt
// structure. It also re-binds one instance to the other selection and
// asserts the same ids with the other node's checked state.
func TestPrintSection_ChildIDsStableAcrossSelections(t *testing.T) {
	want := []string{"ed_print_hdr", "ed_print_PrintBreakBefore", "ed_print_PrintBreakAfter"}

	beforeNode := &models.NodeJSON{Type: "Label", ID: "a", Props: map[string]interface{}{
		"PrintBreakBefore": true,
	}}
	afterNode := &models.NodeJSON{Type: "Label", ID: "b", Props: map[string]interface{}{
		"PrintBreakAfter": true,
	}}

	secA := NewPrintSection(beforeNode, func() {})
	secB := NewPrintSection(afterNode, func() {})

	ids := func(s *PrintSection) []string {
		kids := s.Children()
		out := make([]string, 0, len(kids))
		for _, k := range kids {
			out = append(out, k.ID())
		}
		return out
	}
	equalIDs := func(a, b []string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}

	if got := ids(secA); !equalIDs(got, want) {
		t.Errorf("first selection child ids = %q, want %q", got, want)
	}
	if got := ids(secB); !equalIDs(got, want) {
		t.Errorf("second selection child ids = %q, want %q", got, want)
	}

	beforeA, _ := core.FindByID(secA, "ed_print_PrintBreakBefore").(*inputs.Checkbox)
	afterA, _ := core.FindByID(secA, "ed_print_PrintBreakAfter").(*inputs.Checkbox)
	if beforeA == nil || afterA == nil {
		t.Fatal("first section missing break checkboxes")
	}
	if !beforeA.Selected[0] {
		t.Error("first selection: Break-before box not pre-checked from stored true prop")
	}
	if afterA.Selected[0] {
		t.Error("first selection: Break-after box checked with no stored prop")
	}

	beforeB, _ := core.FindByID(secB, "ed_print_PrintBreakBefore").(*inputs.Checkbox)
	afterB, _ := core.FindByID(secB, "ed_print_PrintBreakAfter").(*inputs.Checkbox)
	if beforeB == nil || afterB == nil {
		t.Fatal("second section missing break checkboxes")
	}
	if beforeB.Selected[0] {
		t.Error("second selection: Break-before box checked with no stored prop")
	}
	if !afterB.Selected[0] {
		t.Error("second selection: Break-after box not pre-checked from stored true prop")
	}

	// Re-bind the first instance to the second selection: structure
	// stays put, checked state follows the new node.
	secA.Bind(afterNode, func() {})
	if got := ids(secA); !equalIDs(got, want) {
		t.Errorf("after Bind child ids = %q, want %q", got, want)
	}
	if beforeA.Selected[0] {
		t.Error("after Bind: Break-before box still checked from the old selection")
	}
	if !afterA.Selected[0] {
		t.Error("after Bind: Break-after box not following the new selection")
	}
}
