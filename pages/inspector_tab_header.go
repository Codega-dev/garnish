package pages

import (
	"fmt"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// tabKindOptions are the human-facing values the Kind dropdown exposes,
// in the order they appear. The internal token names live in
// nodeops.TabKindTab / TabKindSpacer / TabKindAction.
var tabKindOptions = []string{"Tab", "Spacer", "Action (menu / settings)"}

// tabKindFromLabel maps a Kind dropdown label back to its nodeops.TabKind*
// token. Falls back to TabKindTab for unrecognised inputs so a stray edit
// can't put a node into an invalid state.
func tabKindFromLabel(label string) string {
	switch label {
	case "Spacer":
		return nodeops.TabKindSpacer
	case "Action (menu / settings)":
		return nodeops.TabKindAction
	}
	return nodeops.TabKindTab
}

// tabKindToLabel is the inverse — used to prefill the dropdown.
func tabKindToLabel(kind string) string {
	switch kind {
	case nodeops.TabKindSpacer:
		return "Spacer"
	case nodeops.TabKindAction:
		return "Action (menu / settings)"
	}
	return "Tab"
}

// RenderTabHeaderInspectorBody renders the focused inspector for a single
// rail entry on a TabView/SidebarTabs node, addressed by parent + rail
// index. The fields shown are derived from the parent's tabKinds /
// tabLabels / tabIcons / tabActions slices, not from the content widget
// (if any) — so the inspector field list is identical whether the entry
// is backed by a Container, a project widget, a spacer, or an action.
//
// Edits write straight back into parent.Props and call onChange — which
// in the designer wiring re-runs RefreshSelectedWidget, rebuilding the
// live TabView via ApplyTabsInOrder so spacers and actions appear in the
// right rail position immediately.
//
// clickFuncs is the same project-scanned function-name list used by
// Button's OnClick picker; kept on the signature so a future inline
// handler picker can plug in. onSelectNode is the canvas selection
// hand-off — invoking it with a node ID switches selection so the
// Connect tab refreshes against that node's signals. Used by the menu-
// items editor: clicking a row's "Wire" affordance calls
// onSelectNode(itemButtonID) to surface the Button's Clicked signal in
// Connect.
func RenderTabHeaderInspectorBody(parent *models.NodeJSON, idx int, liveParent core.Widget, onChange func(), clickFuncs []string, onSelectNode func(id string)) core.Widget {
	return renderTabHeaderInspectorBodyCtx(nil, nil, parent, idx, liveParent, onChange, clickFuncs, onSelectNode)
}

// renderTabHeaderInspectorBodyCtx is RenderTabHeaderInspectorBody with the
// document and schema resolver the Badge count row needs to bind inside a
// record scope (a nil doc renders the static badge row only). The designer
// wiring passes both.
func renderTabHeaderInspectorBodyCtx(doc *models.Document, columnsFor func(table string) []schemaColumn, parent *models.NodeJSON, idx int, liveParent core.Widget, onChange func(), clickFuncs []string, onSelectNode func(id string)) core.Widget {
	wrap := core.NewBaseWidget("tab-header-inspector-content")
	wrap.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1.5)))
	if parent == nil || idx < 0 {
		wrap.AddChild(inputs.NewLabel("th-empty", "No tab selected."))
		return wrap
	}

	wrap.AddChild(inputs.NewLabel("th-header", fmt.Sprintf("%s — tab %d", parent.Type, idx)))

	railLen := tabRailLength(parent, idx)
	nodeops.EnsureTabKindsLen(parent, railLen)
	nodeops.EnsureTabActionsLen(parent, railLen)

	currentKind := nodeops.TabKindTab
	if kinds := nodeops.GetTabKinds(parent); idx < len(kinds) {
		currentKind = kinds[idx]
	}

	// --- Kind dropdown -----------------------------------------------------
	tc, _ := liveParent.(nodeops.TabContainer)
	kindCB := labelledComboBox("th_kind", tabKindOptions, "Kind")
	for i, label := range tabKindOptions {
		if label == tabKindToLabel(currentKind) {
			kindCB.SetSelected(i, true)
			break
		}
	}
	kindCB.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		newKind := tabKindFromLabel(ev.Value)
		applyTabKindChangeDoc(doc, parent, idx, newKind, tc)
		if onChange != nil {
			onChange()
		}
	})
	wrap.AddChild(kindCB)

	// --- Label (Tab + Action) ---------------------------------------------
	if currentKind != nodeops.TabKindSpacer {
		wrap.AddChild(buildTabHeaderLabelRow(parent, idx, tc, onChange))
		wrap.AddChild(buildTabIconRow(parent, idx, tc, onChange))
	}
	// --- Badge count (Tab only) -------------------------------------------
	if currentKind == nodeops.TabKindTab {
		wrap.AddChild(buildTabBadgeRowCtx(doc, columnsFor, parent, idx, tc, onChange))
	}

	// All signal binding lives in the Connect tab (per project convention) —
	// the per-item Clicked signals of an action tab's menu show up there as
	// child Button nodes, and the user wires them like any other Button.
	// The inspector intentionally has no OnClick row so the workflow stays
	// in one place.
	_ = clickFuncs

	// --- Footer hint about the content / menu (Tab + Action) ---------------
	if currentKind == nodeops.TabKindTab {
		if hint := tabContentHint(parent, idx); hint != "" {
			wrap.AddChild(inputs.NewLabel("th-content-hint", hint))
		}
	}
	if currentKind == nodeops.TabKindAction {
		// onSelectNode stays on the signature for forward compatibility
		// (a future "open item on canvas" affordance can use it) but the
		// items editor no longer routes selections — wiring lives in
		// Connect, where SignalConnector fans out per-item signals.
		_ = onSelectNode
		wrap.AddChild(buildMenuItemsSection(parent, idx, onChange))
	}
	return wrap
}

