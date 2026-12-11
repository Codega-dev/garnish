package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
)

// The TabView adapter follows the Stepper pattern: each tab is a child node
// labelled from the parent's rail-indexed tabLabels array, so the inspector's
// header gear offers the same add / rename / reorder / remove editor. These
// tests pin that the adapter keeps the parallel rail arrays (kinds, labels,
// icons, actions) aligned with Children — the shape ApplyTabsInOrder rebuilds
// the live TabView from.

func tabMint() ChildNodeFactory {
	n := 0
	return func(typ string) models.NodeJSON {
		n++
		return models.NodeJSON{
			Type:  typ,
			ID:    "minted",
			Props: map[string]interface{}{"layout": "vertical"},
		}
	}
}

func plainTabNode() *models.NodeJSON {
	return &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home", "Settings"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "c0"},
			{Type: "Container", ID: "c1"},
		},
	}
}

func tabLabels(n *models.NodeJSON) []string { return nodeops.GetTabLabels(n) }

func TestTabAdapter_DiscoveredForTabView(t *testing.T) {
	c, ok := collectionAdapterFor(&models.NodeJSON{Type: "TabView", ID: "tv"})
	if !ok {
		t.Fatal("TabView should have a collection adapter (the header-gear tab editor)")
	}
	if c.Count() != 0 {
		t.Fatalf("empty TabView should offer 0 rows, got %d", c.Count())
	}
}

func TestTabAdapter_PlainRailAddRenameRemove(t *testing.T) {
	n := plainTabNode()
	c, _ := collectionAdapterFor(n)
	c.(Mintable).SetMint(tabMint())
	if c.Count() != 2 || c.Label(0) != "Home" || c.Label(1) != "Settings" {
		t.Fatalf("misread tabs: count=%d labels=%q,%q", c.Count(), c.Label(0), c.Label(1))
	}
	if idx := c.Add("Docs"); idx != 2 {
		t.Fatalf("Add returned %d, want 2", idx)
	}
	if len(n.Children) != 3 || n.Children[2].Type != "Container" {
		t.Fatalf("Add should append a Container child, got %+v", n.Children)
	}
	assertSeq(t, "tabLabels", tabLabels(n), []string{"Home", "Settings", "Docs"})
	// A plain rail stays compact: no kinds prop for a rail that never
	// carried a spacer or action.
	if _, has := n.Props["tabKinds"]; has {
		t.Fatalf("plain-rail Add should not introduce tabKinds, got %v", n.Props["tabKinds"])
	}
	c.SetLabel(0, "Start")
	assertSeq(t, "tabLabels", tabLabels(n), []string{"Start", "Settings", "Docs"})
	c.Remove(1) // drop "Settings"
	assertSeq(t, "tabLabels", tabLabels(n), []string{"Start", "Docs"})
	if len(n.Children) != 2 || n.Children[0].ID != "c0" || n.Children[1].ID != "minted" {
		t.Fatalf("Remove should drop the owned child, got %+v", n.Children)
	}
}

func TestTabAdapter_AddMintsContainerWithDefaults(t *testing.T) {
	n := plainTabNode()
	c, _ := collectionAdapterFor(n)
	c.(Mintable).SetMint(func(typ string) models.NodeJSON {
		return models.NodeJSON{Type: typ, ID: typ + "-new", Props: map[string]interface{}{"layout": "vertical"}}
	})
	c.Add("Docs")
	got := n.Children[2]
	if got.ID != "Container-new" || got.Type != "Container" {
		t.Fatalf("added tab = %+v, want minted Container", got)
	}
	// The host builds the whole node, so the page arrives with its type's
	// defaults — a layout host without "layout" has no engine and renders
	// as a thin strip whatever is dropped into it.
	if got.Props["layout"] != "vertical" {
		t.Errorf("added tab lost the host's default props: %v", got.Props)
	}
	assertSeq(t, "tabLabels", tabLabels(n), []string{"Home", "Settings", "Docs"})
}

func TestTabAdapter_AddNoMint(t *testing.T) {
	n := plainTabNode()
	c, _ := collectionAdapterFor(n)
	if idx := c.Add("x"); idx != -1 || len(n.Children) != 2 {
		t.Fatalf("Add without a minter must be a no-op, got idx=%d children=%d", idx, len(n.Children))
	}
}

