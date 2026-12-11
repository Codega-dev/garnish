package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestInspector_LiveTreeBoundAndPopulates verifies the live inspector path: Build()
// binds Tree1/Tree7 to the sources, and SetSelection makes those sources page rows.
func TestInspector_LiveTreeBoundAndPopulates(t *testing.T) {
	in := NewInspector()
	tree1, _ := core.FindByID(in, "Tree1").(*inputs.Tree)
	tree7, _ := core.FindByID(in, "Tree7").(*inputs.Tree)
	if tree1 == nil || tree7 == nil {
		t.Fatal("Tree1/Tree7 not found by ID")
	}
	if tree1.Source() == nil {
		t.Errorf("Tree1 not bound to a source by bindData()")
	}
	if tree7.Source() == nil {
		t.Errorf("Tree7 not bound to a source by bindData()")
	}

	for _, base := range []string{"Button", "Container", "Tree"} {
		in.SetSelection(&models.NodeJSON{Type: base, ID: "x", Props: map[string]interface{}{}})
		f := 0
		if tree1.Source() != nil {
			f = len(pageAll(tree1.Source()).Items)
		}
		s := 0
		if tree7.Source() != nil {
			s = len(pageAll(tree7.Source()).Items)
		}
		t.Logf("%s: Fields rows=%d  Style rows=%d", base, f, s)
		if f == 0 {
			t.Errorf("%s: Fields tree source has 0 rows after SetSelection", base)
		}
	}
}

// TestInspector_FilterBarHiddenWhenSelected guards the reported bug: selecting a
// widget shows the Fields/Style section, but the filter bars auto-generated above
// the (non-filterable, ShowFilter-off) field lists must NOT be force-shown with
// the rest of the section — that left a stray "Add filter" bar and a gap above
// the tables. setBodyVisible re-derives each bar's own visibility instead.
func TestInspector_FilterBarHiddenWhenSelected(t *testing.T) {
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{}})

	// The section is shown (its tree is visible)…
	if w := core.FindByID(in, "Tree1"); w == nil || !w.Base().IsVisible() {
		t.Fatal("Tree1 should be visible when a widget is selected")
	}
	// …and no filter bar comes with it. A Tree builds its bar lazily and only
	// when ShowFilter is on, so for these non-filterable field lists the bar
	// should not exist at all — a stronger guarantee than "exists but hidden",
	// and the one the widget now actually provides.
	for _, id := range []string{"Tree1-filterbar", "Tree7-filterbar"} {
		if w := core.FindByID(in, id); w != nil {
			t.Errorf("%s exists (visible=%v) — ShowFilter is off, so no bar should be built at all",
				id, w.Base().IsVisible())
		}
	}
}

// TestInspector_EmptyStateCollapsesBody: with no selection the Fields/Style body
// is hidden (so it collapses rather than showing orphaned empty tables) and the
// header shows a hint; selecting a widget re-shows the body.
func TestInspector_EmptyStateCollapsesBody(t *testing.T) {
	in := NewInspector()

	in.SetSelection(&models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{}})
	if w := core.FindByID(in, "Tree1"); w == nil || !w.Base().IsVisible() {
		t.Errorf("Tree1 should be visible when a widget is selected")
	}

	in.SetSelection(nil)
	for _, id := range bodySectionIDs {
		if w := core.FindByID(in, id); w != nil && w.Base().IsVisible() {
			t.Errorf("%s should be hidden with no selection (avoids orphaned tables)", id)
		}
	}
	if lbl, ok := core.FindByID(in, "ip-header").(*inputs.Label); ok {
		if !lbl.IsVisible() || lbl.Text == "" {
			t.Errorf("ip-header should show a hint with no selection; visible=%v text=%q", lbl.IsVisible(), lbl.Text)
		}
	}
}

// TestInspector_SameKindReselectShowsNewLabel guards the reported bug: two
// inputs of the same kind, edit one's Label, then select the other — the
// Fields tree must show the second widget's own value, not the first's.
//
// The Fields tree retains its selected row's *TreeNode across a source Reload
// (to keep selection/expansion). With identical row keys ("f:Label") for the
// same kind, the retained node must be refreshed with the new selection's data
// (and its cached editor dropped); otherwise the old pointer — still carrying
// the first widget's Cells — overwrites the fresh page and the inspector reads
// stale.
func TestInspector_SameKindReselectShowsNewLabel(t *testing.T) {
	in := NewInspector()
	tree1, _ := core.FindByID(in, "Tree1").(*inputs.Tree)
	if tree1 == nil {
		t.Fatal("Tree1 not found by ID")
	}
	node1 := &models.NodeJSON{Type: "TextInput", ID: "a", Props: map[string]interface{}{"Label": "First"}}
	node2 := &models.NodeJSON{Type: "TextInput", ID: "b", Props: map[string]interface{}{"Label": "Second"}}

	in.SetSelection(node1)
	// Simulate the user focusing the Label row (selecting it in the Fields
	// tree) and committing "Edited" — the retained-selection path that went
	// stale across same-key reloads.
	var labelNode *inputs.TreeNode
	for _, n := range tree1.VisibleNodes() {
		if tree1.RowKeyOf(n) == "f:Label" {
			labelNode = n
			break
		}
	}
	if labelNode == nil {
		t.Fatal("f:Label row not visible for TextInput")
	}
	tree1.ClearSelection()
	tree1.Select(labelNode)
	node1.Props["Label"] = "Edited"

	in.SetSelection(node2)
	for _, n := range tree1.VisibleNodes() {
		if tree1.RowKeyOf(n) != "f:Label" {
			continue
		}
		if len(n.Cells) < 2 {
			t.Fatal("f:Label row has no value cell")
		}
		ti, ok := n.Cells[1].(*inputs.TextInput)
		if !ok {
			t.Fatalf("f:Label value cell is %T, want *TextInput", n.Cells[1])
		}
		if ti.Text() != "Second" {
			t.Errorf("after reselect same kind: Label cell shows %q, want %q (first widget's value leaked)", ti.Text(), "Second")
		}
		return
	}
	t.Error("f:Label row not visible after reselect")
}
