package pages

import (
	"example.com/garnish/app/accessrequests"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/menus"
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
	ar_title := inputs.NewLabel("ar-title", "Access requests")
	ar_title.Typography = theme.UITextStyleHeadline
	accessRequests.AddChild(ar_title)
	ar_alert := inputs.NewNotice("ar-alert", "")
	ar_alert.SetVisible(false)
	ar_alert.SetSeverity(inputs.NoticeError)
	accessRequests.AddChild(ar_alert)
	ar_toolbar := inputs.NewContainer("ar-toolbar")
	catalog.ApplyVariant(ar_toolbar, "Container", "Plain")
	ar_toolbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ar_toolbar.SetLayoutCrossAlign(core.AlignCenter)
	ar_state := inputs.NewComboBox("ar-state", []string{"Open", "Approved", "Denied", "All"})
	ar_state.SetFixedSize(theme.Active().Tokens.Space(40), 0)
	ar_toolbar.AddChild(ar_state)
	ar_refresh := inputs.NewButton("ar-refresh", "")
	catalog.ApplyVariant(ar_refresh, "Button", "Icon")
	ar_refresh.SetIconName("refresh")
	ar_refresh.SetTooltip("Refresh")
	ar_toolbar.AddChild(ar_refresh)
	ar_count := inputs.NewLabel("ar-count", "")
	ar_count.Typography = theme.UITextStyleCaption
	ar_toolbar.AddChild(ar_count)
	accessRequests.AddChild(ar_toolbar)
	ar_tree := inputs.NewTree("ar-tree")
	ar_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Request", Sizing: inputs.ColumnStretch, Resizable: true}, inputs.TreeColumn{Title: "Asks for", Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Title: "State", Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Sizing: inputs.ColumnContent, HideTitle: true, CellType: "action", Align: inputs.ColumnAlignRight}})
	ar_tree.SuppressHierarchy = true
	ar_tree.HideRoot = true
	ar_tree.StickyHeader = true
	ar_tree.SetStretch(1, 1)
	accessRequests.AddChild(ar_tree)
	ar_decision := dialogs.NewDialog("ar-decision")
	ar_decision.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ar_decision.Title = "Access request"
	ar_decision.MaxWidthVariant = dialogs.DialogMaxWidthSM
	ar_decision.FullWidth = true
	access_request_card := cards.NewAccessRequestCard()
	ar_decision.AddChild(access_request_card)
	ar_decision_actions := inputs.NewContainer("ar-decision-actions")
	catalog.ApplyVariant(ar_decision_actions, "Container", "Plain")
	ar_decision_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ar_decision_actions_lead := inputs.NewSpacer("ar-decision-actions-lead")
	ar_decision_actions.AddChild(ar_decision_actions_lead)
	ar_decision_close := inputs.NewButton("ar-decision-close", "Close")
	catalog.ApplyVariant(ar_decision_close, "Button", "Text")
	ar_decision_actions.AddChild(ar_decision_close)
	ar_decision.AddChild(ar_decision_actions)
	ar_decision_bottom := inputs.NewSpacer("ar-decision-bottom")
	ar_decision_bottom.SetFixedSize(0, theme.Active().Tokens.Space(2))
	ar_decision.AddChild(ar_decision_bottom)
	accessRequests.AddChild(ar_decision)
	ar_permissions := dialogs.NewDialog("ar-permissions")
	ar_permissions.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ar_permissions.Title = "Permissions"
	ar_permissions.MaxWidthVariant = dialogs.DialogMaxWidthMD
	ar_permissions.FullWidth = true
	plugin_permissions_card := cards.NewPluginPermissionsCard()
	ar_permissions.AddChild(plugin_permissions_card)
	ar_permissions_bottom := inputs.NewSpacer("ar-permissions-bottom")
	ar_permissions_bottom.SetFixedSize(0, theme.Active().Tokens.Space(2))
	ar_permissions.AddChild(ar_permissions_bottom)
	accessRequests.AddChild(ar_permissions)

	// Wires
	ar_tree.SubscribeRowClicked(func(v inputs.RowActivated) { accessRequests.openRow(string(v.Key)) })
	ar_refresh.SubscribeClicked(func() { accessRequests.refresh() })
	ar_state.SubscribeChanged(func(_ inputs.ComboChangeEvent) { accessRequests.renderList() })
	ar_decision_close.SubscribeClicked(func() { ar_decision.Close() })
	access_request_card.SubscribeDecided(func() { accessRequests.onDecided() })
	plugin_permissions_card.SubscribeDecided(func() { accessRequests.refresh() })
	plugin_permissions_card.SubscribeClosed(func() { ar_permissions.Close() })
}

