package adminsettings

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/selection"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (members *Members) Build() {
	members.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	members.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(6), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(6), Bottom: theme.Active().Tokens.Space(4)}})
	members_header := inputs.NewContainer("members-header")
	catalog.ApplyVariant(members_header, "Container", "Plain")
	members_header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	members_header.SetLayoutCrossAlign(core.AlignCenter)
	members_title := inputs.NewLabel("members-title", "Members")
	members_title.Typography = theme.UITextStyleTitle
	members_header.AddChild(members_title)
	members_count := inputs.NewLabel("members-count", "32 of 32 members")
	members_count.Typography = theme.UITextStyleCaption
	members_header.AddChild(members_count)
	members_header_spacer := inputs.NewSpacer("members-header-spacer")
	members_header.AddChild(members_header_spacer)
	members_invite := inputs.NewButton("members-invite", "Invite members")
	catalog.ApplyVariant(members_invite, "Button", "Filled")
	members_invite.SetIconName("mail")
	members_header.AddChild(members_invite)
	members.AddChild(members_header)
	members_toolbar := inputs.NewContainer("members-toolbar")
	catalog.ApplyVariant(members_toolbar, "Container", "Plain")
	members_toolbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	members_toolbar.SetLayoutCrossAlign(core.AlignCenter)
	members_search := inputs.NewTextInput("members-search")
	catalog.ApplyVariant(members_search, "TextInput", "Outlined")
	members_search.SetLeadingIcon("search")
	members_search.SetPlaceholder("Search by name or email")
	members_search.SetStretch(1, 0)
	members_toolbar.AddChild(members_search)
	members_role_filter := inputs.NewComboBox("members-role-filter", []string{"All roles", "Owner", "Admin", "Member", "Billing manager", "Viewer"})
	catalog.ApplyVariant(members_role_filter, "ComboBox", "Outlined")
	members_role_filter.SetFixedSize(200, 0)
	members_toolbar.AddChild(members_role_filter)
	members_status_filter := inputs.NewComboBox("members-status-filter", []string{"All statuses", "Active", "Invited", "Suspended"})
	catalog.ApplyVariant(members_status_filter, "ComboBox", "Outlined")
	members_status_filter.SetFixedSize(200, 0)
	members_toolbar.AddChild(members_status_filter)
	members.AddChild(members_toolbar)
	members_bulk := inputs.NewContainer("members-bulk")
	catalog.ApplyVariant(members_bulk, "Container", "Filled")
	members_bulk.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	members_bulk.SetLayoutCrossAlign(core.AlignCenter)
	members_bulk.SetVisible(false)
	members_bulk_count := inputs.NewLabel("members-bulk-count", "0 selected")
	members_bulk.AddChild(members_bulk_count)
	members_bulk_spacer := inputs.NewSpacer("members-bulk-spacer")
	members_bulk.AddChild(members_bulk_spacer)
	members_bulk_suspend := inputs.NewButton("members-bulk-suspend", "Suspend")
	catalog.ApplyVariant(members_bulk_suspend, "Button", "Outlined")
	members_bulk.AddChild(members_bulk_suspend)
	members_bulk_remove := inputs.NewButton("members-bulk-remove", "Remove")
	catalog.ApplyVariant(members_bulk_remove, "Button", "Outlined")
	members_bulk.AddChild(members_bulk_remove)
	members.AddChild(members_bulk)
	members_table := inputs.NewTable("members-table")
	catalog.ApplyVariant(members_table, "Tree", "Paginated")
	members_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Member", Sizing: inputs.ColumnStretch, Sortable: true, Field: "name"}, inputs.TreeColumn{Title: "Email", Sizing: inputs.ColumnStretch, Field: "email"}, inputs.TreeColumn{Title: "Role", Sizing: inputs.ColumnFixed, Width: 200, CellType: "Dropdown", Field: "role"}, inputs.TreeColumn{Title: "Status", Sizing: inputs.ColumnFixed, Width: 120, Field: "status"}, inputs.TreeColumn{Title: "2FA", Sizing: inputs.ColumnFixed, Width: 80, Field: "twofa", Align: inputs.ColumnAlignCenter, ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "on", Icon: "security", Label: "Two-factor on", Color: theme.ColorValue{Token: "Success"}}, inputs.ValueIcon{Value: "off", Icon: "warning", Label: "Two-factor off", Color: theme.ColorValue{Token: "Warning"}}}}, inputs.TreeColumn{Title: "Last active", Sizing: inputs.ColumnFixed, Width: 140, Field: "lastActive"}, inputs.TreeColumn{Title: "Teams", Sizing: inputs.ColumnFixed, Width: 200, Field: "teams"}})
	members_table.PageLimit = 10
	members_table.SuppressHierarchy = true
	members_table.HideRoot = true
	members_table.OverflowY = inputs.OverflowAuto
	members_table.Selection = selection.Multi
	members_table.SelectionStyle = selection.Checkbox
	members_table.SetStretch(1, 1)
	members.AddChild(members_table)
	members_empty := inputs.NewContainer("members-empty")
	catalog.ApplyVariant(members_empty, "Container", "Outlined")
	members_empty.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	members_empty.SetLayoutCrossAlign(core.AlignCenter)
	members_empty.SetVisible(false)
	members_empty.SetStretch(1, 1)
	members_empty_top := inputs.NewSpacer("members-empty-top")
	members_empty.AddChild(members_empty_top)
	members_empty_icon := inputs.NewLabel("members-empty-icon", "")
	members_empty_icon.IconName = "search"
	members_empty.AddChild(members_empty_icon)
	members_empty_title := inputs.NewLabel("members-empty-title", "No members match your filters")
	members_empty_title.Typography = theme.UITextStyleTitle
	members_empty.AddChild(members_empty_title)
	members_empty_text := inputs.NewLabel("members-empty-text", "Try a different name or email, or clear the role and status filters to see everyone.")
	members_empty_text.Typography = theme.UITextStyleBody
	members_empty.AddChild(members_empty_text)
	members_empty_clear := inputs.NewButton("members-empty-clear", "Clear filters")
	catalog.ApplyVariant(members_empty_clear, "Button", "Outlined")
	members_empty_clear.SetIconName("filter_list")
	members_empty.AddChild(members_empty_clear)
	members_empty_bottom := inputs.NewSpacer("members-empty-bottom")
	members_empty.AddChild(members_empty_bottom)
	members.AddChild(members_empty)
	members_pager := inputs.NewContainer("members-pager")
	catalog.ApplyVariant(members_pager, "Container", "Plain")
	members_pager.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	members_pager.SetLayoutCrossAlign(core.AlignCenter)
	members_pager_spacer := inputs.NewSpacer("members-pager-spacer")
	members_pager.AddChild(members_pager_spacer)
	members_pager_label := inputs.NewLabel("members-pager-label", "Rows per page")
	members_pager_label.Typography = theme.UITextStyleCaption
	members_pager.AddChild(members_pager_label)
	members_pager_size := inputs.NewComboBox("members-pager-size", []string{"10", "25", "50"})
	catalog.ApplyVariant(members_pager_size, "ComboBox", "Outlined")
	members_pager_size.SetValue("10")
	members_pager_size.SetFixedSize(96, 0)
	members_pager.AddChild(members_pager_size)
	members.AddChild(members_pager)
	members_invite_dialog := dialogs.NewDialog("members-invite-dialog")
	members_invite_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	members_invite_dialog.Title = "Invite members"
	members_invite_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	members_invite_emails_label := inputs.NewLabel("members-invite-emails-label", "Email addresses")
	members_invite_emails_label.Typography = theme.UITextStyleLabel
	members_invite_dialog.AddChild(members_invite_emails_label)
	members_invite_emails := inputs.NewChipInput("members-invite-emails")
	members_invite_emails.SetPlaceholder("name@company.com, press Enter or comma to add")
	members_invite_dialog.AddChild(members_invite_emails)
	members_invite_role := inputs.NewComboBox("members-invite-role", []string{})
	catalog.ApplyVariant(members_invite_role, "ComboBox", "Outlined")
	members_invite_role.SetLabel("Role")
	members_invite_dialog.AddChild(members_invite_role)
	members_invite_teams := inputs.NewComboBox("members-invite-teams", []string{"Engineering", "Design", "Platform", "Security", "Data", "Support", "Sales", "Finance"})
	catalog.ApplyVariant(members_invite_teams, "ComboBox", "Outlined")
	members_invite_teams.Multiple = true
	members_invite_teams.SetLabel("Add to teams")
	members_invite_dialog.AddChild(members_invite_teams)
	members_invite_message := inputs.NewTextInput("members-invite-message")
	catalog.ApplyVariant(members_invite_message, "TextInput", "Outlined")
	members_invite_message.Multiline = true
	members_invite_message.MinRows = 3
	members_invite_message.SetLabel("Personal message (optional)")
	members_invite_dialog.AddChild(members_invite_message)
	members_invite_actions := inputs.NewContainer("members-invite-actions")
	catalog.ApplyVariant(members_invite_actions, "Container", "Plain")
	members_invite_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	members_invite_actions.SetLayoutCrossAlign(core.AlignCenter)
	members_invite_actions_spacer := inputs.NewSpacer("members-invite-actions-spacer")
	members_invite_actions.AddChild(members_invite_actions_spacer)
	members_invite_cancel := inputs.NewButton("members-invite-cancel", "Cancel")
	catalog.ApplyVariant(members_invite_cancel, "Button", "Text")
	members_invite_actions.AddChild(members_invite_cancel)
	members_invite_send := inputs.NewButton("members-invite-send", "Send invitations")
	catalog.ApplyVariant(members_invite_send, "Button", "Filled")
	members_invite_send.SetIconName("send")
	members_invite_actions.AddChild(members_invite_send)
	members_invite_dialog.AddChild(members_invite_actions)
	members.AddChild(members_invite_dialog)
	members_toasts := inputs.NewNotificationList("members-toasts")
	catalog.ApplyVariant(members_toasts, "NotificationList", "Toasts")
	members.AddChild(members_toasts)

	// Wires
	members_invite.SubscribeClicked(func() { members.openInvite() })
	members_search.SubscribeChanged(func(v string) { members.onSearch(v) })
	members_role_filter.SubscribeChanged(func(v inputs.ComboChangeEvent) { members.onRoleFilter(v) })
	members_status_filter.SubscribeChanged(func(v inputs.ComboChangeEvent) { members.onStatusFilter(v) })
	members_table.SubscribeSelectionCountChanged(func(v int) { members.onSelectionCount(v) })
	members_bulk_suspend.SubscribeClicked(func() { members.suspendSelected() })
	members_bulk_remove.SubscribeClicked(func() { members.removeSelected() })
	members_pager_size.SubscribeChanged(func(v inputs.ComboChangeEvent) { members.onPageSize(v) })
	members_empty_clear.SubscribeClicked(func() { members.clearFilters() })
	members_invite_cancel.SubscribeClicked(func() { members.closeInvite() })
	members_invite_send.SubscribeClicked(func() { members.sendInvite() })

	// Data
	members.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var MembersMemberstableDataset = models.Dataset{
	Name:       "memberstable",
	Target:     "members-table",
	SourceFunc: &models.FuncSource{Recv: "Members", Name: "MembersSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (members *Members) bindData() {
	members_table, _ := core.FindByID(members, "members-table").(*inputs.Tree)

	// members-table ← MembersMemberstableDataset
	members_table.SetSource(members.MembersSource())
}
