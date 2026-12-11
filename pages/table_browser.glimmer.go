// Edit this file visually:
//
//	GARNISH_OPEN=pages/table_browser.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (tableBrowser *TableBrowser) Build() {
	tableBrowser.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	tableBrowser.SetStretch(1, 1)
	table_browser_alert := inputs.NewNotificationList("table-browser-alert")
	catalog.ApplyVariant(table_browser_alert, "NotificationList", "Stack")
	table_browser_alert.MaxVisible = 1
	table_browser_alert.Open = false
	tableBrowser.AddChild(table_browser_alert)
	table_browser_toolbar := core.NewBaseWidget("table-browser-toolbar")
	table_browser_toolbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	table_browser_fragment := inputs.NewComboBox("table-browser-fragment", []string{})
	table_browser_fragment.SetLabel("Schema")
	table_browser_fragment.SetStretch(1, 0)
	table_browser_toolbar.AddChild(table_browser_fragment)
	table_browser_table := inputs.NewComboBox("table-browser-table", []string{})
	table_browser_table.SetLabel("Table")
	table_browser_table.SetStretch(1, 0)
	table_browser_toolbar.AddChild(table_browser_table)
	table_browser_refresh := inputs.NewButton("table-browser-refresh", "")
	catalog.ApplyVariant(table_browser_refresh, "Button", "Icon")
	table_browser_refresh.SetIconName("refresh")
	table_browser_refresh.SetTooltip("Refresh")
	table_browser_toolbar.AddChild(table_browser_refresh)
	tableBrowser.AddChild(table_browser_toolbar)
	table_browser_tree := inputs.NewTree("table-browser-tree")
	table_browser_tree.SetVisible(false)
	table_browser_tree.SuppressHierarchy = true
	table_browser_tree.StickyHeader = true
	table_browser_tree.FlatHeader = true
	table_browser_tree.ShowSort = true
	table_browser_tree.ShowFilter = true
	table_browser_tree.ReorderableColumns = true
	table_browser_tree.SetStretch(1, 1)
	tableBrowser.AddChild(table_browser_tree)

	// Wires
	table_browser_fragment.SubscribeChanged(func(v inputs.ComboChangeEvent) { tableBrowser.chooseFragment(v.Value) })
	table_browser_table.SubscribeChanged(func(v inputs.ComboChangeEvent) { tableBrowser.chooseTable(v.Value) })
	table_browser_refresh.SubscribeClicked(func() { tableBrowser.refresh() })
}
