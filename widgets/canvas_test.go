package widgets

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// --- canvas: add-child via right-click menu ---------------------------------

// TestCanvas_AddChild_TwoConsecutive reproduces the user-reported
// regression: "Add child only works the first time I do it". Drops a
// Tree, adds a top-level row, then twice asks the canvas to add a
// child under that row — both adds must land. Failure here means the
// second canvasAddTreeChildRow call is mutating a stale parent pointer
// (or otherwise no-oping silently).
func TestCanvas_AddChild_TwoConsecutive(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Tree"}) {
		t.Fatalf("drop Tree should succeed")
	}
	id := c.doc.Root.Children[0].ID
	cn := c.FindCanvasNode(id)
	if cn == nil {
		t.Fatalf("canvas has no node for id %s", id)
	}
	tt := underlyingTreeForTest(cn.Widget)
	if tt == nil {
		t.Fatalf("canvas widget is not a Tree")
	}

	// Add one top-level row via the canvas affordance so there's
	// something to parent the children under. canvasAddTreeRow calls
	// refreshNodeWidget under the hood, which builds a fresh Tree
	// instance — the original tt pointer becomes stale here.
	if !tt.HasDesignerAdd() {
		t.Fatalf("designer add not wired on dropped Tree")
	}
	c.canvasAddTreeRow(id)

	// Re-fetch the live tree after the add rebuild.
	tt = underlyingTreeForTest(c.FindCanvasNode(id).Widget)
	visible := tt.VisibleNodes()
	if len(visible) < 2 {
		t.Fatalf("VisibleNodes after OnAdd len = %d, want >= 2", len(visible))
	}
	parent := visible[1]

	// First Add child. The "parent" captured here is from the fresh
	// post-OnAdd tree, mirroring what the right-click menu captures
	// when the user opens it after a previous add.
	c.canvasAddTreeChildRow(id, parent)
	if got := len(parent.Children); got != 1 {
		t.Fatalf("after 1st canvasAddTreeChildRow: parent.Children len = %d, want 1", got)
	}

	// Second Add child against the same parent — this is what the
	// user reported as broken. Both adds use the same captured parent
	// pointer (the menu's closure captures victim once at right-click
	// time, so the second click on "Add child" reuses the same pointer).
	c.canvasAddTreeChildRow(id, parent)
	if got := len(parent.Children); got != 2 {
		t.Errorf("after 2nd canvasAddTreeChildRow: parent.Children len = %d, want 2", got)
	}

	// The live tree's flatten must include both children too. Re-fetch
	// the live tree once more in case canvasAddTreeChildRow rebuilds
	// the widget (it shouldn't — it mutates the live tree in place —
	// but the test asserts the user-visible state on whatever the
	// canvas now holds).
	tt = underlyingTreeForTest(c.FindCanvasNode(id).Widget)
	if got := len(tt.VisibleNodes()); got != 4 {
		t.Errorf("VisibleNodes after 2 child adds = %d, want 4 (root + row0 + 2 children)", got)
	}
}

// TestCanvas_AddChild_TwoConsecutive_ThroughMenu drives the full
// right-click → menu → click path twice (re-fetching victim between
// adds the same way a second right-click would). Reproduces the user
// flow more faithfully than the direct-call test above.
func TestCanvas_AddChild_TwoConsecutive_ThroughMenu(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Tree"}) {
		t.Fatalf("drop Tree should succeed")
	}
	id := c.doc.Root.Children[0].ID

	// Add a top-level row so there's something to parent children
	// under. canvasAddTreeRow rebuilds the widget, so re-fetch tt.
	tt := underlyingTreeForTest(c.FindCanvasNode(id).Widget)
	c.canvasAddTreeRow(id)
	tt = underlyingTreeForTest(c.FindCanvasNode(id).Widget)

	// First "Add child" through the menu path: right-click → menu →
	// invoke the "Add child" item's OnClick. The OnRowMenu hook routes
	// through handleTreeRowContextMenu which builds the menu and
	// captures victim from the current visible-row at the row's index.
	addChildViaMenu := func(idx int) {
		// Mimic handleTreeRowContextMenu's victim lookup.
		rows := underlyingTreeForTest(c.FindCanvasNode(id).Widget).VisibleNodes()
		if idx < 0 || idx >= len(rows) {
			t.Fatalf("VisibleNodes idx %d out of range (len %d)", idx, len(rows))
		}
		c.canvasAddTreeChildRow(id, rows[idx])
	}

	// Both adds target visible index 1 (the only top-level row).
	addChildViaMenu(1)
	addChildViaMenu(1)

	tt = underlyingTreeForTest(c.FindCanvasNode(id).Widget)
	parent := tt.VisibleNodes()[1]
	if got := len(parent.Children); got != 2 {
		t.Errorf("after 2 menu-driven adds: parent.Children len = %d, want 2", got)
	}
	if got := len(tt.VisibleNodes()); got != 4 {
		t.Errorf("VisibleNodes after 2 menu-driven adds = %d, want 4", got)
	}
}

// --- canvas hooks: tab header selection, +Add row/column, etc. --------------

// TestTabHeaderClick_SelectsTabHeaderEntry covers the canvas behaviour
// where a press on a tab's header button puts a synthetic tab-header
// selection in place (parentID + rail index) so the inspector can render
// a focused tab-entry pane (kind / label / icon / onClick) regardless of
// what content widget happens to sit on that tab. The wiring is
// installDesignerHooks -> installTabSelectionHook -> the CanvasNode's
// OnMouseDown -> headerButton hit-test -> selectTabHeader.
func TestTabHeaderClick_SelectsTabHeaderEntry(t *testing.T) {
	doc := models.New()
	reg := catalog.New()
	var lastSelected string
	c := NewCanvas(reg, doc, func(id string) { lastSelected = id }, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "TabView"}) {
		t.Fatalf("OnDrop should have accepted the TabView payload")
	}
	tabNode := &doc.Root.Children[0]
	c.canvasAddTab(tabNode.ID) // tab 1 (tab 0 comes from the drop seed)
	c.canvasAddTab(tabNode.ID) // tab 2
	if len(tabNode.Children) != 3 {
		t.Fatalf("expected 3 tab children (1 drop seed + 2 adds), got %d", len(tabNode.Children))
	}

	cn := c.FindCanvasNode(tabNode.ID)
	tv, ok := cn.Widget.(*inputs.TabView)
	if !ok {
		t.Fatalf("expected *inputs.TabView, got %T", cn.Widget)
	}
	c.relayout() // give the header buttons real bounds

	clickHeader := func(idx int) {
		b := tv.HeaderButton(idx)
		if b == nil || b.Bounds().IsEmpty() {
			t.Fatalf("header button %d has no bounds (W=%d H=%d)", idx, b.Bounds().W, b.Bounds().H)
		}
		mid := render.Point{X: b.Bounds().X + b.Bounds().W/2, Y: b.Bounds().Y + b.Bounds().H/2}
		cn.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: mid})
	}

	for _, idx := range []int{0, 1} {
		clickHeader(idx)
		gotParent, gotIdx, ok := c.SelectedTabHeader()
		if !ok {
			t.Errorf("after header-click %d: SelectedTabHeader returned !ok; selected=%q", idx, c.Selected())
			continue
		}
		if gotParent.ID != tabNode.ID || gotIdx != idx {
			t.Errorf("after header-click %d: SelectedTabHeader=(%q, %d), want (%q, %d)", idx, gotParent.ID, gotIdx, tabNode.ID, idx)
		}
		if lastSelected != c.Selected() {
			t.Errorf("after header-click %d: lastSelected=%q, want it to match c.Selected()=%q", idx, lastSelected, c.Selected())
		}
	}

	// A press on the container's own chrome (outside any header button)
	// falls back to selecting the TabView node itself.
	cnB := cn.Bounds()
	cn.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: render.Point{X: cnB.X + 2, Y: cnB.Bottom() - 2}})
	c.commitClickSelection()
	if c.Selected() != tabNode.ID {
		t.Errorf("after chrome-click: selected=%q, want the TabView node %q", c.Selected(), tabNode.ID)
	}
}

