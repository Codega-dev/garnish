package pages

import (
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (tabHeaderInspector *TabHeaderInspector) Build() {
	tabHeaderInspector.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	th_empty := inputs.NewLabel("th-empty", "No tab selected.")
	th_empty.SetVisible(false)
	tabHeaderInspector.AddChild(th_empty)
	th_header := inputs.NewLabel("th-header", "")
	tabHeaderInspector.AddChild(th_header)
	th_kind := inputs.NewComboBox("th_kind", []string{"Tab", "Spacer", "Action (menu / settings)"})
	tabHeaderInspector.AddChild(th_kind)
	th_label := inputs.NewTextInput("th_label")
	th_label.SetLabel("Label")
	th_label.SetSize(theme.TextInputSizeSmall)
	tabHeaderInspector.AddChild(th_label)
	ed_tabhdr_icon := inputs.NewComboBox("ed_tabhdr_icon", []string{"(none)"})
	ed_tabhdr_icon.SetComboVariant(inputs.ComboAutocomplete)
	tabHeaderInspector.AddChild(ed_tabhdr_icon)
	ed_tabhdr_badge_host := inputs.NewContainer("ed_tabhdr_badge-host")
	catalog.ApplyVariant(ed_tabhdr_badge_host, "Container", "Plain")
	ed_tabhdr_badge_host.SetVisible(false)
	ed_tabhdr_badge_empty := inputs.NewEmptyState("ed_tabhdr_badge-empty")
	ed_tabhdr_badge_empty.SetTitle("Badge count")
	ed_tabhdr_badge_empty.SetHint("Shown for a tab rail entry.")
	ed_tabhdr_badge_host.AddChild(ed_tabhdr_badge_empty)
	tabHeaderInspector.AddChild(ed_tabhdr_badge_host)
	th_content_hint := inputs.NewLabel("th-content-hint", "")
	th_content_hint.SetVisible(false)
	tabHeaderInspector.AddChild(th_content_hint)
	ip_menu_items := inputs.NewContainer("ip-menu-items")
	catalog.ApplyVariant(ip_menu_items, "Container", "Plain")
	ip_menu_items.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_menu_items.SetVisible(false)
	ip_menu_items_hdr := inputs.NewLabel("ip-menu-items-hdr", "Menu items")
	ip_menu_items_hdr.Typography = theme.UITextStyleTitle
	ip_menu_items.AddChild(ip_menu_items_hdr)
	ip_menu_items_empty := inputs.NewLabel("ip-menu-items-empty", "This action has no menu container. Flip kind back to Action to rebuild it.")
	ip_menu_items_empty.SetVisible(false)
	ip_menu_items.AddChild(ip_menu_items_empty)
	ip_menu_items_rows := inputs.NewContainer("ip-menu-items-rows")
	catalog.ApplyVariant(ip_menu_items_rows, "Container", "Plain")
	ip_menu_items_rows.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_menu_item := inputs.NewContainer("ip-menu-item")
	catalog.ApplyVariant(ip_menu_item, "Container", "Plain")
	ip_menu_item.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_menu_item_text := inputs.NewTextInput("ip-menu-item-text")
	catalog.ApplyVariant(ip_menu_item_text, "TextInput", "Bare")
	ip_menu_item_text.SetSize(theme.TextInputSizeSmall)
	ip_menu_item.AddChild(ip_menu_item_text)
	ip_menu_item_del := inputs.NewButton("ip-menu-item-del", "")
	catalog.ApplyVariant(ip_menu_item_del, "Button", "Icon")
	ip_menu_item_del.SetIconName("delete")
	ip_menu_item_del.SetTooltip("Remove")
	ip_menu_item.AddChild(ip_menu_item_del)
	ip_menu_items_rows.AddChild(ip_menu_item)
	ip_menu_items.AddChild(ip_menu_items_rows)
	ip_menu_items_add := inputs.NewContainer("ip-menu-items-add")
	catalog.ApplyVariant(ip_menu_items_add, "Container", "Plain")
	ip_menu_items_add.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ip_menu_items_add_btn := inputs.NewButton("ip-menu-items-add-btn", "+ Add item")
	catalog.ApplyVariant(ip_menu_items_add_btn, "Button", "Text")
	ip_menu_items_add.AddChild(ip_menu_items_add_btn)
	ip_menu_items.AddChild(ip_menu_items_add)
	ip_menu_items_hint := inputs.NewLabel("ip-menu-items-hint", "Wire each item's click in the Connect tab.")
	ip_menu_items.AddChild(ip_menu_items_hint)
	tabHeaderInspector.AddChild(ip_menu_items)

	// Wires
	ip_menu_items_add_btn.SubscribeClicked(func() { tabHeaderInspector.AddItem() })

	// Data
	tabHeaderInspector.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var TabHeaderInspectorMenuItemsDataset = models.Dataset{
	Name:       "menu_items",
	Target:     "ip-menu-items-rows",
	SourceFunc: &models.FuncSource{Recv: "TabHeaderInspector", Name: "MenuItemsSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "ip-menu-item-text", Column: "text", Field: "Text"},
	},
	ItemWires: []models.ItemWire{
		{Sender: "ip-menu-item-text", Signal: "Changed", Method: "SetItemText", PassKey: true, PassPayload: true},
		{Sender: "ip-menu-item-del", Signal: "Clicked", Method: "RemoveItem", PassKey: true},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (tabHeaderInspector *TabHeaderInspector) bindData() {
	ip_menu_items_rows, _ := core.FindByID(tabHeaderInspector, "ip-menu-items-rows").(*inputs.Container)

	// ip-menu-items-rows ← TabHeaderInspectorMenuItemsDataset
	ip_menu_items_rows.SetSource(tabHeaderInspector.MenuItemsSource(), func() (core.Widget, func(data.Row)) {
		ip_menu_item := inputs.NewContainer("ip-menu-item")
		catalog.ApplyVariant(ip_menu_item, "Container", "Plain")
		ip_menu_item.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		ip_menu_item_text := inputs.NewTextInput("ip-menu-item-text")
		catalog.ApplyVariant(ip_menu_item_text, "TextInput", "Bare")
		ip_menu_item_text.SetSize(theme.TextInputSizeSmall)
		ip_menu_item.AddChild(ip_menu_item_text)
		ip_menu_item_del := inputs.NewButton("ip-menu-item-del", "")
		catalog.ApplyVariant(ip_menu_item_del, "Button", "Icon")
		ip_menu_item_del.SetIconName("delete")
		ip_menu_item_del.SetTooltip("Remove")
		ip_menu_item.AddChild(ip_menu_item_del)
		var rowData data.Row
		ip_menu_item_text.SubscribeChanged(func(v0 string) { tabHeaderInspector.SetItemText(string(rowData.Key), v0) })
		ip_menu_item_del.SubscribeClicked(func() { tabHeaderInspector.RemoveItem(string(rowData.Key)) })
		innerUpdate := func(r data.Row) {
			databinding.SetWidgetField(ip_menu_item_text, "TextInput", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "text")))
		}
		return ip_menu_item, func(r data.Row) { rowData = r; innerUpdate(r) }
	})
}