// NewAccessRequests builds the approvals page and wires its list. It reads
// the requests when it appears; a host that keeps it in a closed dialog
// calls refresh as it opens the dialog.
func NewAccessRequests() *AccessRequests {
	page := &AccessRequests{BaseWidget: core.NewBaseWidget("access-requests")}
	page.Build()
	page.OnUpdate = page.drain
	page.OnAppear = page.refresh
	page.tree, _ = core.FindByID(page, "ar-tree").(*inputs.Tree)
	page.state, _ = core.FindByID(page, "ar-state").(*inputs.ComboBox)
	if page.state != nil {
		page.state.SetSelected(0, true) // Open
	}
	page.count, _ = core.FindByID(page, "ar-count").(*inputs.Label)
	page.alert, _ = core.FindByID(page, "ar-alert").(*inputs.Notice)
	page.decision, _ = core.FindByID(page, "ar-decision").(*dialogs.Dialog)
	page.card, _ = core.FindByID(page, "access-request-card").(*cards.AccessRequestCard)
	page.permissions, _ = core.FindByID(page, "ar-permissions").(*dialogs.Dialog)
	page.plugin, _ = core.FindByID(page, "plugin-permissions-card").(*cards.PluginPermissionsCard)
	page.bindList()
	return page
}

// cellFor builds the row's cells from the request stored on it. It lives in the designed file so the buttons' click
// wires belong to the page's own build. Only an open request has
// decisions; a finished one keeps Details, where its comments are. A
// plugin's request is decided permission by permission in its own dialog, so
// its row only opens that.
func (accessRequests *AccessRequests) cellFor(node *inputs.TreeNode, col int) core.Widget {
	if node == nil {
		return nil
	}
	r, ok := node.Record["request"].(accessrequests.Request)
	if !ok {
		return nil
	}
	switch col {
	case 0:
		return inputs.NewLabel("ar-"+r.ID+"-subject", r.Subject())
	case 1:
		return inputs.NewLabel("ar-"+r.ID+"-asks", r.Asks())
	case 2:
		tone := inputs.ToneNeutral
		switch r.State {
		case accessrequests.StateRequested:
			tone = inputs.ToneInfo
		case accessrequests.StateApproved:
			tone = inputs.ToneSuccess
		}
		return inputs.NewStatusChip("ar-"+r.ID+"-state", r.StateText(), "", tone)
	case 3:
		if r.Plugin() && r.PluginName != "" {
			review := inputs.NewButton("ar-"+r.ID+"-review", "Review")
			catalog.ApplyVariant(review, "Button", "Text")
			review.SubscribeClicked(func() { accessRequests.openRequest(r) })
			return review
		}
		if !r.Open() {
			details := inputs.NewButton("ar-"+r.ID+"-details", "Details")
			catalog.ApplyVariant(details, "Button", "Text")
			details.SubscribeClicked(func() { accessRequests.ask(r, cards.AskReview) })
			return details
		}
		approve := inputs.NewButton("ar-"+r.ID+"-approve", "Approve")
		catalog.ApplyVariant(approve, "Button", "Text")
		approve.SubscribeClicked(func() { accessRequests.ask(r, cards.AskApprove) })
		more := inputs.NewButton("ar-"+r.ID+"-more", "")
		catalog.ApplyVariant(more, "Button", "Icon")
		more.SetIconName(theme.IconMore)
		more.SetTooltip("More")
		more.Menu = []menus.MenuItem{
			{Label: "Deny…", OnClick: func() { accessRequests.ask(r, cards.AskDeny) }},
			{Label: "Details", OnClick: func() { accessRequests.ask(r, cards.AskReview) }},
		}
		return newCellBox("ar-"+r.ID+"-actions",
			layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)),
			approve, more)
	}
	return nil
}
