package cards

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
)

// The RadioButton adapter edits the persisted Options/Descriptions/Trailing
// arrays in node.Props. These tests pin that it keeps them index-aligned across
// add/remove/move (delegating to glimmer's lockstep mutators) and tolerates the
// []interface{} shape the source parser produces.

func radioNode(opts, descs, trailing []interface{}) *models.NodeJSON {
	props := map[string]interface{}{"Options": opts}
	if descs != nil {
		props["Descriptions"] = descs
	}
	if trailing != nil {
		props["Trailing"] = trailing
	}
	return &models.NodeJSON{Type: "RadioButton", ID: "r", Props: props}
}

func TestAdapter_DiscoveredForCollectionTypes(t *testing.T) {
	if _, ok := collectionAdapterFor(&models.NodeJSON{Type: "RadioButton"}); !ok {
		t.Fatal("RadioButton should have a collection adapter")
	}
	if _, ok := collectionAdapterFor(&models.NodeJSON{Type: "Button"}); ok {
		t.Fatal("Button has no collection — gear must stay hidden")
	}
}

func TestAdapter_ReadsInterfaceSliceShape(t *testing.T) {
	n := radioNode([]interface{}{"a", "b", "c"}, nil, nil)
	c, _ := collectionAdapterFor(n)
	if c.Count() != 3 || c.Label(1) != "b" {
		t.Fatalf("adapter misread []interface{} options: count=%d label1=%q", c.Count(), c.Label(1))
	}
}

func TestAdapter_AddAndRename(t *testing.T) {
	n := radioNode([]interface{}{"a", "b"}, nil, nil)
	c, _ := collectionAdapterFor(n)
	if idx := c.Add("c"); idx != 2 {
		t.Fatalf("Add returned %d, want 2", idx)
	}
	c.SetLabel(0, "A!")
	got := nodeops.PropStrings(n.Props["Options"])
	assertSeq(t, "Options", got, []string{"A!", "b", "c"})
}

func TestAdapter_RemoveKeepsParallelAligned(t *testing.T) {
	n := radioNode(
		[]interface{}{"a", "b", "c"},
		[]interface{}{"da", "db", "dc"},
		[]interface{}{"ta", "tb", "tc"},
	)
	c, _ := collectionAdapterFor(n)
	c.Remove(1) // drop "b"
	assertSeq(t, "Options", nodeops.PropStrings(n.Props["Options"]), []string{"a", "c"})
	assertSeq(t, "Descriptions", nodeops.PropStrings(n.Props["Descriptions"]), []string{"da", "dc"})
	assertSeq(t, "Trailing", nodeops.PropStrings(n.Props["Trailing"]), []string{"ta", "tc"})
}

func TestAdapter_MoveReordersEveryArray(t *testing.T) {
	n := radioNode(
		[]interface{}{"a", "b", "c", "d"},
		[]interface{}{"da", "db", "dc", "dd"},
		nil,
	)
	c, _ := collectionAdapterFor(n)
	c.Move(1, 2) // [a b c d] -> [a c b d]
	assertSeq(t, "Options", nodeops.PropStrings(n.Props["Options"]), []string{"a", "c", "b", "d"})
	assertSeq(t, "Descriptions", nodeops.PropStrings(n.Props["Descriptions"]), []string{"da", "dc", "db", "dd"})
}

func TestAdapter_EmptyParallelArrayPrunedFromProps(t *testing.T) {
	// Descriptions holds a single trailing-empty entry; after a remove that
	// leaves it all-empty the key must vanish, not serialize an empty slice.
	n := radioNode([]interface{}{"a", "b"}, []interface{}{"", ""}, nil)
	c, _ := collectionAdapterFor(n)
	c.Remove(0)
	if _, present := n.Props["Descriptions"]; present {
		t.Fatalf("all-empty Descriptions should be pruned from Props, got %v", n.Props["Descriptions"])
	}
}

func TestAdapter_ManagedFields(t *testing.T) {
	assertSeq(t, "radio", collectionManagedFields("RadioButton"), []string{"Options", "Descriptions", "Trailing"})
	// A bare label list manages only Options.
	assertSeq(t, "combobox", collectionManagedFields("ComboBox"), []string{"Options"})
	if collectionManagedFields("Button") != nil {
		t.Fatal("Button should have no managed fields")
	}
}

