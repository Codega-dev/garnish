// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/page.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"

	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (page *Page) Build() {
	page.SetLayout(layout.NewHorizontalLayout(0))
	page.SetStretch(1, 1)
	wiki_docs := newWikiDocs()
	wiki_docs.SetStretch(1, 1)
	page.AddChild(wiki_docs)
	wiki_chat_sheet := inputs.NewDrawer("wiki-chat-sheet")
	catalog.ApplyVariant(wiki_chat_sheet, "Drawer", "Persistent")
	wiki_chat_sheet.Anchor = inputs.DrawerRight
	wiki_chat_sheet.Size = 420
	wiki_chat_body := inputs.NewContainer("wiki-chat-body")
	catalog.ApplyVariant(wiki_chat_body, "Container", "Plain")
	wiki_chat_body.SetLayout(layout.NewVerticalLayout(0))
	wiki_chat_body.SetStretch(1, 1)
	wiki_chat_head := inputs.NewContainer("wiki-chat-head")
	catalog.ApplyVariant(wiki_chat_head, "Container", "Plain")
	wiki_chat_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_chat_head.SetLayoutCrossAlign(core.AlignCenter)
	wiki_chat_head.SetVisible(false)
	wiki_chat_head.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitMd), Top: theme.Active().Tokens.Space(theme.GapUnitTight), Right: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.GapUnitTight)}})
	wiki_chat_head.SetStretch(1, 0)
	wiki_chat_title := inputs.NewLabel("wiki-chat-title", "Ask the wiki")
	wiki_chat_title.Typography = theme.UITextStyleTitle
	wiki_chat_title.SetStretch(1, 0)
	wiki_chat_head.AddChild(wiki_chat_title)
	wiki_chat_close := inputs.NewButton("wiki-chat-close", "")
	catalog.ApplyVariant(wiki_chat_close, "Button", "Icon")
	wiki_chat_close.SetIconName("close")
	wiki_chat_close.SetTooltip("Back to the page")
	wiki_chat_head.AddChild(wiki_chat_close)
	wiki_chat_body.AddChild(wiki_chat_head)
	wiki_chat_slot := inputs.NewContainer("wiki-chat-slot")
	catalog.ApplyVariant(wiki_chat_slot, "Container", "Plain")
	wiki_chat_slot.SetLayout(layout.NewVerticalLayout(0))
	wiki_chat_slot.SetStretch(1, 1)
	wiki_chat_wait := inputs.NewEmptyState("wiki-chat-wait")
	wiki_chat_wait.SetTitle("Ask the wiki")
	wiki_chat_wait.SetHint("The chat is not available here.")
	wiki_chat_wait.SetStretch(1, 1)
	wiki_chat_slot.AddChild(wiki_chat_wait)
	wiki_chat_body.AddChild(wiki_chat_slot)
	wiki_chat_sheet.AddChild(wiki_chat_body)
	page.AddChild(wiki_chat_sheet)
	wiki_dialogs := newDialogShelf()
	wiki_new_dialog := dialogs.NewDialog("wiki-new-dialog")
	wiki_new_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_new_dialog.Title = "New page"
	wiki_new_dialog.MaxWidthVariant = dialogs.DialogMaxWidthXS
	wiki_new_where := inputs.NewLabel("wiki-new-where", "")
	wiki_new_where.Wrap = true
	wiki_new_dialog.AddChild(wiki_new_where)
	wiki_new_title := inputs.NewTextInput("wiki-new-title")
	wiki_new_title.SetLabel("Title")
	wiki_new_title.SetStretch(1, 0)
	wiki_new_dialog.AddChild(wiki_new_title)
	wiki_new_folder := inputs.NewCheckbox("wiki-new-folder", []string{"Make it a folder, with this as its page"})
	wiki_new_dialog.AddChild(wiki_new_folder)
	wiki_new_error := inputs.NewLabel("wiki-new-error", "")
	wiki_new_error.SetVisible(false)
	wiki_new_error.TextColor = theme.ColorValue{Token: "Error"}
	wiki_new_error.Wrap = true
	wiki_new_dialog.AddChild(wiki_new_error)
	wiki_new_actions := inputs.NewContainer("wiki-new-actions")
	catalog.ApplyVariant(wiki_new_actions, "Container", "Plain")
	wiki_new_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_new_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_new_spacer := inputs.NewSpacer("wiki-new-spacer")
	wiki_new_actions.AddChild(wiki_new_spacer)
	wiki_new_cancel := inputs.NewButton("wiki-new-cancel", "Cancel")
	catalog.ApplyVariant(wiki_new_cancel, "Button", "Text")
	wiki_new_actions.AddChild(wiki_new_cancel)
	wiki_new_ok := inputs.NewButton("wiki-new-ok", "Create")
	catalog.ApplyVariant(wiki_new_ok, "Button", "Filled")
	wiki_new_actions.AddChild(wiki_new_ok)
	wiki_new_dialog.AddChild(wiki_new_actions)
	wiki_dialogs.AddChild(wiki_new_dialog)
	wiki_edit_dialog := dialogs.NewDialog("wiki-edit-dialog")
	wiki_edit_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_edit_dialog.Title = "Edit in a draft"
	wiki_edit_dialog.MaxWidthVariant = dialogs.DialogMaxWidthXS
	wiki_edit_note := inputs.NewLabel("wiki-edit-note", "Published pages change only when a draft is published.")
	wiki_edit_note.Wrap = true
	wiki_edit_dialog.AddChild(wiki_edit_note)
	wiki_edit_pick := inputs.NewComboBox("wiki-edit-pick", []string{})
	wiki_edit_pick.SetLabel("Draft")
	wiki_edit_pick.SetStretch(1, 0)
	wiki_edit_dialog.AddChild(wiki_edit_pick)
	wiki_edit_name := inputs.NewTextInput("wiki-edit-name")
	wiki_edit_name.SetLabel("Name of the new draft")
	wiki_edit_name.SetStretch(1, 0)
	wiki_edit_dialog.AddChild(wiki_edit_name)
	wiki_edit_error := inputs.NewLabel("wiki-edit-error", "")
	wiki_edit_error.SetVisible(false)
	wiki_edit_error.TextColor = theme.ColorValue{Token: "Error"}
	wiki_edit_error.Wrap = true
	wiki_edit_dialog.AddChild(wiki_edit_error)
	wiki_edit_actions := inputs.NewContainer("wiki-edit-actions")
	catalog.ApplyVariant(wiki_edit_actions, "Container", "Plain")
	wiki_edit_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_edit_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_edit_spacer := inputs.NewSpacer("wiki-edit-spacer")
	wiki_edit_actions.AddChild(wiki_edit_spacer)
	wiki_edit_cancel := inputs.NewButton("wiki-edit-cancel", "Cancel")
	catalog.ApplyVariant(wiki_edit_cancel, "Button", "Text")
	wiki_edit_actions.AddChild(wiki_edit_cancel)
	wiki_edit_ok := inputs.NewButton("wiki-edit-ok", "Open draft")
	catalog.ApplyVariant(wiki_edit_ok, "Button", "Filled")
	wiki_edit_actions.AddChild(wiki_edit_ok)
	wiki_edit_dialog.AddChild(wiki_edit_actions)
	wiki_dialogs.AddChild(wiki_edit_dialog)
	wiki_ask_dialog := dialogs.NewDialog("wiki-ask-dialog")
	wiki_ask_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_ask_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	wiki_ask_body := inputs.NewLabel("wiki-ask-body", "")
	wiki_ask_body.Wrap = true
	wiki_ask_dialog.AddChild(wiki_ask_body)
	wiki_ask_actions := inputs.NewContainer("wiki-ask-actions")
	catalog.ApplyVariant(wiki_ask_actions, "Container", "Plain")
	wiki_ask_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_ask_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_ask_spacer := inputs.NewSpacer("wiki-ask-spacer")
	wiki_ask_actions.AddChild(wiki_ask_spacer)
	wiki_ask_cancel := inputs.NewButton("wiki-ask-cancel", "Cancel")
	catalog.ApplyVariant(wiki_ask_cancel, "Button", "Text")
	wiki_ask_actions.AddChild(wiki_ask_cancel)
	wiki_ask_other := inputs.NewButton("wiki-ask-other", "Discard")
	catalog.ApplyVariant(wiki_ask_other, "Button", "Text")
	wiki_ask_actions.AddChild(wiki_ask_other)
	wiki_ask_ok := inputs.NewButton("wiki-ask-ok", "OK")
	catalog.ApplyVariant(wiki_ask_ok, "Button", "Filled")
	wiki_ask_actions.AddChild(wiki_ask_ok)
	wiki_ask_dialog.AddChild(wiki_ask_actions)
	wiki_dialogs.AddChild(wiki_ask_dialog)
	wiki_find_dialog := dialogs.NewDialog("wiki-find-dialog")
	wiki_find_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_find_dialog.Title = "Find a page"
	wiki_find_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	wiki_find_query := inputs.NewTextInput("wiki-find-query")
	wiki_find_query.SetLabel("Title or address")
	wiki_find_query.SetStretch(1, 0)
	wiki_find_dialog.AddChild(wiki_find_query)
	wiki_find_list := inputs.NewTree("wiki-find-list")
	wiki_find_list.SuppressHierarchy = true
	wiki_find_list.SuppressHeader = true
	wiki_find_list.HideRoot = true
	wiki_find_list.OverflowY = inputs.OverflowAuto
	wiki_find_list.MinimalChrome = true
	wiki_find_list.SetStretch(1, 0)
	wiki_find_list.SetFixedSize(0, theme.Active().Tokens.Space(80))
	wiki_find_dialog.AddChild(wiki_find_list)
	wiki_find_note := inputs.NewLabel("wiki-find-note", "")
	wiki_find_note.Typography = theme.UITextStyleCaption
	wiki_find_dialog.AddChild(wiki_find_note)
	wiki_find_actions := inputs.NewContainer("wiki-find-actions")
	catalog.ApplyVariant(wiki_find_actions, "Container", "Plain")
	wiki_find_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_find_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_find_spacer := inputs.NewSpacer("wiki-find-spacer")
	wiki_find_actions.AddChild(wiki_find_spacer)
	wiki_find_close := inputs.NewButton("wiki-find-close", "Close")
	catalog.ApplyVariant(wiki_find_close, "Button", "Text")
	wiki_find_actions.AddChild(wiki_find_close)
	wiki_find_dialog.AddChild(wiki_find_actions)
	wiki_dialogs.AddChild(wiki_find_dialog)
	wiki_drafts_dialog := dialogs.NewDialog("wiki-drafts-dialog")
	wiki_drafts_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_drafts_dialog.Title = "Drafts"
	wiki_drafts_dialog.MaxWidthVariant = dialogs.DialogMaxWidthMD
	wiki_drafts_row := inputs.NewContainer("wiki-drafts-row")
	catalog.ApplyVariant(wiki_drafts_row, "Container", "Plain")
	wiki_drafts_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	wiki_drafts_row.SetStretch(1, 0)
	wiki_drafts_list := inputs.NewTree("wiki-drafts-list")
	wiki_drafts_list.SuppressHierarchy = true
	wiki_drafts_list.SuppressHeader = true
	wiki_drafts_list.HideRoot = true
	wiki_drafts_list.OverflowY = inputs.OverflowAuto
	wiki_drafts_list.MinimalChrome = true
	wiki_drafts_list.SetFixedSize(theme.Active().Tokens.Space(65), theme.Active().Tokens.Space(110))
	wiki_drafts_row.AddChild(wiki_drafts_list)
	wiki_drafts_side := inputs.NewContainer("wiki-drafts-side")
	catalog.ApplyVariant(wiki_drafts_side, "Container", "Plain")
	wiki_drafts_side.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_drafts_side.OverflowY = inputs.OverflowAuto
	wiki_drafts_side.SetFixedSize(theme.Active().Tokens.Space(120), theme.Active().Tokens.Space(110))
	wiki_drafts_note := inputs.NewLabel("wiki-drafts-note", "")
	wiki_drafts_note.Wrap = true
	wiki_drafts_side.AddChild(wiki_drafts_note)
	wiki_drafts_view := inputs.NewContainer("wiki-drafts-view")
	catalog.ApplyVariant(wiki_drafts_view, "Container", "Plain")
	wiki_drafts_view.SetLayout(layout.NewVerticalLayout(0))
	wiki_drafts_view.SetStretch(1, 0)
	wiki_drafts_side.AddChild(wiki_drafts_view)
	wiki_drafts_row.AddChild(wiki_drafts_side)
	wiki_drafts_dialog.AddChild(wiki_drafts_row)
	wiki_drafts_actions := inputs.NewContainer("wiki-drafts-actions")
	catalog.ApplyVariant(wiki_drafts_actions, "Container", "Plain")
	wiki_drafts_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_drafts_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_drafts_spacer := inputs.NewSpacer("wiki-drafts-spacer")
	wiki_drafts_actions.AddChild(wiki_drafts_spacer)
	wiki_drafts_close := inputs.NewButton("wiki-drafts-close", "Close")
	catalog.ApplyVariant(wiki_drafts_close, "Button", "Text")
	wiki_drafts_actions.AddChild(wiki_drafts_close)
	wiki_drafts_dialog.AddChild(wiki_drafts_actions)
	wiki_dialogs.AddChild(wiki_drafts_dialog)
	wiki_history_dialog := dialogs.NewDialog("wiki-history-dialog")
	wiki_history_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_history_dialog.Title = "Page history"
	wiki_history_dialog.MaxWidthVariant = dialogs.DialogMaxWidthLG
	wiki_history_row := inputs.NewContainer("wiki-history-row")
	catalog.ApplyVariant(wiki_history_row, "Container", "Plain")
	wiki_history_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	wiki_history_row.SetStretch(1, 0)
	wiki_history_list := inputs.NewTree("wiki-history-list")
	wiki_history_list.SuppressHierarchy = true
	wiki_history_list.SuppressHeader = true
	wiki_history_list.HideRoot = true
	wiki_history_list.OverflowY = inputs.OverflowAuto
	wiki_history_list.MinimalChrome = true
	wiki_history_list.SetFixedSize(theme.Active().Tokens.Space(80), theme.Active().Tokens.Space(120))
	wiki_history_row.AddChild(wiki_history_list)
	wiki_history_side := inputs.NewContainer("wiki-history-side")
	catalog.ApplyVariant(wiki_history_side, "Container", "Plain")
	wiki_history_side.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_history_side.OverflowY = inputs.OverflowAuto
	wiki_history_side.SetFixedSize(theme.Active().Tokens.Space(140), theme.Active().Tokens.Space(120))
	wiki_history_note := inputs.NewLabel("wiki-history-note", "")
	wiki_history_note.Wrap = true
	wiki_history_side.AddChild(wiki_history_note)
	wiki_history_view := inputs.NewContainer("wiki-history-view")
	catalog.ApplyVariant(wiki_history_view, "Container", "Plain")
	wiki_history_view.SetLayout(layout.NewVerticalLayout(0))
	wiki_history_view.SetStretch(1, 0)
	wiki_history_side.AddChild(wiki_history_view)
	wiki_history_row.AddChild(wiki_history_side)
	wiki_history_dialog.AddChild(wiki_history_row)
	wiki_history_actions := inputs.NewContainer("wiki-history-actions")
	catalog.ApplyVariant(wiki_history_actions, "Container", "Plain")
	wiki_history_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_history_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_history_spacer := inputs.NewSpacer("wiki-history-spacer")
	wiki_history_actions.AddChild(wiki_history_spacer)
	wiki_history_close := inputs.NewButton("wiki-history-close", "Close")
	catalog.ApplyVariant(wiki_history_close, "Button", "Text")
	wiki_history_actions.AddChild(wiki_history_close)
	wiki_history_dialog.AddChild(wiki_history_actions)
	wiki_dialogs.AddChild(wiki_history_dialog)
	wiki_sign_dialog := dialogs.NewDialog("wiki-sign-dialog")
	wiki_sign_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_sign_dialog.Title = "Signatures"
	wiki_sign_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	wiki_sign_note := inputs.NewLabel("wiki-sign-note", "")
	wiki_sign_note.Wrap = true
	wiki_sign_dialog.AddChild(wiki_sign_note)
	wiki_sign_view := inputs.NewContainer("wiki-sign-view")
	catalog.ApplyVariant(wiki_sign_view, "Container", "Plain")
	wiki_sign_view.SetLayout(layout.NewVerticalLayout(0))
	wiki_sign_view.SetStretch(1, 0)
	wiki_sign_dialog.AddChild(wiki_sign_view)
	wiki_sign_actions := inputs.NewContainer("wiki-sign-actions")
	catalog.ApplyVariant(wiki_sign_actions, "Container", "Plain")
	wiki_sign_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	wiki_sign_actions.SetStyle(&render.Style{Padding: render.Box{Top: theme.Active().Tokens.Space(theme.InsetUnitSm), Bottom: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	wiki_sign_spacer := inputs.NewSpacer("wiki-sign-spacer")
	wiki_sign_actions.AddChild(wiki_sign_spacer)
	wiki_sign_stop := inputs.NewButton("wiki-sign-stop", "Stop waiting")
	catalog.ApplyVariant(wiki_sign_stop, "Button", "Text")
	wiki_sign_stop.SetVisible(false)
	wiki_sign_actions.AddChild(wiki_sign_stop)
	wiki_sign_close := inputs.NewButton("wiki-sign-close", "Close")
	catalog.ApplyVariant(wiki_sign_close, "Button", "Text")
	wiki_sign_actions.AddChild(wiki_sign_close)
	wiki_sign_dialog.AddChild(wiki_sign_actions)
	wiki_dialogs.AddChild(wiki_sign_dialog)
	page.AddChild(wiki_dialogs)

	// Wires
	wiki_chat_close.SubscribeClicked(func() { page.toggleChat() })
	wiki_new_title.SubscribeSubmitted(func() { page.createPage() })
	wiki_new_cancel.SubscribeClicked(func() { page.closeNew() })
	wiki_new_ok.SubscribeClicked(func() { page.createPage() })
	wiki_edit_pick.SubscribeChanged(func(_ inputs.ComboChangeEvent) { page.editPickChanged() })
	wiki_edit_name.SubscribeSubmitted(func() { page.startEditing() })
	wiki_edit_cancel.SubscribeClicked(func() { page.closeEdit() })
	wiki_edit_ok.SubscribeClicked(func() { page.startEditing() })
	wiki_ask_dialog.SubscribeDismissed(func() { page.askDismissed() })
	wiki_ask_cancel.SubscribeClicked(func() { page.closeAsk() })
	wiki_ask_other.SubscribeClicked(func() { page.askAnswer(false) })
	wiki_ask_ok.SubscribeClicked(func() { page.askAnswer(true) })
	wiki_find_query.SubscribeChanged(func(v string) { page.findPages(v) })
	wiki_find_list.SubscribeRowClicked(func(v inputs.RowActivated) { page.openFound(v) })
	wiki_find_list.SubscribeActivated(func(v inputs.RowActivated) { page.openFound(v) })
	wiki_drafts_list.SubscribeSelectionChanged(func(v *inputs.TreeNode) { page.draftPicked(v) })
	wiki_history_list.SubscribeSelectionChanged(func(v *inputs.TreeNode) { page.revisionPicked(v) })
	wiki_find_close.SubscribeClicked(func() { page.closeDialog("wiki-find-dialog") })
	wiki_drafts_close.SubscribeClicked(func() { page.closeDialog("wiki-drafts-dialog") })
	wiki_history_close.SubscribeClicked(func() { page.closeDialog("wiki-history-dialog") })
	wiki_sign_stop.SubscribeClicked(func() { page.stopSigning() })
	wiki_sign_close.SubscribeClicked(func() { page.closeDialog("wiki-sign-dialog") })
}
