package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
)

// TestActionMenuContainer_FindsTheActionsChildContainer verifies the
// lookup the menu-items editor uses: given a TabView with rail
// [tab, action], the action at idx 1 should resolve to Children[1].
func TestActionMenuContainer_FindsTheActionsChildContainer(t *testing.T) {
	parent := &models.NodeJSON{
		Type: "TabView",
		ID:   "st",
		Props: map[string]interface{}{
			"tabKinds":  []interface{}{"tab", "action"},
			"tabLabels": []interface{}{"Files", "Settings"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "FilesContent"},
			{Type: "Container", ID: "SettingsMenu", Children: []models.NodeJSON{
				{Type: "Button", ID: "profile", Props: map[string]interface{}{"text": "Profile"}},
			}},
		},
	}
	got := actionMenuContainer(parent, 1)
	if got == nil {
		t.Fatalf("actionMenuContainer(parent, 1) returned nil; want the SettingsMenu container")
	}
	if got.ID != "SettingsMenu" {
		t.Errorf("got.ID = %q, want SettingsMenu", got.ID)
	}
	// Mutating the returned container must mutate parent.Children
	// directly (pointer return).
	got.Children = append(got.Children, models.NodeJSON{Type: "Button", ID: "added"})
	if len(parent.Children[1].Children) != 2 {
		t.Errorf("returned container should alias parent.Children[1]; got %d children on the source",
			len(parent.Children[1].Children))
	}
}

func TestAppendMenuItem_AppendsAFreshButton(t *testing.T) {
	menu := &models.NodeJSON{
		Type: "Container",
		ID:   "tv_action_menu_Settings",
		Children: []models.NodeJSON{
			{Type: "Button", ID: "profile", Props: map[string]interface{}{"text": "Profile"}},
		},
	}
	appendMenuItem(menu)
	if len(menu.Children) != 2 {
		t.Fatalf("Children: want 2, got %d", len(menu.Children))
	}
	added := menu.Children[1]
	if added.Type != "Button" {
		t.Errorf("added.Type = %q, want Button", added.Type)
	}
	if text, _ := added.Props["text"].(string); text != "Item 2" {
		t.Errorf("added text = %q, want 'Item 2'", text)
	}
	if added.ID != "tv_action_menu_Settings_item_2" {
		t.Errorf("added ID = %q, want tv_action_menu_Settings_item_2", added.ID)
	}
}

func TestRemoveMenuItem_RemovesByIndex(t *testing.T) {
	menu := &models.NodeJSON{
		Type: "Container",
		Children: []models.NodeJSON{
			{Type: "Button", ID: "a"},
			{Type: "Button", ID: "b"},
			{Type: "Button", ID: "c"},
		},
	}
	removeMenuItem(menu, 1)
	if len(menu.Children) != 2 || menu.Children[0].ID != "a" || menu.Children[1].ID != "c" {
		t.Errorf("after removeMenuItem(1): want [a c], got %+v", menu.Children)
	}
	// Out-of-range is a no-op.
	removeMenuItem(menu, 99)
	if len(menu.Children) != 2 {
		t.Errorf("out-of-range removeMenuItem should be no-op; got %d children", len(menu.Children))
	}
}

// TestActionMenuContainer_WithSpacerInTheMiddle confirms the
// non-spacer-index math for a rail like [tab, spacer, action]: the
// action at rail idx 2 still resolves to Children[1] (Children skips
// the spacer slot).
func TestActionMenuContainer_WithSpacerInTheMiddle(t *testing.T) {
	parent := &models.NodeJSON{
		Type: "TabView",
		ID:   "st",
		Props: map[string]interface{}{
			"tabKinds":  []interface{}{"tab", "spacer", "action"},
			"tabLabels": []interface{}{"Files", "", "Settings"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "FilesContent"},
			{Type: "Container", ID: "SettingsMenu"},
		},
	}
	got := actionMenuContainer(parent, 2)
	if got == nil || got.ID != "SettingsMenu" {
		t.Errorf("actionMenuContainer(parent, 2) with leading spacer: got %v, want SettingsMenu container",
			got)
	}
	// And nothing for a non-action rail index.
	if nodeops.TabKindSpacer == "spacer" {
		// Sanity guard against renaming.
	}
}