// buildMenuItemsSection renders the menu-items editor for an action
// rail entry: a row per Button child of the action's menu Container
// (inline rename + delete) and a "+ Add item" footer. The editor is
// pure structural editing — per-item click wiring is reached in the
// Connect tab, where SignalConnector fans out each menu Button as its
// own source. The menu Container itself is the action's child in
// parent.Children; applyTabKindChange inserts an empty one on the
// spacer/tab → action flip so this editor is always usable.
func buildMenuItemsSection(parent *models.NodeJSON, railIdx int, onChange func()) core.Widget {
	box := plainBox("ip-menu-items")
	box.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	// MUI TextStyle H3 — "Menu items" reads as a real subsection
	// title above the rows rather than a small caption like the other
	// inspector field labels.
	hdr := inputs.NewLabel("ip-menu-items-hdr", "Menu items")
	hdr.Typography = theme.UITextStyleTitle
	box.AddChild(hdr)

	menu := actionMenuContainer(parent, railIdx)
	if menu == nil {
		box.AddChild(inputs.NewLabel("ip-menu-items-empty",
			"This action has no menu container. Flip kind back to Action to rebuild it."))
		return box
	}

	for i := range menu.Children {
		if menu.Children[i].Type != "Button" {
			continue
		}
		box.AddChild(buildMenuItemRow(menu, i, onChange))
	}

	addRow := plainBox(fmt.Sprintf("ip-menu-items-add-%d", railIdx))
	addRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	addBtn := inputs.NewButton("ip-menu-items-add-btn", "+ Add item")
	addBtn.SetVariant(theme.ButtonText)
	addBtn.SubscribeClicked(func() {
		appendMenuItem(menu)
		if onChange != nil {
			onChange()
		}
	})
	addRow.AddChild(addBtn)
	box.AddChild(addRow)

	box.AddChild(inputs.NewLabel("ip-menu-items-hint",
		"Wire each item's click in the Connect tab."))
	return box
}

// buildMenuItemRow renders one editable row in the menu-items editor:
// a TextInput bound to the item's Label, plus a delete (✕) button that
// removes the Button child from the menu Container. Wiring the click
// happens in the Connect tab — when the action tab is selected,
// SignalConnector fans out each menu Button as its own source row, so
// the inspector stays pure structural editing.
func buildMenuItemRow(menu *models.NodeJSON, itemIdx int, onChange func()) core.Widget {
	row := plainBox(fmt.Sprintf("ip-menu-item-%d", itemIdx))
	row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))

	btn := &menu.Children[itemIdx]
	currentText, _ := btn.Props["text"].(string)

	ti := inspectorTextInput(fmt.Sprintf("ip-menu-item-text-%d", itemIdx))
	ti.SetText(currentText)
	ti.SubscribeChanged(func(v string) {
		if btn.Props == nil {
			btn.Props = map[string]interface{}{}
		}
		btn.Props["text"] = v
		if onChange != nil {
			onChange()
		}
	})
	row.AddChild(ti)

	// A Button (ButtonIcon variant) with the standard delete glyph — matches every other
	// "remove a row" affordance the designer ships (tree row ✕,
	// canvas-tab context menu) rather than a raw text Button with a ✕
	// label.
	delBtn := inputs.NewButton(fmt.Sprintf("ip-menu-item-del-%d", itemIdx), "")
	delBtn.SetVariant(theme.ButtonIcon)
	delBtn.SetStartIcon(theme.IconDelete)
	delBtn.SubscribeClicked(func() {
		removeMenuItem(menu, itemIdx)
		if onChange != nil {
			onChange()
		}
	})
	row.AddChild(delBtn)

	return row
}

