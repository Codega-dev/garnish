package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (inspectorShareFooter *InspectorShareFooter) Build() {
	inspectorShareFooter.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ip_share_list := inputs.NewButton("ip-share-list", "Share this list…")
	catalog.ApplyVariant(ip_share_list, "Button", "Text")
	ip_share_list.SetVisible(false)
	inspectorShareFooter.AddChild(ip_share_list)
	ip_bind_data := inputs.NewButton("ip-bind-data", "Bind to data…")
	catalog.ApplyVariant(ip_bind_data, "Button", "Text")
	ip_bind_data.SetVisible(false)
	inspectorShareFooter.AddChild(ip_bind_data)
}
