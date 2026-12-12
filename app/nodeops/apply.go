package nodeops

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

// ApplyTabsInOrder is the one rebuild of a tab rail from its node, shared by
// the designer canvas and the headless preview (cards.Materialize). It rebuilds
// tc's tab rail from node by walking the kinds slice. Each non-spacer kind
// consumes exactly one entry from node.Children: a "tab" kind consumes the
// destination Container; an "action" kind consumes the menu Container that
// hosts the action's menu items (Button children of that Container). Spacers
// consume nothing.
//
// At designer time resolveAction is nil so action clicks do nothing on the
// canvas — gowrite emits the runtime NewMenu + Show wiring from each action's
// menu Container into the saved Build() body, and goread parses it back into
// the same Container-with-Button-children shape.
func ApplyTabsInOrder(tc TabContainer, node *models.NodeJSON, contentByID map[string]core.Widget, resolveAction func(name string) func()) {
	labels := GetTabLabels(node)
	icons := GetTabIcons(node)
	badges := GetTabBadges(node)
	kinds := GetTabKinds(node)
	actions := GetTabActions(node)
	childIdx := 0
	railLen := len(kinds)
	// Each non-spacer kind owns one Children entry, so the rail must be
	// at least as long as len(Children) + the spacer slots already in
	// kinds.
	if rl := len(node.Children); rl+SpacerCount(kinds) > railLen {
		railLen = rl + SpacerCount(kinds)
	}
	if railLen < len(labels) {
		railLen = len(labels)
	}
	for railIdx := 0; railIdx < railLen; railIdx++ {
		kind := TabKindTab
		if railIdx < len(kinds) {
			kind = kinds[railIdx]
		}
		label := ""
		if railIdx < len(labels) {
			label = labels[railIdx]
		}
		switch kind {
		case TabKindSpacer:
			tc.AddSpacer()
		case TabKindAction:
			// An action's child in node.Children (when present) is the
			// menu host Container — its Button children become menu
			// items. AddMenuAction builds the runtime Menu and wires the
			// click. When there is no child (legacy doc) the action
			// falls back to AddActionTab + optional handler-name lookup.
			var menuItems []menus.MenuItem
			hasMenuChild := false
			if childIdx < len(node.Children) {
				menuItems = menuItemsFromChild(node.Children[childIdx])
				hasMenuChild = true
				childIdx++
			}
			if hasMenuChild {
				tc.AddMenuAction(label, menuItems)
			} else {
				handlerName := ""
				if railIdx < len(actions) {
					handlerName = actions[railIdx]
				}
				var fn func()
				if resolveAction != nil && handlerName != "" {
					fn = resolveAction(handlerName)
				}
				tc.AddActionTab(label, fn)
			}
		default: // TabKindTab
			if childIdx < len(node.Children) {
				childID := node.Children[childIdx].ID
				if w, ok := contentByID[childID]; ok && w != nil {
					tc.AddTab(label, w)
				}
				childIdx++
			}
		}
		if railIdx < len(icons) && icons[railIdx] != "" {
			tc.SetTabIconByName(railIdx, icons[railIdx])
		}
		if kind == TabKindTab && railIdx < len(badges) && badges[railIdx] > 0 {
			tc.SetTabBadgeCount(railIdx, badges[railIdx])
		}
	}
}

// ApplyStepsInOrder is the one rebuild of a stepper from its node, shared by
// the designer canvas and the headless preview (cards.Materialize). It rebuilds
// a Stepper's steps from its node's children in document order, one AddStep per
// child with the child's authored label. The Stepper analog of ApplyTabsInOrder
// — simpler, since there are no spacer / action rail entries to interleave.
func ApplyStepsInOrder(sc StepContainer, node *models.NodeJSON, contentByID map[string]core.Widget) {
	for i := range node.Children {
		child := node.Children[i]
		w := contentByID[child.ID]
		if w == nil {
			continue
		}
		sc.AddStep(StepLabelOf(child), w)
		// Pin the authored key on the step just appended. Both rebuild paths
		// hand this a fresh stepper, so the new step is the last one.
		if key := stepKeyOf(child); key != "" {
			if st, ok := sc.(*inputs.Stepper); ok {
				st.SetStepKey(st.Count()-1, key)
			}
		}
	}
}

// StepLabelOf returns the label authored on a step's child node, or "" when
// unset. The label rides on the child (Props["stepLabel"]), not a parent array.
func StepLabelOf(child models.NodeJSON) string {
	s, _ := child.Props["stepLabel"].(string)
	return s
}

// stepKeyOf returns the workflow key authored on a step's child node, or ""
// when unset. Like the label, the key rides on the child (Props["stepKey"]) —
// a step bound to a workflow state carries that state's id, so the live rail
// can navigate and sync by key rather than by position.
func stepKeyOf(child models.NodeJSON) string {
	s, _ := child.Props["stepKey"].(string)
	return s
}

// menuItemsFromChild extracts menu items from an action's menu host Container
// by walking its direct Button children. Each Button's "text" prop (the same
// key sourcetrip writes for Button.Label) becomes the MenuItem.Label. OnClick
// is left nil — at gowrite emit time the per-item OnClick comes from the
// Connect-wired SubscribeClicked target on the Button NodeJSON; the live
// designer doesn't need a working callback because action clicks are no-ops on
// the canvas.
//
// Non-Button children are ignored so a user who drops other widgets into the
// menu Container gets a partial menu rather than a broken one.
func menuItemsFromChild(child models.NodeJSON) []menus.MenuItem {
	if child.Type != "Container" {
		return nil
	}
	items := make([]menus.MenuItem, 0, len(child.Children))
	for i := range child.Children {
		btn := child.Children[i]
		if btn.Type != "Button" {
			continue
		}
		label, _ := btn.Props["text"].(string)
		items = append(items, menus.MenuItem{Label: label})
	}
	return items
}