// actionMenuContainer returns the menu Container child that backs the
// action at railIdx of parent (a TabView/SidebarTabs node), or nil when
// no such container exists (legacy doc shape with a callback-only
// action). Mirrors the canvas's nonSpacerIndexAt logic so the
// inspector and the renderer agree on which Children entry belongs to
// the rail entry.
func actionMenuContainer(parent *models.NodeJSON, railIdx int) *models.NodeJSON {
	kinds := nodeops.GetTabKinds(parent)
	if railIdx >= len(kinds) || kinds[railIdx] != nodeops.TabKindAction {
		// kinds may be shorter than railIdx for a legacy doc — fall
		// through to direct lookup so the editor still finds a menu
		// container created by the inspector kind flip.
	}
	childIdx := countNonSpacerBefore(kinds, railIdx)
	if childIdx < 0 || childIdx >= len(parent.Children) {
		return nil
	}
	c := &parent.Children[childIdx]
	if c.Type != "Container" {
		return nil
	}
	return c
}

// appendMenuItem adds a fresh Button NodeJSON to menu.Children with a
// default text "Item N" and a unique ID derived from the container's
// own ID — same shape goread synthesises for a parsed
// []menus.MenuItem{...} entry, so the round-trip stays stable.
func appendMenuItem(menu *models.NodeJSON) {
	n := len(menu.Children) + 1
	btn := models.NodeJSON{
		Type: "Button",
		ID:   fmt.Sprintf("%s_item_%d", menu.ID, n),
		Props: map[string]interface{}{
			"text": fmt.Sprintf("Item %d", n),
		},
	}
	menu.Children = append(menu.Children, btn)
}

// removeMenuItem deletes menu.Children[itemIdx]. No-op when itemIdx is
// out of range.
func removeMenuItem(menu *models.NodeJSON, itemIdx int) {
	if itemIdx < 0 || itemIdx >= len(menu.Children) {
		return
	}
	menu.Children = append(menu.Children[:itemIdx], menu.Children[itemIdx+1:]...)
}

// tabRailLength returns the larger of (current kinds length, current
// labels length, ensured-idx+1) so EnsureTabKindsLen grows enough to cover
// the entry the user just clicked on, even if the doc was loaded from a
// legacy save with no tabKinds prop.
func tabRailLength(parent *models.NodeJSON, idx int) int {
	railLen := idx + 1
	if n := len(nodeops.GetTabKinds(parent)); n > railLen {
		railLen = n
	}
	if n := len(nodeops.GetTabLabels(parent)); n > railLen {
		railLen = n
	}
	// Every existing destination + every existing non-tab kind needs a slot.
	if n := len(parent.Children); n > railLen {
		railLen = n
	}
	return railLen
}

// buildTabHeaderLabelRow renders the per-entry label editor — sharing the
// tabLabels prop with the inline buildTabHeaderSection used by the regular
// inspector, so saved files round-trip through the same key.
func buildTabHeaderLabelRow(parent *models.NodeJSON, idx int, tc nodeops.TabContainer, onChange func()) core.Widget {
	labels := tabLabelStrings(parent)
	ti := labelledTextInput("th_label", "Label")
	if idx < len(labels) {
		ti.SetText(labels[idx])
	}
	ti.SubscribeChanged(func(v string) {
		cur := tabLabelStrings(parent)
		for len(cur) <= idx {
			cur = append(cur, "")
		}
		cur[idx] = v
		parent.Props["tabLabels"] = toIfaceStrings(cur)
		if tc != nil && !tc.IsSpacer(idx) {
			tc.SetTabLabel(idx, v)
		}
		if onChange != nil {
			onChange()
		}
	})
	return ti
}