// A rail pinning a spacer / menu action to its tail (the M3 nav-rail shape):
// the new tab joins the destination block ahead of that run — the same
// rehoming canvasAddTab does — so it lands beside its siblings, not below
// the rail's menu.
func TestTabAdapter_SparseRailAddRehomes(t *testing.T) {
	n := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home", "", "Menu"},
			"tabKinds":  []interface{}{"tab", "spacer", "action"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "c0"},
			{Type: "Container", ID: "menu"},
		},
	}
	c, _ := collectionAdapterFor(n)
	c.(Mintable).SetMint(tabMint())
	if c.Count() != 2 || c.Label(0) != "Home" || c.Label(1) != "Menu" {
		t.Fatalf("spacer should own no row: count=%d labels=%q,%q", c.Count(), c.Label(0), c.Label(1))
	}
	if idx := c.Add("Docs"); idx != 1 {
		t.Fatalf("Add returned %d, want 1 (ahead of the spacer/action run)", idx)
	}
	assertSeq(t, "kinds", nodeops.GetTabKinds(n), []string{"tab", "tab", "spacer", "action"})
	assertSeq(t, "tabLabels", tabLabels(n), []string{"Home", "Docs", "", "Menu"})
	if len(n.Children) != 3 || n.Children[0].ID != "c0" || n.Children[1].ID != "minted" || n.Children[2].ID != "menu" {
		t.Fatalf("children out of rail order: %+v", n.Children)
	}
	if c.Count() != 3 || c.Label(1) != "Docs" {
		t.Fatalf("gear rows after Add: count=%d label1=%q", c.Count(), c.Label(1))
	}
}

// Removing the rail's only action leaves an all-tab rail: the kinds prop is
// trimmed away rather than kept as noise, and the menu child goes with it.
func TestTabAdapter_SparseRailRemoveActionTrimsKinds(t *testing.T) {
	n := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home", "Menu"},
			"tabKinds":  []interface{}{"tab", "action"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "c0"},
			{Type: "Container", ID: "menu"},
		},
	}
	c, _ := collectionAdapterFor(n)
	c.Remove(1)
	assertSeq(t, "tabLabels", tabLabels(n), []string{"Home"})
	if len(n.Children) != 1 || n.Children[0].ID != "c0" {
		t.Fatalf("children after action remove: %+v", n.Children)
	}
	if _, has := n.Props["tabKinds"]; has {
		t.Fatalf("all-tab rail should drop tabKinds, got %v", n.Props["tabKinds"])
	}
}

func TestTabAdapter_MovePlainRail(t *testing.T) {
	n := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"A", "B", "C"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "a"},
			{Type: "Container", ID: "b"},
			{Type: "Container", ID: "c"},
		},
	}
	c, _ := collectionAdapterFor(n)
	c.Move(2, 0) // [A B C] -> [C A B]
	assertSeq(t, "tabLabels", tabLabels(n), []string{"C", "A", "B"})
	if n.Children[0].ID != "c" || n.Children[1].ID != "a" || n.Children[2].ID != "b" {
		t.Fatalf("children didn't follow their tabs: %+v", n.Children)
	}
	if _, has := n.Props["tabKinds"]; has {
		t.Fatalf("plain-rail Move should not introduce tabKinds, got %v", n.Props["tabKinds"])
	}
}

// Ownership follows the moved entry, not the position: moving the action to
// the front carries its menu child with it, and the spacer still owns none.
func TestTabAdapter_MoveSparseRailKeepsContentBound(t *testing.T) {
	n := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home", "", "Menu"},
			"tabKinds":  []interface{}{"tab", "spacer", "action"},
			"tabIcons":  []interface{}{"home", "", "settings"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "c0"},
			{Type: "Container", ID: "menu"},
		},
	}
	c, _ := collectionAdapterFor(n)
	c.Move(1, 0) // action "Menu" ahead of "Home"
	assertSeq(t, "kinds", nodeops.GetTabKinds(n), []string{"action", "tab", "spacer"})
	assertSeq(t, "tabLabels", tabLabels(n), []string{"Menu", "Home", ""})
	assertSeq(t, "tabIcons", nodeops.PropStrings(n.Props["tabIcons"]), []string{"settings", "home", ""})
	if len(n.Children) != 2 || n.Children[0].ID != "menu" || n.Children[1].ID != "c0" {
		t.Fatalf("children didn't follow their entries: %+v", n.Children)
	}
}