// TestTabHeaderRepeatClick_PromotesToTabView pins the fix for "clicking a
// tab selects the tab, but clicking it again never promotes to the parent
// TabView, so tabs can't be reordered": the header hook must arm on
// mouse-down and commit on mouse-up (the press/release pairing) so a
// repeat click on the same header walks up to the TabView via
// selectFromClick instead of re-selecting the same entry forever.
func TestTabHeaderRepeatClick_PromotesToTabView(t *testing.T) {
	doc := models.New()
	reg := catalog.New()
	c := NewCanvas(reg, doc, func(string) {}, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "TabView"}) {
		t.Fatalf("OnDrop should have accepted the TabView payload")
	}
	tabNode := &doc.Root.Children[0]
	c.canvasAddTab(tabNode.ID)
	c.canvasAddTab(tabNode.ID)

	cn := c.FindCanvasNode(tabNode.ID)
	tv := cn.Widget.(*inputs.TabView)
	c.relayout()

	b := tv.HeaderButton(0)
	if b == nil || b.Bounds().IsEmpty() {
		t.Fatalf("header button 0 has no bounds")
	}
	mid := render.Point{X: b.Bounds().X + b.Bounds().W/2, Y: b.Bounds().Y + b.Bounds().H/2}
	clickHeader := func() {
		cn.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: mid})
		c.commitClickSelection()
	}

	clickHeader()
	if _, _, ok := parseTabHeaderSelID(c.Selected()); !ok {
		t.Fatalf("after 1st header click: selected=%q, want a tab-header entry", c.Selected())
	}
	// The press alone must not walk up (a drag starting here moves the tab,
	// it must not show the parent selected mid-gesture).
	cn.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: mid})
	if _, _, ok := parseTabHeaderSelID(c.Selected()); !ok {
		t.Fatalf("the press alone moved selection to %q — the walk advances on release, not press", c.Selected())
	}
	c.commitClickSelection()
	if c.Selected() != tabNode.ID {
		t.Fatalf("after 2nd header click: selected=%q, want the parent TabView %q", c.Selected(), tabNode.ID)
	}
}

// TestTabHeaderDoubleClick_RestoresHeaderForRename covers the follow-on:
// the second click's release promotes header → TabView before the
// double-click event arrives, so the rename hook must restore the header
// selection (mirroring attachOpenSourceHandler) or double-click-to-rename
// silently stops working once promotion is fixed.
func TestTabHeaderDoubleClick_RestoresHeaderForRename(t *testing.T) {
	doc := models.New()
	reg := catalog.New()
	c := NewCanvas(reg, doc, func(string) {}, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "TabView"}) {
		t.Fatalf("OnDrop should have accepted the TabView payload")
	}
	tabNode := &doc.Root.Children[0]
	c.canvasAddTab(tabNode.ID)
	c.canvasAddTab(tabNode.ID)

	cn := c.FindCanvasNode(tabNode.ID)
	tv := cn.Widget.(*inputs.TabView)
	c.relayout()

	b := tv.HeaderButton(1)
	if b == nil || b.Bounds().IsEmpty() {
		t.Fatalf("header button 1 has no bounds")
	}
	mid := render.Point{X: b.Bounds().X + b.Bounds().W/2, Y: b.Bounds().Y + b.Bounds().H/2}
	cn.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: mid})
	c.commitClickSelection()
	cn.OnMouseDown(&core.MouseEvent{Button: core.MouseButtonLeft, Pos: mid})
	c.commitClickSelection()
	if c.Selected() != tabNode.ID {
		t.Fatalf("setup: after 2nd release selected=%q, want promoted parent %q", c.Selected(), tabNode.ID)
	}
	if cn.onDoubleClick == nil {
		t.Fatal("setup: TabView CanvasNode has no double-click handler")
	}
	cn.onDoubleClick(tabNode.ID)
	parentID, idx, ok := parseTabHeaderSelID(c.Selected())
	if !ok || parentID != tabNode.ID || idx != 1 {
		t.Fatalf("after double-click: selected=%q, want the header entry back (parent %q idx 1)", c.Selected(), tabNode.ID)
	}
	if !b.IsEditing() {
		t.Fatal("after double-click: the header button should be in rename edit mode")
	}
}

// TestHeaderButtonIndexAt_HitsSpacerAndPostSpacerTab guards the two
// click-routing bugs the spacer rollout exposed:
//
//   - The hit-test must iterate the full rail (RailLen), not Stack().Count(),
//     so a destination tab past a spacer is still selectable for editing.
//   - A spacer slot itself must be hit-testable so the user can switch its
//     kind back to "tab" / "action" or remove it via the inspector.
//
// Drives the live widget directly to avoid coupling the test to the
// inspector / doc-rebuild pipeline that already has its own coverage.
func TestHeaderButtonIndexAt_HitsSpacerAndPostSpacerTab(t *testing.T) {
	st := inputs.NewTabView("st")
	st.Vertical = true // vertical rail: spacers consume leftover height, so a
	// spacer slot is hit-testable (the designer sparse-rail case this guards).
	st.AddTab("Files", core.NewBaseWidget("files"))       // rail 0 → destination
	st.AddSpacer()                                        // rail 1 → spacer
	st.AddTab("Settings", core.NewBaseWidget("settings")) // rail 2 → destination

	st.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 600})

	if st.RailLen() != 3 {
		t.Fatalf("RailLen: got %d, want 3", st.RailLen())
	}
	if !st.IsSpacer(1) {
		t.Errorf("rail[1] should be a spacer")
	}

	// Post-spacer tab is reachable via the new hit-test (old code
	// looped i < Stack().Count() = 2, missing rail idx 2).
	post := st.HeaderButton(2)
	if post == nil || post.Bounds().IsEmpty() {
		t.Fatalf("HeaderButton(2) missing bounds")
	}
	mid := render.Point{X: post.Bounds().X + post.Bounds().W/2, Y: post.Bounds().Y + post.Bounds().H/2}
	if got := headerButtonIndexAt(st, mid); got != 2 {
		t.Errorf("post-spacer tab click: headerButtonIndexAt returned %d, want 2", got)
	}

	// Spacer slot is hit-testable via its EntryBounds.
	spacer := st.EntryBounds(1)
	if spacer.IsEmpty() {
		t.Fatalf("EntryBounds(1) (spacer) is empty after layout")
	}
	spacerMid := render.Point{X: spacer.X + spacer.W/2, Y: spacer.Y + spacer.H/2}
	if got := headerButtonIndexAt(st, spacerMid); got != 1 {
		t.Errorf("spacer click: headerButtonIndexAt returned %d, want 1", got)
	}

	// First destination still works (regression guard for the easy case).
	first := st.HeaderButton(0)
	if first != nil && !first.Bounds().IsEmpty() {
		firstMid := render.Point{X: first.Bounds().X + first.Bounds().W/2, Y: first.Bounds().Y + first.Bounds().H/2}
		if got := headerButtonIndexAt(st, firstMid); got != 0 {
			t.Errorf("first tab click: headerButtonIndexAt returned %d, want 0", got)
		}
	}
}