// applyTabKindChange writes the new kind into parent.Props["tabKinds"][idx]
// and synchronises parent.Children so each non-spacer rail entry owns
// exactly one Children entry: tab → Container (page content), action →
// Container (menu host with Button members), spacer → no child. Flipping
// kinds removes/inserts the right type of child at the corresponding
// non-spacer index.
//
// The live widget rebuild is left to refreshNodeWidget — called by the
// designer onChange path — so the canvas reflects the change in one
// repaint without flickering through an interim state here.
func applyTabKindChange(parent *models.NodeJSON, idx int, newKind string, tc nodeops.TabContainer) {
	applyTabKindChangeDoc(nil, parent, idx, newKind, tc)
}

// applyTabKindChangeDoc is applyTabKindChange with the document, so a tab
// leaving kind "tab" also drops its badge count and its TabBadgeCount
// binding (a spacer/action has no badge).
func applyTabKindChangeDoc(doc *models.Document, parent *models.NodeJSON, idx int, newKind string, tc nodeops.TabContainer) {
	existing := nodeops.GetTabKinds(parent)
	oldKind := nodeops.TabKindTab
	if idx < len(existing) {
		oldKind = existing[idx]
	}
	if oldKind == newKind {
		return
	}
	railLen := tabRailLength(parent, idx)
	kinds := nodeops.EnsureTabKindsLen(parent, railLen)
	// Compute the Children-index against the *pre*-flip kinds so a flip
	// to spacer still locates the old child. countNonSpacerBefore looks
	// only at slots [0, idx), so the kind at idx (about to change) is
	// not consulted.
	childIdx := countNonSpacerBefore(kinds, idx)

	kinds[idx] = newKind
	parent.Props["tabKinds"] = kinds

	if oldKind == nodeops.TabKindTab && newKind != nodeops.TabKindTab {
		setTabBadgeCount(parent, idx, 0)
		nodeops.DropTabBadgeBindingAt(doc, parent.ID, idx)
	}

	oldNonSpacer := oldKind != nodeops.TabKindSpacer
	newNonSpacer := newKind != nodeops.TabKindSpacer
	switch {
	case oldNonSpacer && !newNonSpacer:
		// e.g. tab → spacer / action → spacer: child is orphaned.
		if childIdx < len(parent.Children) {
			parent.Children = append(parent.Children[:childIdx], parent.Children[childIdx+1:]...)
		}
	case !oldNonSpacer && newNonSpacer:
		// spacer → tab / spacer → action: insert a fresh Container.
		fresh := freshChildContainerFor(parent, newKind)
		insertChild(parent, childIdx, fresh)
	case oldNonSpacer && newNonSpacer && oldKind != newKind:
		// tab ↔ action: swap the existing Container for a fresh one of
		// the matching role so the user starts from an empty menu (or
		// empty content page) — keeping the old payload would render the
		// destination's contents as a menu (or vice versa), which is
		// always wrong.
		if childIdx < len(parent.Children) {
			parent.Children[childIdx] = freshChildContainerFor(parent, newKind)
		}
	}
	// Trim trailing default kinds so a doc that never had non-tab entries
	// doesn't suddenly carry a long tabKinds prop on save.
	parent.Props["tabKinds"] = trimTrailingDefaultKinds(parent)
	if k, _ := parent.Props["tabKinds"].([]string); len(k) == 0 {
		delete(parent.Props, "tabKinds")
	}
}

// nonSpacerIndexAt returns the position of railIdx among the non-spacer
// entries of kinds — i.e. the index into parent.Children that the rail
// entry at railIdx owns. Returns -1 when railIdx is a spacer or out of
// range.
func nonSpacerIndexAt(kinds []string, railIdx int) int {
	if railIdx < 0 || railIdx >= len(kinds) {
		return -1
	}
	if kinds[railIdx] == nodeops.TabKindSpacer {
		return -1
	}
	return countNonSpacerBefore(kinds, railIdx)
}

// railIndexForChild maps a parent.Children position (childIdx — the
// ordinal among content/menu children, which is what a scan of
// parent.Children yields) to the rail index that owns it, skipping the
// spacer slots that occupy a rail position but no child. It is the
// inverse of countNonSpacerBefore: countNonSpacerBefore(kinds,
// railIndexForChild(kinds, childIdx)) == childIdx.
//
// A childIdx past the recorded kinds is a trailing default "tab" (the
// designer's "+" appends a destination without extending tabKinds), so
// its rail index is childIdx offset by however many spacers the rail
// carries. Without this conversion, callers that index the rail by child
// position land on the wrong entry — a spacer or action — as soon as the
// rail carries anything but plain tabs.
func railIndexForChild(kinds []string, childIdx int) int {
	seen := 0
	for rail := 0; rail < len(kinds); rail++ {
		if kinds[rail] == nodeops.TabKindSpacer {
			continue
		}
		if seen == childIdx {
			return rail
		}
		seen++
	}
	spacers := 0
	for _, k := range kinds {
		if k == nodeops.TabKindSpacer {
			spacers++
		}
	}
	return childIdx + spacers
}

