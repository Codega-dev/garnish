package sourcetrip

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestConstruct_HideRootAppliesBeforeFlatten captures the inspector-edit
// regression: toggling HideRoot in the inspector wrote the new value
// into props and called Construct to rebuild the live widget, but
// Construct used to call applyTreeRows (which fires Tree.Refresh, the
// flatten that consults HideRoot) BEFORE ApplyProps assigned the new
// HideRoot value — so the cached visible list still contained Root and
// the canvas kept showing it. Construct now applies registry props first
// so the flatten respects them.
func TestConstruct_HideRootAppliesBeforeFlatten(t *testing.T) {
	props := map[string]interface{}{
		"HideRoot": true,
		"Rows":     []interface{}{map[string]interface{}{"Label": "Only row"}},
	}
	w := Construct("*inputs.Tree", "tt", props)
	tt, ok := w.(*inputs.Tree)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.Tree", w)
	}
	if !tt.HideRoot {
		t.Fatalf("HideRoot field = false after Construct; want true")
	}
	// With HideRoot=true the synthetic root node should NOT appear in
	// the visible list — only the user's row(s).
	visible := tt.VisibleNodes()
	if len(visible) != 1 {
		t.Fatalf("VisibleNodes len = %d, want 1 (root must be hidden); got labels: %v", len(visible), labelsOf(visible))
	}
	if visible[0].Label != "Only row" {
		t.Errorf("VisibleNodes[0].Label = %q, want %q", visible[0].Label, "Only row")
	}
}

// TestConstruct_SuppressHierarchyAppliesBeforeFlatten mirrors the
// HideRoot case: SuppressHierarchy gates whether column 0 reserves
// caret + indent space at layout time. Construct must set it before
// any layout/flatten state derives from it.
func TestConstruct_SuppressHierarchyAppliesBeforeFlatten(t *testing.T) {
	props := map[string]interface{}{
		"SuppressHierarchy": true,
		"Rows":              []interface{}{map[string]interface{}{"Label": "Row"}},
	}
	w := Construct("*inputs.Tree", "tt", props)
	tt := w.(*inputs.Tree)
	if !tt.SuppressHierarchy {
		t.Errorf("SuppressHierarchy = false after Construct; want true")
	}
}

func labelsOf(nodes []*inputs.TreeNode) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Label
	}
	return out
}