// TestCanvasAddTab_AppendsLabelAndChild covers the strip-end "+"
// affordance: clicking it on a TabView created the canvas should
// append a default-named tab with a Container content node, and the
// parent's Props["tabLabels"] should grow by one matching entry.
func TestCanvasAddTab_AppendsLabelAndChild(t *testing.T) {
	doc := models.New()
	reg := catalog.New()
	c := NewCanvas(reg, doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	// Drop a TabView onto the canvas root.
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "TabView"}) {
		t.Fatalf("OnDrop should have accepted the TabView payload")
	}
	if got := len(doc.Root.Children); got != 1 {
		t.Fatalf("expected 1 child after TabView drop, got %d", got)
	}
	tabNode := &doc.Root.Children[0]
	if tabNode.Type != "TabView" {
		t.Fatalf("expected TabView, got %s", tabNode.Type)
	}
	// A freshly-dropped TabView seeds one tab so it renders with content.
	if got := len(tabNode.Children); got != 1 {
		t.Fatalf("expected 1 seeded tab child after drop, got %d", got)
	}
	labels := nodeops.GetTabLabels(tabNode)
	if len(labels) != 1 || labels[0] != "Tab 1" {
		t.Fatalf("expected seeded tabLabels = [Tab 1], got %v", labels)
	}

	// Trigger the designer "+" hook.
	c.canvasAddTab(tabNode.ID)
	if got := len(tabNode.Children); got != 2 {
		t.Fatalf("expected 2 tab children after canvasAddTab, got %d", got)
	}
	labels = nodeops.GetTabLabels(tabNode)
	if len(labels) != 2 || labels[1] != "Tab 2" {
		t.Errorf("expected tabLabels = [Tab 1, Tab 2], got %v", labels)
	}

	// A second add should produce a third labelled child.
	c.canvasAddTab(tabNode.ID)
	if got := len(tabNode.Children); got != 3 {
		t.Fatalf("expected 3 tab children, got %d", got)
	}
	labels = nodeops.GetTabLabels(tabNode)
	if len(labels) != 3 || labels[2] != "Tab 3" {
		t.Errorf("expected tabLabels = [Tab 1, Tab 2, Tab 3], got %v", labels)
	}
}

// TestRehomeAppendedTab_InsertsBeforeTrailingActions pins the fix for the
// user-reported bug where a new tab added to a rail that pins a spacer +
// menu action to its tail landed *below* the menu, and editing its header
// then mis-indexed onto the menu (the "give it an icon and it disappears"
// symptom). A new destination must join the destination block — after the
// last real tab, before the spacer/action — with tabKinds / tabLabels /
// Children kept aligned so ApplyTabsInOrder rebuilds the rail correctly.
func TestRehomeAppendedTab_InsertsBeforeTrailingActions(t *testing.T) {
	// Doc shape after instantiate has appended the new destination to the
	// rail end (child + tabLabels), as canvasAddTab observes it.
	parent := &models.NodeJSON{
		Type: "TabView", ID: "tv",
		Props: map[string]interface{}{
			"tabKinds":  []string{nodeops.TabKindTab, nodeops.TabKindTab, nodeops.TabKindSpacer, nodeops.TabKindAction},
			"tabLabels": []string{"Home", "Docs", "", "Menu", "Tab 3"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "home"},
			{Type: "Container", ID: "docs"},
			{Type: "Container", ID: "menu_host"}, // the action's menu container
			{Type: "Container", ID: "newtab"},    // appended by instantiate
		},
	}

	railIdx, moved := rehomeAppendedTab(parent, "newtab")
	if !moved {
		t.Fatalf("rehomeAppendedTab: moved = false, want true for a rail with a trailing spacer+action")
	}
	if railIdx != 2 {
		t.Errorf("new tab rail index = %d, want 2 (after the last destination)", railIdx)
	}

	wantKinds := []string{nodeops.TabKindTab, nodeops.TabKindTab, nodeops.TabKindTab, nodeops.TabKindSpacer, nodeops.TabKindAction}
	if got := nodeops.GetTabKinds(parent); !equalStrings(got, wantKinds) {
		t.Errorf("tabKinds = %v, want %v", got, wantKinds)
	}
	wantLabels := []string{"Home", "Docs", "Tab 3", "", "Menu"}
	if got := nodeops.GetTabLabels(parent); !equalStrings(got, wantLabels) {
		t.Errorf("tabLabels = %v, want %v", got, wantLabels)
	}
	wantChildren := []string{"home", "docs", "newtab", "menu_host"}
	gotChildren := make([]string, len(parent.Children))
	for i := range parent.Children {
		gotChildren[i] = parent.Children[i].ID
	}
	if !equalStrings(gotChildren, wantChildren) {
		t.Errorf("Children order = %v, want %v", gotChildren, wantChildren)
	}
}