// ComboBox / Tree / ButtonGroup are data-bound: their gear opens the
// configure-data wizard, so they have NO inline-popover adapter but ARE
// configureDataTargets. A Container binds rows too (one stamped widget per
// row), so it gets the same header gear, opening the container-data wizard.
func TestAdapter_DataBoundRouteToWizard(t *testing.T) {
	for _, typ := range []string{"ComboBox", "Tree", "Table", "List", "Container", "ButtonGroup"} {
		if _, ok := collectionAdapterFor(&models.NodeJSON{Type: typ}); ok {
			t.Errorf("%s must have no inline popover adapter (it uses the wizard)", typ)
		}
		if !configureDataTarget(&models.NodeJSON{Type: typ}) {
			t.Errorf("%s must be a configureDataTarget", typ)
		}
	}
	if configureDataTarget(&models.NodeJSON{Type: "RadioButton"}) {
		t.Error("RadioButton edits inline; it is not a configureDataTarget")
	}
}

// SecondaryOptionsBindable is the single membership list for inline-edited
// selectors that can also bind to a query on demand. ComboBox is excluded (its
// primary editor is the wizard); ButtonGroup and child hosts have no
// string-source seam at all.
func TestSecondaryOptionsBindable_Membership(t *testing.T) {
	for _, typ := range []string{"RadioButton", "Checkbox"} {
		if !SecondaryOptionsBindable(typ) {
			t.Errorf("%s must be secondary-options-bindable", typ)
		}
	}
	for _, typ := range []string{"ComboBox", "Tree", "Container", "ButtonGroup", "TabView", "Stepper", "Button", "Label"} {
		if SecondaryOptionsBindable(typ) {
			t.Errorf("%s must not be secondary-options-bindable", typ)
		}
	}
}

// A ButtonGroup rail has no inline-popover adapter: its gear opens the
// button-group wizard, where the Source step owns the only member list.
func TestAdapter_ButtonGroupRoutesToWizard(t *testing.T) {
	n := &models.NodeJSON{Type: "ButtonGroup", ID: "bg", Props: map[string]interface{}{
		"members": []interface{}{
			map[string]interface{}{"Label": "One"},
			map[string]interface{}{"Label": "Two"},
		},
	}}
	if _, ok := collectionAdapterFor(n); ok {
		t.Fatal("ButtonGroup must have no inline popover adapter (it uses the wizard)")
	}
	if !configureDataTarget(n) {
		t.Fatal("ButtonGroup must be a configureDataTarget (gear opens the wizard)")
	}
}

// Stepper steps are child nodes carrying their title in Props["stepLabel"]; Add
// mints a child ID via the injected allocator, rename writes the child prop.
func TestAdapter_StepperChildLabels(t *testing.T) {
	n := &models.NodeJSON{Type: "Stepper", ID: "st", Children: []models.NodeJSON{
		{Type: "Container", ID: "s0", Props: map[string]interface{}{"stepLabel": "First"}},
	}}
	c, _ := collectionAdapterFor(n)
	c.(Mintable).SetMint(func(typ string) models.NodeJSON {
		return models.NodeJSON{Type: typ, ID: typ + "-new", Props: map[string]interface{}{"layout": "Vertical"}}
	})
	if c.Count() != 1 || c.Label(0) != "First" {
		t.Fatalf("misread steps: count=%d label0=%q", c.Count(), c.Label(0))
	}
	if idx := c.Add("Second"); idx != 1 {
		t.Fatalf("Add returned %d, want 1", idx)
	}
	if got := n.Children[1].ID; got != "Container-new" {
		t.Fatalf("added step ID = %q, want minted", got)
	}
	if got, _ := n.Children[1].Props["stepLabel"].(string); got != "Second" {
		t.Fatalf("added step label = %q", got)
	}
	// The host builds the whole node, so the step arrives with its type's
	// defaults — a layout host without "layout" has no engine and renders as a
	// thin strip whatever you put in it.
	if n.Children[1].Props["layout"] != "Vertical" {
		t.Errorf("added step lost the host's default props: %v", n.Children[1].Props)
	}
	c.SetLabel(0, "1st")
	if got, _ := n.Children[0].Props["stepLabel"].(string); got != "1st" {
		t.Fatalf("rename didn't write child stepLabel: %q", got)
	}
	c.Move(1, 0)
	if n.Children[0].Props["stepLabel"] != "Second" {
		t.Fatalf("move didn't reorder children")
	}
}