// countNonSpacerBefore returns the number of non-spacer kinds in kinds at
// positions [0, railIdx). Unlike nonSpacerIndexAt it doesn't inspect the
// kind at railIdx itself — handy when the caller is about to flip that
// slot's kind and needs the index against the *current* layout.
func countNonSpacerBefore(kinds []string, railIdx int) int {
	if railIdx < 0 {
		return 0
	}
	if railIdx > len(kinds) {
		railIdx = len(kinds)
	}
	n := 0
	for i := 0; i < railIdx; i++ {
		if kinds[i] != nodeops.TabKindSpacer {
			n++
		}
	}
	return n
}

// insertChild splices a NodeJSON into parent.Children at idx (or appends
// when idx is out of range). Defensive against the empty-Children edge.
func insertChild(parent *models.NodeJSON, idx int, fresh models.NodeJSON) {
	if idx < 0 || idx > len(parent.Children) {
		parent.Children = append(parent.Children, fresh)
		return
	}
	parent.Children = append(parent.Children[:idx], append([]models.NodeJSON{fresh}, parent.Children[idx:]...)...)
}

// freshChildContainerFor returns a default Container NodeJSON appropriate
// for the rail kind. Both tab and action use the same Container shape —
// at gowrite time gowrite reads the parent's tabKinds to decide whether
// to emit the child as a tab page or as a menu Container that drives a
// NewMenu+Show pair. The Container's vertical layout matches what the
// designer's "+" affordance for menu items would create.
func freshChildContainerFor(parent *models.NodeJSON, kind string) models.NodeJSON {
	return models.NodeJSON{
		Type: "Container",
		ID:   freshContainerID(parent),
		Props: map[string]interface{}{
			"layout": "vertical",
		},
	}
}

// trimTrailingDefaultKinds returns a copy of parent.Props["tabKinds"] with
// trailing TabKindTab entries dropped — those are the implicit default,
// so storing them is redundant. The result is empty when the entire kinds
// slice was the default (callers can then delete the prop). When an
// action / spacer sits in the slice, every preceding TabKindTab stays so
// the index positions line up with tabLabels / tabIcons / tabActions.
func trimTrailingDefaultKinds(parent *models.NodeJSON) []string {
	kinds := nodeops.GetTabKinds(parent)
	for len(kinds) > 0 && kinds[len(kinds)-1] == nodeops.TabKindTab {
		kinds = kinds[:len(kinds)-1]
	}
	return kinds
}

// freshContainerID picks an ID for a new Container content node that
// won't collide with any existing descendant of parent. Format mirrors
// instantiate's "Container1"/"Container2" sequence so a tab created here
// looks the same as one dropped from the palette.
func freshContainerID(parent *models.NodeJSON) string {
	taken := map[string]bool{}
	for i := range parent.Children {
		taken[parent.Children[i].ID] = true
	}
	for n := 1; ; n++ {
		candidate := fmt.Sprintf("Container%d", n)
		if !taken[candidate] {
			return candidate
		}
	}
}

// tabContentHint summarises the content node that backs the tab at idx,
// so the user knows where to click on the canvas to edit it. Returns ""
// when there's no content node yet.
func tabContentHint(parent *models.NodeJSON, idx int) string {
	kinds := nodeops.GetTabKinds(parent)
	childIdx := nonSpacerIndexAt(kinds, idx)
	// Legacy docs may not carry tabKinds yet — kinds is empty / shorter
	// than idx — but Children still holds the tab's content at the rail
	// position. Fall back to railIdx when kinds is absent so the hint
	// renders for unconverted projects.
	if childIdx < 0 {
		childIdx = idx
	}
	if childIdx < 0 || childIdx >= len(parent.Children) {
		return ""
	}
	child := parent.Children[childIdx]
	return fmt.Sprintf("Content: %s (%s) — click inside the tab to edit.", child.Type, child.ID)
}

// Compile-time sanity: TabContainer is implemented by both TabView and
// SidebarTabs (via embedding). The conversion never panics for those, so
// the type-assertion form `liveParent.(TabContainer)` matches what
// canvas_hooks.go uses.
var (
	_ nodeops.TabContainer = (*inputs.TabView)(nil)
)