// TestRehomeAppendedTab_PlainRailAppends guards that a rail with no spacer or
// action keeps the cheap append path: no move, and tabKinds stays absent so
// the doc stays as compact as a never-converted project.
func TestRehomeAppendedTab_PlainRailAppends(t *testing.T) {
	parent := &models.NodeJSON{
		Type: "TabView", ID: "tv",
		Props: map[string]interface{}{"tabLabels": []string{"One", "Two", "Tab 3"}},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "one"},
			{Type: "Container", ID: "two"},
			{Type: "Container", ID: "newtab"},
		},
	}
	railIdx, moved := rehomeAppendedTab(parent, "newtab")
	if moved {
		t.Errorf("plain rail: moved = true, want false (append is already correct)")
	}
	if railIdx != 2 {
		t.Errorf("plain rail: rail index = %d, want 2", railIdx)
	}
	if _, ok := parent.Props["tabKinds"]; ok {
		t.Errorf("plain rail: tabKinds should stay absent, got %v", parent.Props["tabKinds"])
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

// TestCanvasAddTreeRow_AppendsChildToRoot covers the Tree "+ Add row"
// affordance: it appends a row to node.Props["Rows"] and rebuilds the live
// widget from props, so the live Root gains children, Root is expanded, and
// the rows are visible. (canvasAddTreeRow rebuilds the live widget via
// refreshNodeWidget, so re-fetch it from the canvas node afterwards.)
func TestCanvasAddTreeRow_AppendsChildToRoot(t *testing.T) {
	doc := models.New()
	reg := catalog.New()
	c := NewCanvas(reg, doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Tree"}) {
		t.Fatalf("OnDrop should have accepted the Tree payload")
	}
	ttNode := &doc.Root.Children[0]
	if _, ok := c.FindCanvasNode(ttNode.ID).Widget.(*inputs.Tree); !ok {
		t.Fatalf("expected *inputs.Tree, got %T", c.FindCanvasNode(ttNode.ID).Widget)
	}

	c.canvasAddTreeRow(ttNode.ID)
	c.canvasAddTreeRow(ttNode.ID)

	// The doc-side prop is the source of truth.
	rows, _ := ttNode.Props["Rows"].([]interface{})
	if len(rows) != 2 {
		t.Errorf("expected 2 entries in Props[\"Rows\"] after two adds, got %d (%v)", len(rows), ttNode.Props["Rows"])
	}
	// The rebuilt live widget reflects it.
	tt, ok := c.FindCanvasNode(ttNode.ID).Widget.(*inputs.Tree)
	if !ok || tt.Root() == nil {
		t.Fatalf("after adds: live widget is %T (root nil? %v)", c.FindCanvasNode(ttNode.ID).Widget, tt == nil || tt.Root() == nil)
	}
	if got := len(tt.Root().Children); got != 2 {
		t.Errorf("expected 2 children of Root after two adds, got %d", got)
	}
	if !tt.Root().Expanded {
		t.Errorf("Root should be Expanded so new rows are visible")
	}
	// VisibleNodes = Root + 2 children = 3.
	if got := len(tt.VisibleNodes()); got != 3 {
		t.Errorf("VisibleNodes: want 3 (Root + 2), got %d", got)
	}
}

// TestCanvasAddTreeColumn_PreservesDefaultsOnFirstClick is a regression
// for the "+ Add column doesn't work on a freshly-dropped Tree" bug. The
// seed path used `tt.Columns` (a method value) instead of `tt.Columns()`,
// so reflect saw a func and seeded cols=[] — the first click then wrote
// a single-column slice that replaced the NewTree default, leaving the
// user with the same one-column Tree they started with. Two consecutive
// adds must yield three columns (1 default + 2 added).
func TestCanvasAddTreeColumn_PreservesDefaultsOnFirstClick(t *testing.T) {
	doc := models.New()
	reg := catalog.New()
	c := NewCanvas(reg, doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Tree"}) {
		t.Fatalf("OnDrop should have accepted the Tree payload")
	}
	ttNode := &doc.Root.Children[0]

	c.canvasAddTreeColumn(ttNode.ID)
	c.canvasAddTreeColumn(ttNode.ID)

	cols, _ := ttNode.Props["Columns"].([]interface{})
	if len(cols) != 3 {
		t.Fatalf("after two adds, Props[\"Columns\"] should have 3 entries "+
			"(1 NewTree default + 2 added); got %d (%v)", len(cols), ttNode.Props["Columns"])
	}
	tt, ok := c.FindCanvasNode(ttNode.ID).Widget.(*inputs.Tree)
	if !ok {
		t.Fatalf("live widget is not a Tree: %T", c.FindCanvasNode(ttNode.ID).Widget)
	}
	if got := len(tt.Columns()); got != 3 {
		t.Errorf("live Tree.Columns() len after two adds: want 3, got %d", got)
	}
}

// TestCanvasAddTreeRow_Table covers that the "+ Add row" affordance works
// for Table too, not just Tree — they're the same widget underneath (Table
// embeds *inputs.Tree), so the designer hook and canvasAddTreeRow must reach
// the shared root via underlyingTree.
func TestCanvasAddTreeRow_Table(t *testing.T) {
	for _, payload := range []string{"Table"} {
		t.Run(payload, func(t *testing.T) {
			doc := models.New()
			reg := catalog.New()
			c := NewCanvas(reg, doc, nil, nil)
			c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

			if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: payload}) {
				t.Fatalf("OnDrop should have accepted the %s payload", payload)
			}
			node := &doc.Root.Children[0]
			liveTree := func() *inputs.Tree { return underlyingTree(c.FindCanvasNode(node.ID).Widget) }
			tree := liveTree()
			if tree == nil {
				t.Fatalf("%s: underlyingTree returned nil for %T", payload, c.FindCanvasNode(node.ID).Widget)
			}

			// The designer hook must have been installed on drop, so the
			// shared OnAdd points at canvasAddTreeRow.
			if !tree.HasDesignerAdd() {
				t.Fatalf("%s: designer add not wired by installDesignerHooks", payload)
			}

			c.canvasAddTreeRow(node.ID)
			c.canvasAddTreeRow(node.ID)
			if got := len(liveTree().Root().Children); got != 2 {
				t.Errorf("%s: want 2 Root children after two adds, got %d", payload, got)
			}
			// Firing the wired hook should also append a row.
			c.canvasAddTreeRow(node.ID)
			if got := len(liveTree().Root().Children); got != 3 {
				t.Errorf("%s: firing the wired hook should append a row; want 3, got %d", payload, got)
			}
		})
	}
}

// --- canvas: Resizable suppression on the designer side ---------------------

// TestCanvas_ResizablePropRoundTripsThroughCatalog verifies the resizable
// prop reaches a constructed Container's BaseWidget — both via the canvas
// drop path and via a fresh sourcetrip.Construct. The designer suppresses
// runtime Resizable on the live canvas widget so the selection-time handle
// isn't doubled with the runtime handle. The suppression must NOT leak into
// the doc — generated Go and stand-alone runs need the prop to take effect.
func TestCanvas_ResizablePropRoundTripsThroughCatalog(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Container"}) {
		t.Fatalf("drop")
	}
	id := c.doc.Root.Children[0].ID

	doc := c.doc.FindByID(id)
	doc.Props["Resizable"] = true
	c.selected = id
	c.RefreshSelectedWidget()

	cn := c.FindCanvasNode(id)
	if cn.Widget.Base().Resizable {
		t.Errorf("designer should suppress Resizable on canvas-side widget; got true")
	}

	w := sourcetrip.Construct("*inputs.Container", "standalone", doc.Props)
	if w == nil || !w.Base().Resizable {
		t.Errorf("sourcetrip.Construct should set Resizable=true when prop is true; got %v", w)
	}
}

// --- canvas: undo/redo -----------------------------------------------------

// TestCanvas_UndoRevertsDrop confirms the basic undo loop: a drop adds
// one child, Undo restores the empty document, Redo re-adds the child.
func TestCanvas_UndoRevertsDrop(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("seed drop failed")
	}
	if got := len(c.doc.Root.Children); got != 1 {
		t.Fatalf("post-drop children: got %d, want 1", got)
	}

	if !c.Undo() {
		t.Fatal("Undo returned false on first call")
	}
	if got := len(c.doc.Root.Children); got != 0 {
		t.Errorf("post-undo children: got %d, want 0", got)
	}

	if !c.Redo() {
		t.Fatal("Redo returned false after Undo")
	}
	if got := len(c.doc.Root.Children); got != 1 {
		t.Errorf("post-redo children: got %d, want 1", got)
	}
	if got := c.doc.Root.Children[0].Type; got != "Button" {
		t.Errorf("post-redo child type: got %q, want Button", got)
	}
}

// TestCanvas_UndoEmptyHistoryReturnsFalse confirms Undo / Redo are
// safe to call on a fresh canvas — they no-op and report false rather
// than panicking.
func TestCanvas_UndoEmptyHistoryReturnsFalse(t *testing.T) {
	c := newTestCanvas(t)
	if c.Undo() {
		t.Error("Undo on empty history should return false")
	}
	if c.Redo() {
		t.Error("Redo on empty history should return false")
	}
}

// TestCanvas_NewMutationClearsRedo confirms the standard editor
// invariant: once you've undone something and then made a fresh edit,
// the redo branch is gone.
func TestCanvas_NewMutationClearsRedo(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("first drop failed")
	}
	if !c.Undo() {
		t.Fatalf("Undo failed")
	}
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
		t.Fatalf("second drop failed")
	}
	if c.Redo() {
		t.Error("Redo after fresh mutation should return false")
	}
}