// StackedWidget pages have no title: rows are index-named and rename is a no-op,
// but add (minted child) / remove / reorder still work.
func TestAdapter_StackedIndexNamedNoRename(t *testing.T) {
	n := &models.NodeJSON{Type: "StackedWidget", ID: "sw", Children: []models.NodeJSON{
		{Type: "Container", ID: "p0"},
		{Type: "Container", ID: "p1"},
	}}
	c, _ := collectionAdapterFor(n)
	c.(Mintable).SetMint(func(typ string) models.NodeJSON {
		return models.NodeJSON{Type: typ, ID: "px", Props: map[string]interface{}{"layout": "Vertical"}}
	})
	if c.Label(0) != "Page 1" || c.Label(1) != "Page 2" {
		t.Fatalf("index labels wrong: %q %q", c.Label(0), c.Label(1))
	}
	c.SetLabel(0, "ignored") // no-op — pages carry no label
	if _, hasLabel := n.Children[0].Props["stepLabel"]; hasLabel {
		t.Fatal("StackedWidget page must not gain a label prop")
	}
	c.Add("whatever")
	if len(n.Children) != 3 || n.Children[2].ID != "px" {
		t.Fatalf("add didn't append a minted page: %d children", len(n.Children))
	}
}

// Stack shells title pages through their nav buttons: rows read button text,
// rename writes it, and structural edits keep host children, nav buttons,
// and Select wires in lockstep with wires reindexed by nav order.
func stackShellFixture() (*models.NodeJSON, *models.NodeJSON, *[]models.Wire) {
	host := &models.NodeJSON{Type: "StackedWidget", ID: "main-stack", Children: []models.NodeJSON{
		{Type: "Container", ID: "home-page"},
		{Type: "Container", ID: "settings-page"},
	}}
	nav := &models.NodeJSON{Type: "Container", ID: "main-nav", Children: []models.NodeJSON{
		{Type: "Button", ID: "main-nav-0", Props: map[string]interface{}{"text": "Home", "IconName": "home"}},
		{Type: "Button", ID: "main-nav-1", Props: map[string]interface{}{"text": "Settings", "IconName": "settings"}},
	}}
	wires := &[]models.Wire{
		{SenderID: "main-nav-0", SenderType: "Button", SignalName: "Clicked",
			ReceiverID: "main-stack", ReceiverType: "StackedWidget", Method: "Select", Args: []models.Arg{{Value: 0}}},
		{SenderID: "main-nav-1", SenderType: "Button", SignalName: "Clicked",
			ReceiverID: "main-stack", ReceiverType: "StackedWidget", Method: "Select", Args: []models.Arg{{Value: 1}}},
	}
	return host, nav, wires
}

func stackMint(seq *int) ChildNodeFactory {
	return func(typ string) models.NodeJSON {
		*seq++
		return models.NodeJSON{Type: typ, ID: "minted-" + string(rune('0'+*seq)), Props: map[string]interface{}{"layout": "Vertical"}}
	}
}

func wireArgsFor(t *testing.T, wires []models.Wire, sender string) int {
	t.Helper()
	for _, w := range wires {
		if w.SenderID == sender && w.Method == "Select" {
			if len(w.Args) != 1 {
				t.Fatalf("wire %q args = %+v, want one", sender, w.Args)
			}
			n, ok := w.Args[0].Value.(int)
			if !ok {
				t.Fatalf("wire %q arg is %T, want int", sender, w.Args[0].Value)
			}
			return n
		}
	}
	t.Fatalf("no Select wire for %q in %+v", sender, wires)
	return -1
}

func TestStackNav_RenameWritesButtonText(t *testing.T) {
	host, nav, wires := stackShellFixture()
	c, ok := ShellCollectionFor(&ShellPages{Host: host, Nav: nav, Wires: wires})
	if !ok {
		t.Fatal("stack shell should resolve a collection")
	}
	if c.Count() != 2 || c.Label(0) != "Home" || c.Label(1) != "Settings" {
		t.Fatalf("rows wrong: count=%d %q %q", c.Count(), c.Label(0), c.Label(1))
	}
	c.SetLabel(0, "Start")
	if nav.Children[0].Props["text"] != "Start" {
		t.Fatalf("rename didn't write nav button text: %v", nav.Children[0].Props)
	}
	if host.Children[0].ID != "home-page" {
		t.Fatal("rename must not touch pages")
	}
}

func TestStackNav_AddAppendsPageButtonWire(t *testing.T) {
	host, nav, wires := stackShellFixture()
	c, _ := ShellCollectionFor(&ShellPages{Host: host, Nav: nav, Wires: wires})
	seq := 0
	c.(Mintable).SetMint(stackMint(&seq))
	// Button mints need distinct IDs — the test minter counts up; the page
	// mint takes the first ID, the button the second.
	if idx := c.Add("Help"); idx != 2 {
		t.Fatalf("Add returned %d, want 2", idx)
	}
	if len(host.Children) != 3 || len(nav.Children) != 3 {
		t.Fatalf("children=%d nav=%d, want 3/3", len(host.Children), len(nav.Children))
	}
	if nav.Children[2].Props["text"] != "Help" {
		t.Fatalf("new button text = %v, want Help", nav.Children[2].Props)
	}
	if got := wireArgsFor(t, *wires, nav.Children[2].ID); got != 2 {
		t.Fatalf("new wire arg = %d, want 2", got)
	}
}

