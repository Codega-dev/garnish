package pages

import (
	"slices"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Name column lists distinct titles for its value picker, and a column
// with a value list derives as an enum, which offers no Contains. A ticket
// title is free text: finding "Plan 76" means typing part of it, so the
// column is declared text and its filter offers Contains.
func TestTickets_NameColumnFiltersAsTextWithContains(t *testing.T) {
	page := NewTickets()
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("Tree1 missing")
	}
	if got := tree.ColumnFilterKind(0); got != inputs.FilterKindText {
		t.Fatalf("Name column filter kind = %v, want FilterKindText", got)
	}
	if !slices.Contains(inputs.FilterOpsFor(tree.ColumnFilterKind(0)), inputs.FilterContains) {
		t.Error("Name column filter does not offer Contains")
	}
}