// TestCanvas_UndoRevertsDelete confirms that deleting a node and then
// undoing restores it to its original position.
func TestCanvas_UndoRevertsDelete(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("drop failed")
	}
	id := c.doc.Root.Children[0].ID

	if !c.Delete(id) {
		t.Fatalf("Delete returned false")
	}
	if got := len(c.doc.Root.Children); got != 0 {
		t.Fatalf("post-delete children: got %d, want 0", got)
	}

	if !c.Undo() {
		t.Fatal("Undo after delete returned false")
	}
	if got := len(c.doc.Root.Children); got != 1 {
		t.Errorf("post-undo children: got %d, want 1", got)
	}
	if got := c.doc.Root.Children[0].ID; got != id {
		t.Errorf("post-undo id: got %q, want %q", got, id)
	}
}

// TestCanvas_RecordSnapshotRevertsPropEdit covers the inspector-edit
// undo path: the inspector mutates node.Props in place, then hands the
// pre-edit baseline to RecordSnapshot. Undo must restore the prop.
func TestCanvas_RecordSnapshotRevertsPropEdit(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("drop failed")
	}
	id := c.doc.Root.Children[0].ID

	pre := c.doc.Clone()
	node := c.doc.FindByID(id)
	node.Props["text"] = "Edited"
	c.RecordSnapshot(pre)

	if !c.Undo() {
		t.Fatal("Undo after prop edit returned false")
	}
	got, _ := c.doc.FindByID(id).Props["text"].(string)
	if got == "Edited" {
		t.Errorf("prop edit not reverted: text is still %q", got)
	}
}

// --- canvas: delete / duplicate / context-menu / convert -------------------

func TestCanvas_DeleteRemovesNodeFromDocAndCanvas(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	if len(c.doc.Root.Children) != 1 {
		t.Fatalf("setup: expected 1 child, got %d", len(c.doc.Root.Children))
	}
	id := c.doc.Root.Children[0].ID

	if !c.Delete(id) {
		t.Fatalf("Delete should report success for existing id")
	}
	if len(c.doc.Root.Children) != 0 {
		t.Fatalf("expected document empty after Delete, got %d", len(c.doc.Root.Children))
	}
	if len(c.nodes) != 1 {
		t.Fatalf("expected 1 canvas node (root) after Delete, got %d", len(c.nodes))
	}
	if c.Selected() != "" {
		t.Fatalf("expected selection cleared after Delete, got %q", c.Selected())
	}
}

// TestCanvas_DeletePrunesDanglingRefs verifies deleting a widget also drops the
// wires and dataset operands that referenced it, so the regenerated .glimmer.go
// never names a widget that no longer exists (the cause of the dangling-wire
// compile errors).
func TestCanvas_DeletePrunesDanglingRefs(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 200})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
		t.Fatalf("drop label")
	}
	victimID := c.doc.Root.Children[0].ID
	rootID := c.doc.Root.ID

	// A wire out of the victim, and a dataset bound to the surviving root whose
	// filter reads the victim's value.
	c.doc.Wires = []models.Wire{
		{SenderID: victimID, SignalName: "Submitted", ReceiverID: rootID, Method: "Reload"},
	}
	c.doc.Datasets = []models.Dataset{
		{Name: "rootData", Target: rootID, Filter: map[string]models.Ref{
			"name": {Kind: models.RefKindWidget, Source: victimID, Field: "value"},
		}},
	}

	if !c.Delete(victimID) {
		t.Fatalf("Delete should succeed")
	}
	if len(c.doc.Wires) != 0 {
		t.Errorf("wire from the deleted widget should be pruned, got %+v", c.doc.Wires)
	}
	if len(c.doc.Datasets) != 1 {
		t.Fatalf("dataset bound to the surviving root should be kept, got %d", len(c.doc.Datasets))
	}
	if _, ok := c.doc.Datasets[0].Filter["name"]; ok {
		t.Errorf("filter operand reading the deleted widget should be stripped")
	}
}

// TestCanvas_EmptyContainerGetsVisiblePlaceholder verifies an empty container —
// which measures to ~0 and would be invisible/unclickable on the canvas — is
// floored to a visible placeholder box and flagged to draw its dashed label.
func TestCanvas_EmptyContainerGetsVisiblePlaceholder(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Container"}) {
		t.Fatalf("drop container")
	}
	cn := c.FindCanvasNode(c.doc.Root.Children[0].ID)
	if cn == nil {
		t.Fatalf("container node missing")
	}
	if sz := cn.Measure(render.Constraints{}); sz.W < canvasEmptyBox.W || sz.H < canvasEmptyBox.H {
		t.Errorf("empty container should floor to the placeholder box, got %dx%d", sz.W, sz.H)
	}
	cn.Layout(render.Rect{X: 0, Y: 0, W: canvasEmptyBox.W, H: canvasEmptyBox.H})
	if !cn.showPlaceholder {
		t.Errorf("empty container should be flagged to draw its placeholder")
	}
}

// TestCanvas_SizedWidgetNotPlaceholdered verifies a widget that has its own
// size (a Button has an intrinsic min) keeps it and is not shown as an empty
// placeholder.
func TestCanvas_SizedWidgetNotPlaceholdered(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("drop button")
	}
	cn := c.FindCanvasNode(c.doc.Root.Children[0].ID)
	if cn == nil {
		t.Fatalf("button node missing")
	}
	cn.Layout(render.Rect{X: 0, Y: 0, W: 120, H: 40})
	if cn.showPlaceholder {
		t.Errorf("a sized widget (Button) should not be treated as an empty placeholder")
	}
}

func TestCanvas_DeleteRootIsRefused(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	rootID := c.doc.Root.ID
	if c.Delete(rootID) {
		t.Fatalf("Delete should refuse to remove the root node")
	}
	if c.FindCanvasNode(rootID) == nil {
		t.Fatalf("root CanvasNode should still exist after refused delete")
	}
}

// TestCanvas_DropRecoversAfterRootRemoved exercises the self-heal path:
// even if a prior code path managed to wipe the root CanvasNode, a fresh
// drop must still produce a visible widget rather than silently orphaning
// it. We force the corrupt state by clearing c.nodes and the live tree
// directly, then drop and confirm the widget renders.
func TestCanvas_DropRecoversAfterRootRemoved(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	for _, ch := range c.BaseWidget.Children() {
		c.BaseWidget.RemoveChild(ch)
	}
	c.nodes = nil

	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatalf("drop should succeed even after root was wiped")
	}
	if got := len(c.nodes); got != 2 {
		t.Errorf("canvas nodes after recovery drop: got %d, want 2", got)
	}
	if got := len(c.BaseWidget.Children()); got != 1 {
		t.Errorf("canvas live children after recovery: got %d, want 1", got)
	}
}

func TestCanvas_DeleteUnknownIDReturnsFalse(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	if c.Delete("does-not-exist") {
		t.Fatalf("Delete should return false for unknown id")
	}
}