func TestStackNav_RemoveDropsButtonAndReindexes(t *testing.T) {
	host, nav, wires := stackShellFixture()
	c, _ := ShellCollectionFor(&ShellPages{Host: host, Nav: nav, Wires: wires})
	c.Remove(0)
	if len(host.Children) != 1 || host.Children[0].ID != "settings-page" {
		t.Fatalf("pages = %+v, want [settings-page]", host.Children)
	}
	if len(nav.Children) != 1 || nav.Children[0].Props["text"] != "Settings" {
		t.Fatalf("nav = %+v, want [Settings]", nav.Children)
	}
	for _, w := range *wires {
		if w.SenderID == "main-nav-0" {
			t.Fatalf("removed button's wire survived: %+v", w)
		}
	}
	if got := wireArgsFor(t, *wires, "main-nav-1"); got != 0 {
		t.Fatalf("survivor wire arg = %d, want 0 after reindex", got)
	}
}

func TestStackNav_MoveReordersBothAndReindexes(t *testing.T) {
	host, nav, wires := stackShellFixture()
	c, _ := ShellCollectionFor(&ShellPages{Host: host, Nav: nav, Wires: wires})
	c.Move(0, 1)
	if host.Children[0].ID != "settings-page" || host.Children[1].ID != "home-page" {
		t.Fatalf("pages not reordered: %+v", host.Children)
	}
	if nav.Children[0].Props["text"] != "Settings" || nav.Children[1].Props["text"] != "Home" {
		t.Fatalf("nav not reordered: %+v", nav.Children)
	}
	if got := wireArgsFor(t, *wires, "main-nav-1"); got != 0 {
		t.Fatalf("moved wire arg = %d, want 0", got)
	}
	if got := wireArgsFor(t, *wires, "main-nav-0"); got != 1 {
		t.Fatalf("moved wire arg = %d, want 1", got)
	}
}

func TestStackNav_HealsMissingWireOnEdit(t *testing.T) {
	host, nav, wires := stackShellFixture()
	*wires = (*wires)[:1] // hand-deleted second wire
	c, _ := ShellCollectionFor(&ShellPages{Host: host, Nav: nav, Wires: wires})
	c.Move(0, 1) // any structural edit reindexes
	if got := wireArgsFor(t, *wires, "main-nav-1"); got != 0 {
		t.Fatalf("healed wire arg = %d, want 0", got)
	}
}

func TestStackNav_NilNavDegradesToIndexRows(t *testing.T) {
	host, _, _ := stackShellFixture()
	c, ok := ShellCollectionFor(&ShellPages{Host: host})
	if !ok {
		t.Fatal("nil nav should still resolve (degraded)")
	}
	if c.Label(0) != "home-page" {
		t.Fatalf("degraded label = %q, want child-ID fallback", c.Label(0))
	}
	c.SetLabel(0, "ignored") // no nav: no-op, must not panic
	if len(host.Children) != 2 {
		t.Fatal("degraded rename must not touch pages")
	}
}

func TestShellCollection_DispatchesByHostType(t *testing.T) {
	tabHost := &models.NodeJSON{Type: "TabView", ID: "tv"}
	if _, ok := ShellCollectionFor(&ShellPages{Host: tabHost}); !ok {
		t.Fatal("TabView host should resolve")
	}
	if _, ok := ShellCollectionFor(nil); ok {
		t.Fatal("nil ShellPages must not resolve")
	}
	if _, ok := ShellCollectionFor(&ShellPages{}); ok {
		t.Fatal("nil host must not resolve")
	}
}

// Add is a guarded no-op when no allocator is injected (a child host can't mint
// a unique ID on its own).
func TestAdapter_ChildHostAddNoMint(t *testing.T) {
	n := &models.NodeJSON{Type: "Stepper", ID: "st"}
	c, _ := collectionAdapterFor(n)
	if idx := c.Add("x"); idx != -1 || len(n.Children) != 0 {
		t.Fatalf("Add without a minter must be a no-op, got idx=%d children=%d", idx, len(n.Children))
	}
}

func assertSeq(t *testing.T, name string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v (length)", name, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s = %v, want %v (index %d)", name, got, want, i)
		}
	}
}
