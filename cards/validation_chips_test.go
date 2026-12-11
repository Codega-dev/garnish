package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestValidationChips_MirrorsSource proves the migrated contract: the chip wrap
// is a bound view of the data.Strings source — external mutations (the wizard
// path) restamp chips, the "+" affordance stays pinned last, value updates land
// in the inline editor, and every mutation surfaces through onChange.
func TestValidationChips_MirrorsSource(t *testing.T) {
	var got [][]string
	vc := NewValidationChips("vt", "int",
		[]string{"required", "min=5"},
		[]string{"required", "min", "max", "email"},
		func(v []string) { got = append(got, v) })

	kids := vc.chips.Base().Children()
	if len(kids) != 3 { // 2 stamped items + trailing "+"
		t.Fatalf("children = %d, want 3", len(kids))
	}
	if kids[len(kids)-1] != core.Widget(vc.addBtn) {
		t.Errorf("add button is not the last child")
	}

	// External append (what a wizard editing the same source would do).
	vc.src.Append("email")
	kids = vc.chips.Base().Children()
	if len(kids) != 4 || kids[3] != core.Widget(vc.addBtn) {
		t.Fatalf("after append: %d children, last-is-add=%v", len(kids), kids[len(kids)-1] == core.Widget(vc.addBtn))
	}
	if len(got) == 0 || len(got[len(got)-1]) != 3 {
		t.Fatalf("onChange after append = %v", got)
	}

	// External value update lands in the pill's inline editor.
	minKey := vc.src.KeyAt(1)
	vc.src.SetAt(1, "min=9")
	ed, ok := core.FindByID(vc, "vt-item-2-pval").(*inputs.TextInput)
	if !ok {
		t.Fatalf("pill editor for min not found")
	}
	if ed.Text() != "9" {
		t.Errorf("editor text = %q, want 9", ed.Text())
	}

	// Removal restamps and keeps the "+" last.
	vc.src.Remove(0) // drop "required"
	kids = vc.chips.Base().Children()
	if len(kids) != 3 || kids[2] != core.Widget(vc.addBtn) {
		t.Fatalf("after remove: %d children, last-is-add=%v", len(kids), kids[len(kids)-1] == core.Widget(vc.addBtn))
	}
	if want := []string{"min=9", "email"}; len(got[len(got)-1]) != 2 ||
		got[len(got)-1][0] != want[0] || got[len(got)-1][1] != want[1] {
		t.Errorf("final onChange = %v, want %v", got[len(got)-1], want)
	}

	// Editor-driven edit goes through the source (SetAt), not a private copy.
	vc.src.SetAt(vc.src.IndexOfKey(minKey), joinValidatorTag("min", "12"))
	if vc.src.At(0) != "min=12" || ed.Text() != "12" {
		t.Errorf("source edit did not round back: src=%q ed=%q", vc.src.At(0), ed.Text())
	}
}

// TestValidationChips_StampedRowIDs proves the stamped rows carry stable ids
// through structural edits: several validations show their row ids in order
// (with the parameterized row's pill editor under its source key), removing
// one drops exactly its row, and removing all leaves only the trailing "+".
func TestValidationChips_StampedRowIDs(t *testing.T) {
	vc := NewValidationChips("vx", "string",
		[]string{"required", "min=3", "email"},
		[]string{"required", "min", "email"},
		nil)

	stampedIDs := func() []string {
		var out []string
		for _, ch := range vc.chips.Base().Children() {
			if ch == core.Widget(vc.addBtn) {
				continue
			}
			out = append(out, ch.ID())
		}
		return out
	}
	want := []string{"vx-item-1", "vx-item-2", "vx-item-3"}
	if got := stampedIDs(); !equalStrings(got, want) {
		t.Fatalf("several: stamped ids = %v, want %v", got, want)
	}
	// The parameterized row stamps its pill editor under the row's id.
	if ed := core.FindByID(vc, "vx-item-2-pval"); ed == nil {
		t.Fatalf("several: pill editor vx-item-2-pval missing")
	}

	// Fewer: removing the middle tag drops exactly its row; the "+"
	// stays pinned last and the surviving rows keep their ids.
	vc.src.Remove(1)
	want = []string{"vx-item-1", "vx-item-3"}
	if got := stampedIDs(); !equalStrings(got, want) {
		t.Fatalf("fewer: stamped ids = %v, want %v", got, want)
	}
	kids := vc.chips.Base().Children()
	if kids[len(kids)-1] != core.Widget(vc.addBtn) {
		t.Fatalf("fewer: add button is not the last child")
	}
	if ed := core.FindByID(vc, "vx-item-2-pval"); ed != nil {
		t.Fatalf("fewer: removed pill editor vx-item-2-pval still present")
	}

	// None: removing the rest leaves only the trailing "+".
	vc.src.Remove(1) // "email" shifted to index 1
	vc.src.Remove(0) // "required"
	if got := stampedIDs(); len(got) != 0 {
		t.Fatalf("none: stamped ids = %v, want none", got)
	}
	kids = vc.chips.Base().Children()
	if len(kids) != 1 || kids[0] != core.Widget(vc.addBtn) {
		t.Fatalf("none: children = %d, want just the add button", len(kids))
	}
}

func equalStrings(a, b []string) bool {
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

// TestValidationChips_AddHiddenWithoutVocabulary guards the no-dead-controls
// rule: the "+" is declared in the tree but hidden when no tags apply.
func TestValidationChips_AddHiddenWithoutVocabulary(t *testing.T) {
	vc := NewValidationChips("vb", "bool", nil, nil, nil)
	if vc.addBtn.IsVisible() {
		t.Errorf("add button visible with an empty vocabulary")
	}
	if core.FindByID(vc, "vb-add") == nil {
		t.Errorf("add button missing from the declared tree")
	}
}