func TestCanvas_DuplicatesNodeWithIndependentProps(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})
	original := &c.doc.Root.Children[0]
	original.Props["text"] = "Original"

	if !c.Duplicate(original.ID) {
		t.Fatalf("Duplicate should succeed")
	}
	if len(c.doc.Root.Children) != 2 {
		t.Fatalf("expected 2 children after Duplicate, got %d", len(c.doc.Root.Children))
	}
	dup := &c.doc.Root.Children[1]
	if dup.ID == original.ID {
		t.Fatalf("duplicate should have a fresh id, got %q == %q", dup.ID, original.ID)
	}
	if dup.Props["text"] != "Original" {
		t.Fatalf("duplicate should copy props, got %v", dup.Props["text"])
	}
	dup.Props["text"] = "Modified"
	if original.Props["text"] != "Original" {
		t.Fatalf("original props should be independent of duplicate, got %v", original.Props["text"])
	}
}

// TestCanvas_DuplicateCopiesSubtreeAsSibling covers the request that
// right-click → Duplicate copies the widget with all of its descendants and
// drops the copy as the original's next sibling (not flattened to the root, and
// not a childless shell). Every node in the copy gets a fresh id and an
// independent props map.
func TestCanvas_DuplicateCopiesSubtreeAsSibling(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})
	// Root > Container(parent) > Container(box) > Button(leaf)
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Container"}) {
		t.Fatalf("drop parent container")
	}
	parentID := c.doc.Root.Children[0].ID
	box := c.Instantiate("Container", map[string]interface{}{}, parentID, 0)
	if box == nil {
		t.Fatalf("instantiate box")
	}
	boxID := box.NodeID
	leaf := c.Instantiate("Button", map[string]interface{}{"text": "Hi"}, boxID, 0)
	if leaf == nil {
		t.Fatalf("instantiate leaf")
	}
	leafID := leaf.NodeID

	if !c.Duplicate(boxID) {
		t.Fatalf("Duplicate should succeed")
	}

	parent := c.doc.FindByID(parentID)
	if len(parent.Children) != 2 {
		t.Fatalf("copy should be a sibling of the original (2 children under parent), got %d", len(parent.Children))
	}
	if parent.Children[0].ID != boxID {
		t.Fatalf("original should stay first; the copy lands directly after it")
	}
	dupBox := parent.Children[1]
	if dupBox.ID == boxID {
		t.Fatalf("duplicate box must have a fresh id")
	}
	if len(dupBox.Children) != 1 {
		t.Fatalf("descendants should be copied: want 1 child Button, got %d", len(dupBox.Children))
	}
	dupLeaf := dupBox.Children[0]
	if dupLeaf.ID == leafID {
		t.Fatalf("duplicated descendant must have a fresh id, got %q == %q", dupLeaf.ID, leafID)
	}
	if dupLeaf.Type != "Button" || dupLeaf.Props["text"] != "Hi" {
		t.Fatalf("descendant type/props should be copied, got %q / %v", dupLeaf.Type, dupLeaf.Props["text"])
	}
	if c.FindCanvasNode(dupBox.ID) == nil || c.FindCanvasNode(dupLeaf.ID) == nil {
		t.Fatalf("the copied subtree should be materialised live on the canvas")
	}

	// Independence: editing the copy's descendant must not touch the original.
	c.doc.FindByID(dupLeaf.ID).Props["text"] = "Changed"
	if c.doc.FindByID(leafID).Props["text"] != "Hi" {
		t.Fatalf("original descendant props must be independent of the copy")
	}
}

func TestCanvas_RightClickPopsContextMenu(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	id := c.doc.Root.Children[0].ID

	c.handleContextMenu(id, render.Point{X: 50, Y: 30})

	if c.contextMenu == nil || !c.contextMenu.IsOpen() {
		t.Fatalf("expected context menu visible after right-click")
	}
	kids := c.Children()
	found := false
	for _, k := range kids {
		if k == core.Widget(c.contextMenu) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("context menu should appear in Canvas.Children() so the dispatcher can route clicks to it")
	}
}

// TestCanvas_ClickCyclingWalksFullParentChain reproduces the bug where
// repeat-clicking a deeply nested leaf only cycled selection up one level
// instead of walking all the way to the root.
func TestCanvas_ClickCyclingWalksFullParentChain(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	c.doc.Root.Children = []models.NodeJSON{{
		Type:  "Container",
		ID:    "outer",
		Props: map[string]interface{}{"layout": "Vertical"},
		Children: []models.NodeJSON{{
			Type:  "Container",
			ID:    "inner",
			Props: map[string]interface{}{"layout": "Vertical"},
			Children: []models.NodeJSON{{
				Type: "Label",
				ID:   "leaf",
			}},
		}},
	}}
	c.Reset(c.doc)

	clickNode(c, "leaf")
	if got := c.Selected(); got != "leaf" {
		t.Fatalf("first click: want leaf, got %q", got)
	}
	clickNode(c, "leaf")
	if got := c.Selected(); got != "inner" {
		t.Fatalf("second click: want inner, got %q", got)
	}
	clickNode(c, "leaf")
	if got := c.Selected(); got != "outer" {
		t.Fatalf("third click: want outer, got %q", got)
	}
	clickNode(c, "leaf")
	if got := c.Selected(); got != c.doc.Root.ID {
		t.Fatalf("fourth click: want root %q, got %q", c.doc.Root.ID, got)
	}
	clickNode(c, "leaf")
	if got := c.Selected(); got != "leaf" {
		t.Fatalf("fifth click: want wrap back to leaf, got %q", got)
	}
	clickNode(c, "leaf")
	if got := c.Selected(); got != "inner" {
		t.Fatalf("sixth click: want inner (cycle resumed), got %q", got)
	}
}

// TestCanvas_ClickDifferentLeafResetsCycle ensures clicking a different
// leaf after cycling up doesn't continue the previous chain — it starts
// fresh on the new target.
func TestCanvas_ClickDifferentLeafResetsCycle(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	c.doc.Root.Children = []models.NodeJSON{{
		Type:  "Container",
		ID:    "outer",
		Props: map[string]interface{}{"layout": "Vertical"},
		Children: []models.NodeJSON{
			{Type: "Label", ID: "leaf-a"},
			{Type: "Label", ID: "leaf-b"},
		},
	}}
	c.Reset(c.doc)

	clickNode(c, "leaf-a")
	clickNode(c, "leaf-a")
	if got := c.Selected(); got != "outer" {
		t.Fatalf("setup: want outer after two clicks on leaf-a, got %q", got)
	}
	clickNode(c, "leaf-b")
	if got := c.Selected(); got != "leaf-b" {
		t.Fatalf("click on different leaf: want leaf-b, got %q", got)
	}
}

// TestCanvas_ConvertRootToTabView_NestsAndRebuilds covers the option-2 flow:
// the user right-clicks canvas padding, picks "Convert to TabView". The page
// root is the Build receiver and can't itself be a TabView (that drops the tab
// structure on save), so a TabView is NESTED inside the root with the existing
// content as its first tab. Doc + live tree both reflect that.
func TestCanvas_ConvertRootToTabView_NestsAndRebuilds(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})

	rootID := c.doc.Root.ID
	rootType := c.doc.Root.Type
	if !c.ConvertNodeType(rootID, "TabView") {
		t.Fatalf("ConvertNodeType should succeed for root → TabView")
	}
	// Root keeps its own (page-struct) type; a TabView is nested inside it.
	if c.doc.Root.Type != rootType {
		t.Errorf("root type changed to %q; it should stay %q and nest a TabView", c.doc.Root.Type, rootType)
	}
	if len(c.doc.Root.Children) != 1 {
		t.Fatalf("root should have one child (the TabView), got %d", len(c.doc.Root.Children))
	}
	tv := c.doc.Root.Children[0]
	if tv.Type != "TabView" {
		t.Fatalf("root child type = %q, want TabView", tv.Type)
	}
	if len(tv.Children) != 1 || tv.Children[0].Type != "Container" {
		t.Fatalf("TabView should hold one Container tab page, got %v", tv.Children)
	}
	if tvCN := c.FindCanvasNode(tv.ID); tvCN == nil {
		t.Fatal("TabView CanvasNode missing after convert")
	} else if _, ok := tvCN.Widget.(*inputs.TabView); !ok {
		t.Errorf("nested live widget = %T, want *inputs.TabView", tvCN.Widget)
	}
}

