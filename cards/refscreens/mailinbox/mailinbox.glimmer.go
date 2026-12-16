package mailinbox

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/selection"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (mailinbox *Mailinbox) Build() {
	mailinbox.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	mailinbox.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(2), Top: theme.Active().Tokens.Space(2), Right: theme.Active().Tokens.Space(2), Bottom: theme.Active().Tokens.Space(2)}})
	mailinbox_topbar := inputs.NewContainer("mailinbox-topbar")
	catalog.ApplyVariant(mailinbox_topbar, "Container", "Plain")
	mailinbox_topbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	mailinbox_topbar.SetLayoutCrossAlign(core.AlignCenter)
	mailinbox_logo := inputs.NewLabel("mailinbox-logo", "Postbox")
	mailinbox_logo.Typography = theme.UITextStyleTitle
	mailinbox_logo.IconName = "mail"
	mailinbox_topbar.AddChild(mailinbox_logo)
	mailinbox_search := inputs.NewTextInput("mailinbox-search")
	catalog.ApplyVariant(mailinbox_search, "TextInput", "Filled")
	mailinbox_search.SetLeadingIcon("search")
	mailinbox_search.SetPlaceholder("Search mail")
	mailinbox_search.SetFixedSize(720, 0)
	mailinbox_topbar.AddChild(mailinbox_search)
	mailinbox_topbar_spacer := inputs.NewSpacer("mailinbox-topbar-spacer")
	mailinbox_topbar.AddChild(mailinbox_topbar_spacer)
	mailinbox_account := inputs.NewAvatar("mailinbox-account", "")
	catalog.ApplyVariant(mailinbox_account, "Avatar", "Circular")
	mailinbox_account.SetLabel("RS")
	mailinbox_topbar.AddChild(mailinbox_account)
	mailinbox.AddChild(mailinbox_topbar)
	mailinbox_body := inputs.NewContainer("mailinbox-body")
	catalog.ApplyVariant(mailinbox_body, "Container", "Plain")
	mailinbox_body.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	mailinbox_body.SetStretch(1, 1)
	mailinbox_nav := inputs.NewContainer("mailinbox-nav")
	catalog.ApplyVariant(mailinbox_nav, "Container", "Plain")
	mailinbox_nav.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	mailinbox_nav.SetLayoutCrossAlign(core.AlignStart)
	mailinbox_nav.SetFixedSize(240, 0)
	mailinbox_compose_fab := inputs.NewFAB("mailinbox-compose-fab", "")
	catalog.ApplyVariant(mailinbox_compose_fab, "FAB", "Extended")
	mailinbox_compose_fab.SetLabel("Compose")
	mailinbox_compose_fab.SetIconName("edit")
	mailinbox_nav.AddChild(mailinbox_compose_fab)
	mailinbox_folders := inputs.NewTable("mailinbox-folders")
	mailinbox_folders.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Icon", Sizing: inputs.ColumnContent, HideTitle: true, Field: "icon", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "inbox", Icon: "mail"}, inputs.ValueIcon{Value: "starred", Icon: "star"}, inputs.ValueIcon{Value: "sent", Icon: "send"}, inputs.ValueIcon{Value: "archive", Icon: "folder_open"}, inputs.ValueIcon{Value: "trash", Icon: "delete"}}}, inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnStretch, Field: "name"}, inputs.TreeColumn{Title: "Count", Sizing: inputs.ColumnContent, Field: "count", Align: inputs.ColumnAlignRight}})
	mailinbox_folders.SuppressHeader = true
	mailinbox_folders.MinimalChrome = true
	mailinbox_folders.Frameless = true
	mailinbox_nav.AddChild(mailinbox_folders)
	mailinbox_labels_title := inputs.NewLabel("mailinbox-labels-title", "Labels")
	mailinbox_labels_title.Typography = theme.UITextStyleSubtitle
	mailinbox_nav.AddChild(mailinbox_labels_title)
	mailinbox_labels := inputs.NewTable("mailinbox-labels")
	mailinbox_labels.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Icon", Sizing: inputs.ColumnContent, HideTitle: true, Field: "icon", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "team", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Primary"}}, inputs.ValueIcon{Value: "finance", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Success"}}, inputs.ValueIcon{Value: "design", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Info"}}, inputs.ValueIcon{Value: "personal", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Warning"}}, inputs.ValueIcon{Value: "travel", Icon: "fiber_manual_record_fill", Color: theme.ColorValue{Token: "Error"}}}}, inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnStretch, Field: "name"}})
	mailinbox_labels.SuppressHeader = true
	mailinbox_labels.MinimalChrome = true
	mailinbox_labels.Frameless = true
	mailinbox_nav.AddChild(mailinbox_labels)
	mailinbox_body.AddChild(mailinbox_nav)
	mailinbox_main := inputs.NewContainer("mailinbox-main")
	catalog.ApplyVariant(mailinbox_main, "Container", "Plain")
	mailinbox_main.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	mailinbox_main.SetStretch(1, 1)
	mailinbox_toolbar := inputs.NewContainer("mailinbox-toolbar")
	catalog.ApplyVariant(mailinbox_toolbar, "Container", "Plain")
	mailinbox_toolbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(1)))
	mailinbox_toolbar.SetLayoutCrossAlign(core.AlignCenter)
	mailinbox_select_all := inputs.NewCheckbox("mailinbox-select-all", []string{""})
	mailinbox_toolbar.AddChild(mailinbox_select_all)
	mailinbox_bulk := inputs.NewContainer("mailinbox-bulk")
	catalog.ApplyVariant(mailinbox_bulk, "Container", "Plain")
	mailinbox_bulk.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(1)))
	mailinbox_bulk.SetLayoutCrossAlign(core.AlignCenter)
	mailinbox_bulk.SetVisible(false)
	mailinbox_bulk_count := inputs.NewLabel("mailinbox-bulk-count", "0 selected")
	mailinbox_bulk.AddChild(mailinbox_bulk_count)
	mailinbox_bulk_archive := inputs.NewButton("mailinbox-bulk-archive", "Archive")
	catalog.ApplyVariant(mailinbox_bulk_archive, "Button", "Text")
	mailinbox_bulk_archive.SetIconName("folder_open")
	mailinbox_bulk.AddChild(mailinbox_bulk_archive)
	mailinbox_bulk_delete := inputs.NewButton("mailinbox-bulk-delete", "")
	catalog.ApplyVariant(mailinbox_bulk_delete, "Button", "Icon")
	mailinbox_bulk_delete.SetIconName("delete")
	mailinbox_bulk_delete.SetTooltip("Delete")
	mailinbox_bulk.AddChild(mailinbox_bulk_delete)
	mailinbox_bulk_unread := inputs.NewButton("mailinbox-bulk-unread", "Mark unread")
	catalog.ApplyVariant(mailinbox_bulk_unread, "Button", "Text")
	mailinbox_bulk_unread.SetIconName("mail")
	mailinbox_bulk.AddChild(mailinbox_bulk_unread)
	mailinbox_bulk_star := inputs.NewButton("mailinbox-bulk-star", "Star")
	catalog.ApplyVariant(mailinbox_bulk_star, "Button", "Text")
	mailinbox_bulk_star.SetIconName("star")
	mailinbox_bulk.AddChild(mailinbox_bulk_star)
	mailinbox_toolbar.AddChild(mailinbox_bulk)
	mailinbox_toolbar_spacer := inputs.NewSpacer("mailinbox-toolbar-spacer")
	mailinbox_toolbar.AddChild(mailinbox_toolbar_spacer)
	mailinbox_range := inputs.NewLabel("mailinbox-range", "1-36 of 36")
	mailinbox_range.Typography = theme.UITextStyleCaption
	mailinbox_toolbar.AddChild(mailinbox_range)
	mailinbox_main.AddChild(mailinbox_toolbar)
	mailinbox_tabs := inputs.NewTabView("mailinbox-tabs")
	mailinbox_tabs.SetStretch(1, 1)
	mailinbox_split := inputs.NewSplitter("mailinbox-split", inputs.SplitterVertical)
	mailinbox_split.Ratio = 0.7
	mailinbox_split.SetStretch(1, 1)
	mailinbox_messages := inputs.NewTable("mailinbox-messages")
	mailinbox_messages.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Star", Sizing: inputs.ColumnFixed, Width: 40, HideTitle: true, Field: "star", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "*", Icon: "star", Label: "Starred", Color: theme.ColorValue{Token: "Warning"}}, inputs.ValueIcon{Value: "-", Icon: "star", Label: "Not starred", Color: theme.ColorValue{Token: "Outline"}}}}, inputs.TreeColumn{Title: "Unread", Sizing: inputs.ColumnFixed, Width: 36, HideTitle: true, Field: "unread", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "u", Icon: "fiber_manual_record_fill", Label: "Unread", Color: theme.ColorValue{Token: "Primary"}}}}, inputs.TreeColumn{Title: "Important", Sizing: inputs.ColumnFixed, Width: 36, HideTitle: true, Field: "important", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "!", Icon: "bookmark", Label: "Important", Color: theme.ColorValue{Token: "Warning"}}}}, inputs.TreeColumn{Title: "From", Sizing: inputs.ColumnFixed, Width: 140, Field: "from"}, inputs.TreeColumn{Title: "Subject", Sizing: inputs.ColumnStretch, Field: "subject"}, inputs.TreeColumn{Title: "Label", Sizing: inputs.ColumnFixed, Width: 96, Field: "label"}, inputs.TreeColumn{Title: "Attachment", Sizing: inputs.ColumnFixed, Width: 36, HideTitle: true, Field: "attach", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "+", Icon: "attach_file", Label: "Has attachment"}}}, inputs.TreeColumn{Title: "Date", Sizing: inputs.ColumnFixed, Width: 72, Field: "when", Align: inputs.ColumnAlignRight}})
	mailinbox_messages.SuppressHeader = true
	mailinbox_messages.CellTruncate = inputs.TruncateEllipsis
	mailinbox_messages.OverflowY = inputs.OverflowAuto
	mailinbox_messages.Selection = selection.Multi
	mailinbox_messages.SelectionStyle = selection.Checkbox
	mailinbox_messages.MinimalChrome = true
	mailinbox_messages.RowFill = theme.ColorValue{Token: "Surface"}
	mailinbox_messages.SetStretch(1, 1)
	mailinbox_split.AddChild(mailinbox_messages)
	mailinbox_side := inputs.NewContainer("mailinbox-side")
	catalog.ApplyVariant(mailinbox_side, "Container", "Plain")
	mailinbox_side.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	mailinbox_side.SetStretch(1, 1)
	mailinbox_reader := inputs.NewContainer("mailinbox-reader")
	catalog.ApplyVariant(mailinbox_reader, "Container", "Outlined")
	mailinbox_reader.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	mailinbox_reader.OverflowY = inputs.OverflowAuto
	mailinbox_reader.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(3), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(3)}})
	mailinbox_reader.SetStretch(1, 1)
	mailinbox_read_head := inputs.NewContainer("mailinbox-read-head")
	catalog.ApplyVariant(mailinbox_read_head, "Container", "Plain")
	mailinbox_read_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	mailinbox_read_head.SetLayoutCrossAlign(core.AlignCenter)
	mailinbox_read_subject := inputs.NewLabel("mailinbox-read-subject", "Q4 budget review: action needed before Friday")
	mailinbox_read_subject.Typography = theme.UITextStyleTitle
	mailinbox_read_subject.Wrap = true
	mailinbox_read_subject.SetStretch(1, 0)
	mailinbox_read_head.AddChild(mailinbox_read_subject)
	mailinbox_read_label := inputs.NewChip("mailinbox-read-label", "Finance")
	catalog.ApplyVariant(mailinbox_read_label, "Chip", "Outlined")
	mailinbox_read_head.AddChild(mailinbox_read_label)
	mailinbox_reader.AddChild(mailinbox_read_head)
	mailinbox_read_sender := inputs.NewContainer("mailinbox-read-sender")
	catalog.ApplyVariant(mailinbox_read_sender, "Container", "Plain")
	mailinbox_read_sender.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	mailinbox_read_sender.SetLayoutCrossAlign(core.AlignCenter)
	mailinbox_read_avatar := inputs.NewAvatar("mailinbox-read-avatar", "")
	catalog.ApplyVariant(mailinbox_read_avatar, "Avatar", "Circular")
	mailinbox_read_avatar.SetLabel("PN")
	mailinbox_read_sender.AddChild(mailinbox_read_avatar)
	mailinbox_read_who := inputs.NewContainer("mailinbox-read-who")
	catalog.ApplyVariant(mailinbox_read_who, "Container", "Plain")
	mailinbox_read_who.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(0)))
	mailinbox_read_who.SetStretch(1, 0)
	mailinbox_read_from := inputs.NewLabel("mailinbox-read-from", "Priya Nair")
	mailinbox_read_who.AddChild(mailinbox_read_from)
	mailinbox_read_addr := inputs.NewLabel("mailinbox-read-addr", "priya.nair@northwind.example")
	mailinbox_read_addr.Typography = theme.UITextStyleCaption
	mailinbox_read_addr.Wrap = true
	mailinbox_read_who.AddChild(mailinbox_read_addr)
	mailinbox_read_sender.AddChild(mailinbox_read_who)
	mailinbox_read_when := inputs.NewLabel("mailinbox-read-when", "9:42 AM")
	mailinbox_read_when.Typography = theme.UITextStyleCaption
	mailinbox_read_sender.AddChild(mailinbox_read_when)
	mailinbox_reader.AddChild(mailinbox_read_sender)
	mailinbox_read_body := inputs.NewLabel("mailinbox-read-body", "Attached is the revised Q4 budget. Please review the marketing and tooling lines and reply with comments by Friday noon.")
	mailinbox_read_body.Wrap = true
	mailinbox_reader.AddChild(mailinbox_read_body)
	mailinbox_read_attachment := inputs.NewCard("mailinbox-read-attachment")
	catalog.ApplyVariant(mailinbox_read_attachment, "Card", "Outlined")
	mailinbox_read_file := inputs.NewLabel("mailinbox-read-file", "Q4-budget-v3.xlsx")
	mailinbox_read_file.IconName = "description"
	mailinbox_read_attachment.AddChild(mailinbox_read_file)
	mailinbox_reader.AddChild(mailinbox_read_attachment)
	mailinbox_read_actions := inputs.NewContainer("mailinbox-read-actions")
	catalog.ApplyVariant(mailinbox_read_actions, "Container", "Plain")
	mailinbox_read_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	mailinbox_read_reply_btn := inputs.NewButton("mailinbox-read-reply-btn", "Reply")
	catalog.ApplyVariant(mailinbox_read_reply_btn, "Button", "Outlined")
	mailinbox_read_reply_btn.SetIconName("undo")
	mailinbox_read_actions.AddChild(mailinbox_read_reply_btn)
	mailinbox_read_forward_btn := inputs.NewButton("mailinbox-read-forward-btn", "Forward")
	catalog.ApplyVariant(mailinbox_read_forward_btn, "Button", "Outlined")
	mailinbox_read_forward_btn.SetIconName("redo")
	mailinbox_read_actions.AddChild(mailinbox_read_forward_btn)
	mailinbox_reader.AddChild(mailinbox_read_actions)
	mailinbox_side.AddChild(mailinbox_reader)
	mailinbox_compose := inputs.NewCard("mailinbox-compose")
	catalog.ApplyVariant(mailinbox_compose, "Card", "Elevated")
	mailinbox_compose.SetFixedSize(0, 320)
	mailinbox_compose_title := inputs.NewContainer("mailinbox-compose-title")
	catalog.ApplyVariant(mailinbox_compose_title, "Container", "Filled")
	mailinbox_compose_title.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(1)))
	mailinbox_compose_title.SetLayoutCrossAlign(core.AlignCenter)
	mailinbox_compose_name := inputs.NewLabel("mailinbox-compose-name", "New Message")
	mailinbox_compose_name.SetStretch(1, 0)
	mailinbox_compose_title.AddChild(mailinbox_compose_name)
	mailinbox_compose_close := inputs.NewButton("mailinbox-compose-close", "")
	catalog.ApplyVariant(mailinbox_compose_close, "Button", "Icon")
	mailinbox_compose_close.SetIconName("close")
	mailinbox_compose_close.SetTooltip("Save and close")
	mailinbox_compose_title.AddChild(mailinbox_compose_close)
	mailinbox_compose.AddChild(mailinbox_compose_title)
	mailinbox_compose_to := inputs.NewTextInput("mailinbox-compose-to")
	catalog.ApplyVariant(mailinbox_compose_to, "TextInput", "Bare")
	mailinbox_compose_to.SetPlaceholder("Recipients")
	mailinbox_compose.AddChild(mailinbox_compose_to)
	mailinbox_compose_subject := inputs.NewTextInput("mailinbox-compose-subject")
	catalog.ApplyVariant(mailinbox_compose_subject, "TextInput", "Bare")
	mailinbox_compose_subject.SetPlaceholder("Subject")
	mailinbox_compose.AddChild(mailinbox_compose_subject)
	mailinbox_compose_text := inputs.NewTextInput("mailinbox-compose-text")
	catalog.ApplyVariant(mailinbox_compose_text, "TextInput", "Bare")
	mailinbox_compose_text.Multiline = true
	mailinbox_compose_text.SetStretch(1, 1)
	mailinbox_compose.AddChild(mailinbox_compose_text)
	mailinbox_compose_tools := inputs.NewContainer("mailinbox-compose-tools")
	catalog.ApplyVariant(mailinbox_compose_tools, "Container", "Plain")
	mailinbox_compose_tools.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(1)))
	mailinbox_compose_tools.SetLayoutCrossAlign(core.AlignCenter)
	mailinbox_compose_send_btn := inputs.NewButton("mailinbox-compose-send-btn", "Send")
	catalog.ApplyVariant(mailinbox_compose_send_btn, "Button", "Filled")
	mailinbox_compose_tools.AddChild(mailinbox_compose_send_btn)
	mailinbox_compose_discard := inputs.NewButton("mailinbox-compose-discard", "")
	catalog.ApplyVariant(mailinbox_compose_discard, "Button", "Icon")
	mailinbox_compose_discard.SetIconName("delete")
	mailinbox_compose_discard.SetTooltip("Discard draft")
	mailinbox_compose_tools.AddChild(mailinbox_compose_discard)
	mailinbox_compose.AddChild(mailinbox_compose_tools)
	mailinbox_side.AddChild(mailinbox_compose)
	mailinbox_split.AddChild(mailinbox_side)
	mailinbox_tabs.AddTab("Primary", mailinbox_split)
	mailinbox_tabs.SetTabIconByName(0, "mail")
	mailinbox_promo_empty := inputs.NewLabel("mailinbox-promo-empty", "Promotions would list here.")
	mailinbox_tabs.AddTab("Promotions", mailinbox_promo_empty)
	mailinbox_tabs.SetTabIconByName(1, "label")
	mailinbox_social_empty := inputs.NewLabel("mailinbox-social-empty", "Social updates would list here.")
	mailinbox_tabs.AddTab("Social", mailinbox_social_empty)
	mailinbox_tabs.SetTabIconByName(2, "group")
	mailinbox_updates_empty := inputs.NewLabel("mailinbox-updates-empty", "Updates would list here.")
	mailinbox_tabs.AddTab("Updates", mailinbox_updates_empty)
	mailinbox_tabs.SetTabIconByName(3, "info")
	mailinbox_main.AddChild(mailinbox_tabs)
	mailinbox_body.AddChild(mailinbox_main)
	mailinbox.AddChild(mailinbox_body)

	// Wires
	mailinbox_search.SubscribeChanged(func(v string) { mailinbox.search(v) })
	mailinbox_compose_fab.SubscribeClicked(func() { mailinbox.openCompose() })
	mailinbox_folders.SubscribeRowClicked(func(v inputs.RowActivated) { mailinbox.openFolder(v) })
	mailinbox_labels.SubscribeRowClicked(func(v inputs.RowActivated) { mailinbox.openLabel(v) })
	mailinbox_select_all.SubscribeChanged(func(v []int) { mailinbox.selectAll(v) })
	mailinbox_bulk_archive.SubscribeClicked(func() { mailinbox.moveSelected("archive") })
	mailinbox_bulk_delete.SubscribeClicked(func() { mailinbox.moveSelected("trash") })
	mailinbox_bulk_unread.SubscribeClicked(func() { mailinbox.markSelectedUnread() })
	mailinbox_bulk_star.SubscribeClicked(func() { mailinbox.starSelected() })
	mailinbox_messages.SubscribeRowClicked(func(v inputs.RowActivated) { mailinbox.selectMessage(v) })
	mailinbox_messages.SubscribeSelectionCountChanged(func(v int) { mailinbox.showBulk(v) })
	mailinbox_read_reply_btn.SubscribeClicked(func() { mailinbox.reply("Re: ") })
	mailinbox_read_forward_btn.SubscribeClicked(func() { mailinbox.reply("Fwd: ") })
	mailinbox_compose_close.SubscribeClicked(func() { mailinbox.closeCompose() })
	mailinbox_compose_send_btn.SubscribeClicked(func() { mailinbox.sendMessage() })
	mailinbox_compose_discard.SubscribeClicked(func() { mailinbox.discardDraft() })

	// Data
	mailinbox.bindData()
	mailinbox.bindConditions()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var MailinboxMessagesDataset = models.Dataset{
	Name:       "messages",
	Target:     "mailinbox-messages",
	SourceFunc: &models.FuncSource{Recv: "Mailinbox", Name: "MessagesSource"},
}

