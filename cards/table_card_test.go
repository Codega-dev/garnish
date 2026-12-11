package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// layoutTableCard measures and lays out a card so its stamped field grid
// materialises its cell widgets (the Tree builds cells lazily at layout).
func layoutTableCard(w core.Widget) {
	w.Base().Measure(render.Constraints{MaxW: 900, MaxH: 600})
	w.Base().Layout(render.Rect{X: 0, Y: 0, W: 900, H: 600})
}

func visibleLabels(t *testing.T, tree *inputs.Tree) []string {
	t.Helper()
	var out []string
	for _, n := range tree.VisibleNodes() {
		out = append(out, n.Label)
	}
	return out
}

func equalLabels(a, b []string) bool {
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

// TestTableCard_StampedCardShowsFieldChildIDs builds a card over
// representative data (several rows, then fewer, then none) and asserts
// the child ids it shows: the stamped card chrome, the field grid, and
// the per-row labels.
func TestTableCard_StampedCardShowsFieldChildIDs(t *testing.T) {
	tab := models.Table{
		NodeID: "T",
		Name:   "Teacher",
		Fields: []models.TableField{
			{Name: "first", Type: "string"},
			{Name: "second", Type: "int"},
			{Name: "third", Type: "bool"},
		},
	}
	tc := NewTableCard(tab)
	layoutTableCard(tc)

	mustFind := func(id string) {
		t.Helper()
		if core.FindByID(tc, id) == nil {
			t.Errorf("expected child %q after stamping 3 fields", id)
		}
	}
	// Card chrome + host.
	mustFind(tc.ID() + "-host")
	mustFind("uml_card_T_hdr_text")
	mustFind("uml_card_T_body0")
	// Field grid.
	mustFind("uml_T_fields")
	grid, ok := core.FindByID(tc, "uml_T_fields").(*inputs.Tree)
	if !ok {
		t.Fatal("uml_T_fields is not a *inputs.Tree")
	}
	if got := visibleLabels(t, grid); !equalLabels(got, []string{"id", "first", "second", "third"}) {
		t.Errorf("labels = %v, want [id first second third]", got)
	}

	// Fewer: drop the middle row, restamp, relayout.
	tc.RemoveField(1)
	layoutTableCard(tc)
	mustFind("uml_card_T_hdr_text")
	mustFind("uml_T_fields")
	grid, ok = core.FindByID(tc, "uml_T_fields").(*inputs.Tree)
	if !ok {
		t.Fatal("uml_T_fields is not a *inputs.Tree after remove")
	}
	if got := visibleLabels(t, grid); !equalLabels(got, []string{"id", "first", "third"}) {
		t.Errorf("labels after remove = %v, want [id first third]", got)
	}

	// None: drop every field; only the synthetic id row remains.
	tc.RemoveField(1)
	tc.RemoveField(0)
	layoutTableCard(tc)
	mustFind("uml_T_fields")
	mustFind("uml_card_T_hdr_text")
	grid, ok = core.FindByID(tc, "uml_T_fields").(*inputs.Tree)
	if !ok {
		t.Fatal("uml_T_fields is not a *inputs.Tree with zero fields")
	}
	if got := visibleLabels(t, grid); !equalLabels(got, []string{"id"}) {
		t.Errorf("labels with zero fields = %v, want [id]", got)
	}
}