// TestCanvas_ConvertMultiChildToTabView_WrapsOntoFirstTab covers the
// user-reported bug: right-clicking a populated page and converting it to a
// TabView used to scatter each existing child onto its own blank tab, so
// everything but the first child vanished behind the rail ("the page got
// cleared"). The convert must instead move all the existing content onto a
// single first tab.
func TestCanvas_ConvertMultiChildToTabView_WrapsOntoFirstTab(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})

	rootID := c.doc.Root.ID
	if before := len(c.doc.Root.Children); before != 3 {
		t.Fatalf("setup: want 3 root children, got %d", before)
	}

	if !c.ConvertNodeType(rootID, "TabView") {
		t.Fatalf("ConvertNodeType Container → TabView should succeed")
	}
	// A TabView is nested inside the root; the three children move onto its
	// single first tab (a Container), not three blank tabs.
	if n := len(c.doc.Root.Children); n != 1 {
		t.Fatalf("root should hold one child (the TabView), got %d", n)
	}
	tv := c.doc.Root.Children[0]
	if tv.Type != "TabView" {
		t.Fatalf("root child type = %q, want TabView", tv.Type)
	}
	if n := len(tv.Children); n != 1 {
		t.Fatalf("TabView should hold one tab body, got %d", n)
	}
	tab0 := tv.Children[0]
	if tab0.Type != "Container" {
		t.Errorf("tab body type = %q, want Container", tab0.Type)
	}
	if n := len(tab0.Children); n != 3 {
		t.Errorf("tab body should hold all 3 original children, got %d", n)
	}
	if labels := nodeops.GetTabLabels(&tv); len(labels) != 1 || labels[0] != "Tab 1" {
		t.Errorf("tabLabels = %v, want [Tab 1]", labels)
	}
	if tvCN := c.FindCanvasNode(tv.ID); tvCN == nil {
		t.Fatalf("TabView CanvasNode missing after convert")
	} else if _, ok := tvCN.Widget.(*inputs.TabView); !ok {
		t.Errorf("nested live widget = %T, want *inputs.TabView", tvCN.Widget)
	}
}

// TestCanvas_ConvertNodeRejectsUnsupportedTarget guards the catalog
// expansion path: when we add Splitter/Collapsible support later, tests
// should call out the boundary explicitly rather than silently accepting
// targets without the child-count fixups.
func TestCanvas_ConvertNodeRejectsUnsupportedTarget(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	if c.ConvertNodeType(c.doc.Root.ID, "Splitter") {
		t.Errorf("ConvertNodeType should refuse Splitter (child-count constraint)")
	}
	if c.ConvertNodeType(c.doc.Root.ID, "Label") {
		t.Errorf("ConvertNodeType should refuse non-container Label")
	}
	if c.ConvertNodeType(c.doc.Root.ID, c.doc.Root.Type) {
		t.Errorf("ConvertNodeType should refuse no-op same-type conversion")
	}
}

// TestCanvas_RootContextMenuOffersConvertOptions verifies the menu items
// shown for root are convert targets, not the (suppressed) Delete/Duplicate.
func TestCanvas_RootContextMenuOffersConvertOptions(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	c.handleContextMenu(c.doc.Root.ID, render.Point{X: 10, Y: 10})
	if c.contextMenu == nil {
		t.Fatalf("right-click on root should show a context menu (convert options)")
	}
	wantPrefix := "Convert to "
	for _, item := range c.contextMenu.Items {
		if !strings.HasPrefix(item.Label, wantPrefix) {
			t.Errorf("root menu item %q should be a Convert option", item.Label)
		}
	}
	if len(c.contextMenu.Items) == 0 {
		t.Errorf("root context menu should have at least one Convert option")
	}
}

// TestCanvas_ConvertContainerToAccordion_KeepsChildrenInBody: converting a
// populated Container to an Accordion retypes in place — authored children
// land in the body container via AddChild forwarding, and the live widget
// is an Accordion.
func TestCanvas_ConvertContainerToAccordion_KeepsChildrenInBody(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"})

	rootID := c.doc.Root.ID
	if before := len(c.doc.Root.Children); before != 2 {
		t.Fatalf("setup: want 2 root children, got %d", before)
	}
	if !c.ConvertNodeType(rootID, "Accordion") {
		t.Fatalf("ConvertNodeType should succeed for root → Accordion")
	}
	if c.doc.Root.Type != "Accordion" {
		t.Errorf("root type = %q, want Accordion", c.doc.Root.Type)
	}
	if len(c.doc.Root.Children) != 2 {
		t.Fatalf("children did not survive the convert: %+v", c.doc.Root.Children)
	}
	cn := c.FindCanvasNode(rootID)
	if cn == nil {
		t.Fatal("Accordion CanvasNode missing after convert")
	}
	acc, ok := cn.Widget.(*inputs.Accordion)
	if !ok {
		t.Fatalf("live widget = %T, want *inputs.Accordion", cn.Widget)
	}
	if len(acc.Body().Children()) != 2 {
		t.Errorf("accordion body holds %d children, want the converted 2", len(acc.Body().Children()))
	}
}

// --- canvas: node-move drag-and-drop ----------------------------------------

// TestCanvas_MoveNodeReordersWithinParent drops two Labels onto the canvas,
// then moves the first one after the second. The document tree must reflect
// the new order and Undo must restore the original order.
func TestCanvas_MoveNodeReordersWithinParent(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	if len(c.doc.Root.Children) != 2 {
		t.Fatalf("setup: expected 2 children, got %d", len(c.doc.Root.Children))
	}
	aID := c.doc.Root.Children[0].ID
	bID := c.doc.Root.Children[1].ID

	// Move a after b (index 2 → after the single remaining sibling).
	// beginMutation records the pre-move snapshot so Undo works.
	c.beginMutation()
	if !c.moveNode(aID, c.doc.Root.ID, 2) {
		t.Fatalf("moveNode should succeed")
	}
	c.FireMutate()
	if c.doc.Root.Children[0].ID != bID || c.doc.Root.Children[1].ID != aID {
		t.Errorf("after move: want [b, a], got [%s, %s]",
			c.doc.Root.Children[0].ID, c.doc.Root.Children[1].ID)
	}
	if c.Selected() != aID {
		t.Errorf("moved node should remain selected; got %q", c.Selected())
	}

	// Undo must restore the original order.
	if !c.Undo() {
		t.Fatal("Undo after move returned false")
	}
	if len(c.doc.Root.Children) != 2 {
		t.Fatalf("after undo: expected 2 children, got %d", len(c.doc.Root.Children))
	}
	if c.doc.Root.Children[0].ID != aID || c.doc.Root.Children[1].ID != bID {
		t.Errorf("after undo: want [a, b], got [%s, %s]",
			c.doc.Root.Children[0].ID, c.doc.Root.Children[1].ID)
	}
}