var MailinboxFoldersDataset = models.Dataset{
	Name:       "folders",
	Target:     "mailinbox-folders",
	SourceFunc: &models.FuncSource{Recv: "Mailinbox", Name: "NavSource"},
}

var MailinboxLabelsDataset = models.Dataset{
	Name:       "labels",
	Target:     "mailinbox-labels",
	SourceFunc: &models.FuncSource{Recv: "Mailinbox", Name: "LabelsSource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (mailinbox *Mailinbox) bindData() {
	mailinbox_messages, _ := core.FindByID(mailinbox, "mailinbox-messages").(*inputs.Tree)
	mailinbox_folders, _ := core.FindByID(mailinbox, "mailinbox-folders").(*inputs.Tree)
	mailinbox_labels, _ := core.FindByID(mailinbox, "mailinbox-labels").(*inputs.Tree)

	// mailinbox-messages ← MailinboxMessagesDataset
	mailinbox_messages.SetSource(mailinbox.MessagesSource())

	// mailinbox-folders ← MailinboxFoldersDataset
	mailinbox_folders.SetSource(mailinbox.NavSource())

	// mailinbox-labels ← MailinboxLabelsDataset
	mailinbox_labels.SetSource(mailinbox.LabelsSource())
}

// Field conditions — authored in the designer's inspector. Each lists one
// field's condition → value rows (first match wins; the field's own value is
// the otherwise); bindConditions evaluates them.
var MailinboxMessagesRowFillConditions = models.FieldConditions{
	Target: "mailinbox-messages",
	Field:  "RowFill",
	Rows: []catalog.Conditional{
		{When: `v2:{"op":"eq","ref":"unread","val":"u"}`, Value: "token:Theme/SurfaceHigh"},
	},
}

// bindConditions evaluates this page's field conditions — generated from the
// inspector; re-generated on every save.
func (mailinbox *Mailinbox) bindConditions() {
	wMailinboxMessages, _ := core.FindByID(mailinbox, "mailinbox-messages").(*inputs.Tree)
	if wMailinboxMessages != nil {
		wMailinboxMessages.SetRowConditionals("RowFill", MailinboxMessagesRowFillConditions.Rows)
	}
}
