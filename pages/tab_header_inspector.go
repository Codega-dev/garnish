package pages

import (
	"strconv"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// TabHeaderInspector is the declared inspector body for one rail entry of
// a TabView/SidebarTabs node. Its structure is declared once in Build();
// the selection-specific variability (kind, label, icon, badge, an
// action's menu items) rides renderTabHeaderInspectorBodyCtx's arguments.
// An action's menu-item rows stamp from the declared ip-menu-item template
// through TabHeaderInspectorMenuItemsDataset.
type TabHeaderInspector struct {
	*core.BaseWidget
	menu     *models.NodeJSON
	onChange func()
	// items holds indexes into menu.Children of its Button children.
	items *inputs.SliceSource[int]
}

// NewTabHeaderInspector constructs the declared tab-header inspector body.
func NewTabHeaderInspector() *TabHeaderInspector {
	h := &TabHeaderInspector{BaseWidget: core.NewBaseWidget("tab-header-inspector-content")}
	h.items = &inputs.SliceSource[int]{
		Key: func(i int) inputs.RowKey { return inputs.RowKey(strconv.Itoa(i)) },
		Row: func(i int) inputs.Row {
			text := ""
			if h.menu != nil && i >= 0 && i < len(h.menu.Children) {
				text, _ = h.menu.Children[i].Props["text"].(string)
			}
			return inputs.Row{Key: inputs.RowKey(strconv.Itoa(i)), Record: map[string]any{"text": text}}
		},
	}
	h.Build()
	if cb, ok := core.FindByID(h, "th_kind").(*inputs.ComboBox); ok {
		cb.Trigger().SetSize(theme.TextInputSizeSmall)
		cb.Trigger().SetLabel("Kind")
	}
	if ac, ok := core.FindByID(h, "ed_tabhdr_icon").(*inputs.ComboBox); ok {
		ac.Trigger().SetSize(theme.TextInputSizeSmall)
		ac.Trigger().SetLabel("Icon")
	}
	return h
}

// MenuItemsSource feeds the stamped menu-item rows (TabHeaderInspectorMenuItemsDataset).
func (h *TabHeaderInspector) MenuItemsSource() data.PagedSource[data.Row] {
	return h.items
}

// menuIndex resolves a row key to its index into menu.Children, or -1.
func (h *TabHeaderInspector) menuIndex(key string) int {
	if h.menu == nil {
		return -1
	}
	idx, err := strconv.Atoi(key)
	if err != nil || idx < 0 || idx >= len(h.menu.Children) {
		return -1
	}
	return idx
}

// SetItemText writes text onto the menu Button at row key.
func (h *TabHeaderInspector) SetItemText(key string, text string) {
	idx := h.menuIndex(key)
	if idx < 0 {
		return
	}
	btn := &h.menu.Children[idx]
	// Stamping seeds the row's input through SetText, which publishes
	// Changed: an unchanged value is not an edit.
	if cur, _ := btn.Props["text"].(string); cur == text {
		return
	}
	if btn.Props == nil {
		btn.Props = map[string]interface{}{}
	}
	btn.Props["text"] = text
	if h.onChange != nil {
		h.onChange()
	}
}

// RemoveItem deletes the menu Button at row key.
func (h *TabHeaderInspector) RemoveItem(key string) {
	idx := h.menuIndex(key)
	if idx < 0 {
		return
	}
	removeMenuItem(h.menu, idx)
	h.reloadItems()
	if h.onChange != nil {
		h.onChange()
	}
}

// AddItem appends a fresh menu Button.
func (h *TabHeaderInspector) AddItem() {
	if h.menu == nil {
		return
	}
	appendMenuItem(h.menu)
	h.reloadItems()
	if h.onChange != nil {
		h.onChange()
	}
}

// setMenu points the stamped rows at menu's Button children.
func (h *TabHeaderInspector) setMenu(menu *models.NodeJSON, onChange func()) {
	h.menu = menu
	h.onChange = onChange
	h.reloadItems()
}

// reloadItems re-reads the Button children's indexes and restamps the rows.
func (h *TabHeaderInspector) reloadItems() {
	var idxs []int
	if h.menu != nil {
		for i := range h.menu.Children {
			if h.menu.Children[i].Type == "Button" {
				idxs = append(idxs, i)
			}
		}
	}
	h.items.Items = idxs
	h.items.Reload()
}
