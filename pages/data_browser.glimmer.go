// Edit this file visually:
//
//	GARNISH_OPEN=pages/data_browser.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (dataBrowser *DataBrowser) Build() {
	dataBrowser.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	dataBrowser.SetStretch(1, 1)
	data_browser_tabs := inputs.NewTabView("data-browser-tabs")
	data_browser_tabs.SetStretch(1, 1)
	table_browser := NewTableBrowser()
	data_browser_tabs.AddTab("Tables", table_browser)
	saved_views := NewSavedViewsPage()
	data_browser_tabs.AddTab("Views", saved_views)
	groups := NewGroups()
	data_browser_tabs.AddTab("Groups", groups)
	dataBrowser.AddChild(data_browser_tabs)
}