// Icons ride alongside labels: an Add inserts a blank slot, a Remove splices
// it, so entry i keeps pointing at icon i.
func TestTabAdapter_IconsStayAligned(t *testing.T) {
	n := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home", "", "Menu"},
			"tabKinds":  []interface{}{"tab", "spacer", "action"},
			"tabIcons":  []interface{}{"home", "", "settings"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "c0"},
			{Type: "Container", ID: "menu"},
		},
	}
	c, _ := collectionAdapterFor(n)
	c.(Mintable).SetMint(tabMint())
	c.Add("Docs")
	assertSeq(t, "tabIcons", nodeops.PropStrings(n.Props["tabIcons"]), []string{"home", "", "", "settings"})
	c.Remove(0) // drop "Home"
	assertSeq(t, "tabIcons", nodeops.PropStrings(n.Props["tabIcons"]), []string{"", "", "settings"})
	assertSeq(t, "tabLabels", tabLabels(n), []string{"Docs", "", "Menu"})
}

// A legacy doc may carry fewer labels than tabs; renaming the uncovered tab
// pads the array rather than dropping the edit.
func TestTabAdapter_SetLabelPadsShortLabels(t *testing.T) {
	n := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "c0"},
			{Type: "Container", ID: "c1"},
		},
	}
	c, _ := collectionAdapterFor(n)
	if c.Count() != 2 {
		t.Fatalf("count = %d, want 2", c.Count())
	}
	c.SetLabel(1, "Two")
	assertSeq(t, "tabLabels", tabLabels(n), []string{"Home", "Two"})
}

// The gear's "+ Add" names the tab the way the canvas "+" does ("Tab N"),
// not the form's generic "Option N".
func TestTabAdapter_FormAddUsesTabDefaultLabel(t *testing.T) {
	n := plainTabNode()
	c, _ := collectionAdapterFor(n)
	c.(Mintable).SetMint(tabMint())
	f := NewOptionsForm(c, nil, nil)
	f.Add()
	assertSeq(t, "tabLabels", tabLabels(n), []string{"Home", "Settings", "Tab 3"})
	if f.Rows() != 3 {
		t.Fatalf("form rows = %d, want 3", f.Rows())
	}
}

// TestTabAdapter_GearAddedTabRebuilds is the adapter half of the header-gear
// tab editor: a doc edit in the adapter's shape (new child + tabLabels entry,
// as the gear writes it) keeps the parallel rail arrays aligned — the shape
// ApplyTabsInOrder rebuilds the live TabView from. The live rebuild half
// lives in widgets (TestCanvas_GearAddedTabRebuilds) to avoid a cards→widgets
// import cycle.
func TestTabAdapter_GearAddedTabRebuilds(t *testing.T) {
	n := plainTabNode()
	coll, ok := collectionAdapterFor(n)
	if !ok {
		t.Fatal("TabView should have a collection adapter")
	}
	coll.(Mintable).SetMint(tabMint())
	if idx := coll.Add("Tab 3"); idx != 2 {
		t.Fatalf("Add returned %d, want 2", idx)
	}
	if got := nodeops.GetTabLabels(n); len(got) != 3 || got[2] != "Tab 3" {
		t.Fatalf("tabLabels = %v, want [Home Settings Tab 3]", got)
	}
	if len(n.Children) != 3 {
		t.Fatalf("children after Add = %+v, want 3", n.Children)
	}
}

// The inspector shows the gear for a TabView selection and the popover lists
// one row per tab — the closest automatable stand-in for the live click-through.
func TestInspector_GearShowsForTabView(t *testing.T) {
	in := NewInspector()
	if in.optionsGear == nil {
		t.Fatal("inspector has no header gear")
	}
	in.SetSelection(&models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home", "Settings"},
		},
	})
	if !in.optionsGear.Base().IsVisible() {
		t.Fatal("gear must be visible for a TabView selection")
	}
	in.openOptionsEditor()
	if in.optionsPopover == nil {
		t.Fatal("openOptionsEditor should open a popover for a TabView")
	}
	form, ok := in.optionsPopover.Content().(*OptionsForm)
	if !ok {
		t.Fatalf("popover content should be an *OptionsForm, got %T", in.optionsPopover.Content())
	}
	if form.Rows() != 2 {
		t.Errorf("the tab editor listed %d rows, want 2", form.Rows())
	}
}
