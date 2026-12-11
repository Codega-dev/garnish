package pages

import (
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func init() {
	projectwidgets.Builders["AccessRequests"] = func() core.Widget { return NewAccessRequests() }
	projectwidgets.BuilderQualifiers["AccessRequests"] = "pages"
	projectwidgets.BuilderSourcePaths["AccessRequests"] = "pages/access_requests.glimmer.go"
}

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (accessRequests *AccessRequests) Build() {
	accessRequests.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	accessRequests.SetStretch(1, 1)
	ar_alert := inputs.NewNotificationList("ar-alert")
	catalog.ApplyVariant(ar_alert, "NotificationList", "Stack")
	ar_alert.SetVisible(false)
	ar_alert.MaxVisible = 1
	ar_alert.Open = false
	accessRequests.AddChild(ar_alert)
	ar_toolbar := inputs.NewContainer("ar-toolbar")
	ar_toolbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ar_title := inputs.NewLabel("ar-title", "Access requests")
	ar_title.Typography = theme.UITextStyleHeadline
	ar_toolbar.AddChild(ar_title)
	ar_origin := inputs.NewComboBox("ar-origin", []string{"All", "Human", "Plugin"})
	ar_toolbar.AddChild(ar_origin)
	ar_refresh := inputs.NewButton("ar-refresh", "")
	catalog.ApplyVariant(ar_refresh, "Button", "Icon")
	ar_refresh.SetIconName("refresh")
	ar_refresh.SetTooltip("Refresh")
	ar_toolbar.AddChild(ar_refresh)
	ar_count := inputs.NewLabel("ar-count", "")
	ar_count.Typography = theme.UITextStyleCaption
	ar_toolbar.AddChild(ar_count)
	accessRequests.AddChild(ar_toolbar)
	ar_split := inputs.NewContainer("ar-split")
	ar_split.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.ScreenMarginUnits)))
	ar_split.SetStretch(1, 1)
	ar_tree := inputs.NewTree("ar-tree")
	ar_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Title"}, inputs.TreeColumn{Title: "Origin"}, inputs.TreeColumn{Title: "State"}})
	ar_tree.SuppressHierarchy = true
	ar_tree.StickyHeader = true
	ar_tree.ShowFilter = true
	ar_tree.SetFixedSize(360, 0)
	ar_tree.SetStretch(0, 1)
	ar_split.AddChild(ar_tree)
	ar_card_host := inputs.NewContainer("ar-card-host")
	ar_card_host.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ar_card_host.SetStretch(1, 1)
	access_request_card := cards.NewAccessRequestCard()
	ar_card_host.AddChild(access_request_card)
	ar_split.AddChild(ar_card_host)
	accessRequests.AddChild(ar_split)

	// Wires
	ar_tree.SubscribeRowClicked(func(v inputs.RowActivated) { accessRequests.selectRequest(v) })
	ar_refresh.SubscribeClicked(func() { accessRequests.refresh() })
	ar_origin.SubscribeChanged(func(_ inputs.ComboChangeEvent) { accessRequests.renderList() })
}

// NewAccessRequests builds the approvals page and wires its list.
func NewAccessRequests() *AccessRequests {
	page := &AccessRequests{BaseWidget: core.NewBaseWidget("access-requests")}
	page.Build()
	page.tree, _ = core.FindByID(page, "ar-tree").(*inputs.Tree)
	page.bindList()
	page.origin, _ = core.FindByID(page, "ar-origin").(*inputs.ComboBox)
	page.count, _ = core.FindByID(page, "ar-count").(*inputs.Label)
	page.alert, _ = core.FindByID(page, "ar-alert").(*inputs.NotificationList)
	page.card, _ = core.FindByID(page, "access-request-card").(*cards.AccessRequestCard)
	page.refresh()
	return page
}
