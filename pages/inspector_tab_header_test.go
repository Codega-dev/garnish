package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
)

func TestApplyTabKindChange_TabToSpacer_DropsContentChild(t *testing.T) {
	parent := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home", "Settings"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "Container1"},
			{Type: "Container", ID: "Container2"},
		},
	}
	applyTabKindChange(parent, 0, nodeops.TabKindSpacer, nil)
	kinds, _ := parent.Props["tabKinds"].([]string)
	if len(kinds) == 0 || kinds[0] != nodeops.TabKindSpacer {
		t.Errorf("kinds[0] = %v, want spacer", kinds)
	}
	if len(parent.Children) != 1 || parent.Children[0].ID != "Container2" {
		t.Errorf("Children after Tab→Spacer: want [Container2], got %+v", parent.Children)
	}
}

func TestApplyTabKindChange_SpacerToTab_InsertsFreshContainer(t *testing.T) {
	parent := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"", "Settings"},
			"tabKinds":  []interface{}{"spacer", "tab"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "Container2"},
		},
	}
	applyTabKindChange(parent, 0, nodeops.TabKindTab, nil)
	if len(parent.Children) != 2 {
		t.Fatalf("Children after Spacer→Tab: want 2 entries, got %d (%+v)", len(parent.Children), parent.Children)
	}
	if parent.Children[0].Type != "Container" {
		t.Errorf("Children[0].Type: want Container, got %s", parent.Children[0].Type)
	}
	if parent.Children[1].ID != "Container2" {
		t.Errorf("Children[1] should still be Container2, got %s", parent.Children[1].ID)
	}
	// All entries are now destinations — tabKinds is either missing
	// (the all-tab default) or contains only trailing "tab" entries.
	// Either form is correct; the canvas + gowrite treat them identically.
	kinds := nodeops.GetTabKinds(parent)
	for i, k := range kinds {
		if k != nodeops.TabKindTab {
			t.Errorf("kinds[%d] after Spacer→Tab: %q, want %q", i, k, nodeops.TabKindTab)
		}
	}
}

func TestApplyTabKindChange_TabToAction_SwapsToFreshMenuContainerAndKeepsLabel(t *testing.T) {
	parent := &models.NodeJSON{
		Type: "TabView",
		ID:   "st",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Files", "Settings"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "Container1"},
			{Type: "Container", ID: "OldContent2"},
		},
	}
	applyTabKindChange(parent, 1, nodeops.TabKindAction, nil)
	// Action now OWNS a Container child (its menu host). The previous
	// content Container is swapped for a fresh empty one — keeping the
	// page contents around when its rail entry is now a menu would
	// render the wrong thing at runtime.
	if len(parent.Children) != 2 {
		t.Fatalf("Children len after Tab→Action: want 2 (action keeps a menu Container), got %d (%+v)",
			len(parent.Children), parent.Children)
	}
	if parent.Children[0].ID != "Container1" {
		t.Errorf("Children[0]: want Container1 (untouched), got %s", parent.Children[0].ID)
	}
	if parent.Children[1].Type != "Container" || parent.Children[1].ID == "OldContent2" {
		t.Errorf("Children[1]: want fresh Container, got %+v", parent.Children[1])
	}
	if len(parent.Children[1].Children) != 0 {
		t.Errorf("freshly-swapped menu Container should start empty; got %d children",
			len(parent.Children[1].Children))
	}
	kinds, _ := parent.Props["tabKinds"].([]string)
	if len(kinds) != 2 || kinds[0] != nodeops.TabKindTab || kinds[1] != nodeops.TabKindAction {
		t.Errorf("kinds after Tab→Action: %v", kinds)
	}
	labels, _ := parent.Props["tabLabels"].([]interface{})
	if len(labels) != 2 || labels[1] != "Settings" {
		t.Errorf("tabLabels should still carry 'Settings' at idx 1; got %v", labels)
	}
}

func TestApplyTabKindChange_AllTabsNoOp_DeletesTabKindsProp(t *testing.T) {
	parent := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"A", "B"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "Container1"},
			{Type: "Container", ID: "Container2"},
		},
	}
	// Flipping a tab → tab (no-op) shouldn't leave a noisy tabKinds prop.
	applyTabKindChange(parent, 0, nodeops.TabKindTab, nil)
	if _, has := parent.Props["tabKinds"]; has {
		t.Errorf("no-op kind change should not introduce a tabKinds prop")
	}
}