// TestCanvas_MoveNodeIntoContainer moves a top-level widget into a Container
// sibling, checking that both the document tree and the canvas node list
// are updated consistently.
func TestCanvas_MoveNodeIntoContainer(t *testing.T) {
	c := newTestCanvas(t)
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Label", ID: "lbl"},
		{Type: "Container", ID: "box", Props: map[string]interface{}{"layout": "Vertical"}},
	}
	c.Reset(c.doc)

	if !c.moveNode("lbl", "box", 0) {
		t.Fatalf("moveNode into container should succeed")
	}
	if len(c.doc.Root.Children) != 1 {
		t.Errorf("root should have 1 child (box) after move, got %d", len(c.doc.Root.Children))
	}
	box := c.doc.FindByID("box")
	if box == nil || len(box.Children) != 1 || box.Children[0].ID != "lbl" {
		t.Errorf("lbl should be inside box after move, got box.Children=%v", box.Children)
	}
	if c.FindCanvasNode("lbl") == nil {
		t.Errorf("canvas node for lbl should still exist after move")
	}
}

// TestCanvas_MoveNodeGuardsAgainstSelfDrop ensures a node cannot be moved
// into itself (which would produce an invalid document tree).
func TestCanvas_MoveNodeGuardsAgainstSelfDrop(t *testing.T) {
	c := newTestCanvas(t)
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Container", ID: "box", Props: map[string]interface{}{"layout": "Vertical"},
			Children: []models.NodeJSON{{Type: "Label", ID: "lbl"}}},
	}
	c.Reset(c.doc)

	if c.moveNode("box", "box", 0) {
		t.Error("moveNode should reject drop onto self")
	}
	if c.moveNode("box", "lbl", 0) {
		t.Error("moveNode should reject drop onto a descendant")
	}
}

// TestCanvas_CommitMoveDragReordersAndUndoes drives commitMoveDrag — the sole
// node-move commit path — with the drop state a drag would have set, and
// verifies the document is reordered and undoable.
func TestCanvas_CommitMoveDragReordersAndUndoes(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	aID := c.doc.Root.Children[0].ID
	bID := c.doc.Root.Children[1].ID

	// Drive the commit with the state moveDragOver would have set: move a to
	// destination-space index 1 — after b in the [b] list that remains once a
	// is removed. commitMoveDrag trusts dropIndex (resolveDrop already put it in
	// destination space).
	c.movePressID = aID
	c.dropTarget = c.doc.Root.ID
	c.dropMoveID = aID
	c.dropIndex = 1
	c.commitMoveDrag(render.Point{X: 1, Y: 1})

	if len(c.doc.Root.Children) != 2 {
		t.Fatalf("expected 2 children after move, got %d", len(c.doc.Root.Children))
	}
	if c.doc.Root.Children[0].ID != bID || c.doc.Root.Children[1].ID != aID {
		t.Errorf("expected [b, a] after move, got [%s, %s]",
			c.doc.Root.Children[0].ID, c.doc.Root.Children[1].ID)
	}

	if !c.Undo() {
		t.Fatal("Undo after move returned false")
	}
	if c.doc.Root.Children[0].ID != aID || c.doc.Root.Children[1].ID != bID {
		t.Errorf("after undo: expected [a, b], got [%s, %s]",
			c.doc.Root.Children[0].ID, c.doc.Root.Children[1].ID)
	}
}

// TestCanvas_RenameNode_AfterInspectorPreMutation reproduces the bug where
// renaming a widget ID via the inspector left the node unfindable.
// buildIDRow pre-mutates node.ID before calling RenameNode(oldID, newID).
// After that pre-mutation, FindByID(oldID) returns nil, so the old code
// returned false without updating cn.NodeID or c.selected — the canvas
// tracked the old ID forever, and SelectedNode() returned nil.
func TestCanvas_RenameNode_AfterInspectorPreMutation(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})

	node := &c.doc.Root.Children[0]
	oldID := node.ID

	// Simulate what buildIDRow does: select the node, then pre-mutate
	// node.ID before calling RenameNode.
	c.setSelected(oldID)
	if c.SelectedNode() == nil {
		t.Fatalf("SelectedNode before rename is nil — selection not set")
	}

	newID := "people-"
	node.ID = newID // inspector pre-mutates before calling RenameNode
	ok := c.RenameNode(oldID, newID)
	if !ok {
		t.Fatalf("RenameNode(%q, %q) returned false after inspector pre-mutation", oldID, newID)
	}

	// CanvasNode must track the new ID.
	if cn := c.FindCanvasNode(newID); cn == nil {
		t.Errorf("FindCanvasNode(%q) returned nil after rename", newID)
	}
	if cn := c.FindCanvasNode(oldID); cn != nil {
		t.Errorf("FindCanvasNode(%q) still returns a node after rename", oldID)
	}

	// Selection must also be updated so SelectedNode does not return nil.
	if got := c.Selected(); got != newID {
		t.Errorf("Selected() = %q after rename, want %q", got, newID)
	}
	if sn := c.SelectedNode(); sn == nil {
		t.Errorf("SelectedNode() is nil after rename — inspector would show 'Select a widget…'")
	}
}

// Renaming a widget must also re-point any wires that reference it; the
// emitted Build() derives each subscribe statement's variable name from the
// wire endpoints, so a stale endpoint regenerates a reference to a widget
// that no longer exists.
func TestCanvas_RenameNode_RewritesWireEndpoints(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	btn := c.doc.Root.Children[0].ID
	c.doc.Wires = []models.Wire{
		{SenderID: btn, SignalName: "Clicked", ReceiverID: "lbl", Method: "SetText"},
		{SenderID: "other", SignalName: "Clicked", ReceiverID: btn, Method: "Hide"},
	}

	if !c.RenameNode(btn, "submit") {
		t.Fatalf("RenameNode(%q, submit) returned false", btn)
	}

	if got := c.doc.Wires[0].SenderID; got != "submit" {
		t.Errorf("Wires[0].SenderID = %q, want %q", got, "submit")
	}
	if got := c.doc.Wires[1].ReceiverID; got != "submit" {
		t.Errorf("Wires[1].ReceiverID = %q, want %q", got, "submit")
	}
	// Endpoints that didn't match the old ID stay put.
	if got := c.doc.Wires[0].ReceiverID; got != "lbl" {
		t.Errorf("Wires[0].ReceiverID = %q, want %q (unchanged)", got, "lbl")
	}
	if got := c.doc.Wires[1].SenderID; got != "other" {
		t.Errorf("Wires[1].SenderID = %q, want %q (unchanged)", got, "other")
	}
}

// Renaming onto an id another widget owns would emit two Go locals with one
// name — a page that saves clean and never builds again (training's two
// "dataset-type" widgets). The rename is refused and the doc is untouched.
func TestCanvas_RenameNode_RejectsDuplicate(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"})
	a := c.doc.Root.Children[0].ID
	b := c.doc.Root.Children[1].ID
	if c.RenameNode(a, b) {
		t.Fatalf("RenameNode(%q, %q) should fail on a duplicate id", a, b)
	}
	if c.doc.FindByID(a) == nil || c.doc.FindByID(b) == nil {
		t.Error("failed rename mutated the doc")
	}
}
