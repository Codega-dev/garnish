// Edit this file visually:
//
//	GARNISH_OPEN=pages/access_person.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (accessPerson *AccessPerson) Build() {
	accessPerson.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	access_person_header := inputs.NewContainer("access-person-header")
	access_person_header.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	access_person_email := inputs.NewLabel("access-person-email", "")
	access_person_header.AddChild(access_person_email)
	access_person_chips := inputs.NewContainer("access-person-chips")
	access_person_chips.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	access_person_chips.SetVisible(false)
	access_person_kind := inputs.NewChip("access-person-kind", "")
	catalog.ApplyVariant(access_person_kind, "Chip", "Outlined")
	access_person_chips.AddChild(access_person_kind)
	access_person_state := inputs.NewChip("access-person-state", "")
	catalog.ApplyVariant(access_person_state, "Chip", "Outlined")
	access_person_chips.AddChild(access_person_state)
	access_person_header.AddChild(access_person_chips)
	accessPerson.AddChild(access_person_header)
	access_person_check := inputs.NewButton("access-person-check", "Check access")
	catalog.ApplyVariant(access_person_check, "Button", "Outlined")
	accessPerson.AddChild(access_person_check)
	access_person_access_title := inputs.NewLabel("access-person-access-title", "Access")
	access_person_access_title.Typography = theme.UITextStyleTitle
	accessPerson.AddChild(access_person_access_title)
	access_person_no_access := inputs.NewLabel("access-person-no-access", "Holds no role in any group.")
	access_person_no_access.SetVisible(false)
	accessPerson.AddChild(access_person_no_access)
	access_person_access := inputs.NewTree("access-person-access")
	access_person_access.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Group", Sizing: inputs.ColumnStretch, Resizable: true}, inputs.TreeColumn{Title: "Role", Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Title: "Source", Sizing: inputs.ColumnContent, Resizable: true}})
	access_person_access.SetVisible(false)
	access_person_access.SuppressHierarchy = true
	access_person_access.SuppressHeader = true
	access_person_access.HideRoot = true
	accessPerson.AddChild(access_person_access)
	access_person_signin_title := inputs.NewLabel("access-person-signin-title", "Sign-in")
	access_person_signin_title.Typography = theme.UITextStyleTitle
	accessPerson.AddChild(access_person_signin_title)
	access_person_signin := inputs.NewTree("access-person-signin")
	access_person_signin.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Sign-in", Sizing: inputs.ColumnStretch, Resizable: true}, inputs.TreeColumn{Title: "Details", Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Sizing: inputs.ColumnContent, HideTitle: true, CellType: "action", Align: inputs.ColumnAlignCenter}})
	access_person_signin.SetVisible(false)
	access_person_signin.SuppressHierarchy = true
	access_person_signin.SuppressHeader = true
	access_person_signin.HideRoot = true
	accessPerson.AddChild(access_person_signin)
	access_person_account_title := inputs.NewLabel("access-person-account-title", "Account")
	access_person_account_title.Typography = theme.UITextStyleTitle
	accessPerson.AddChild(access_person_account_title)
	access_person_account := inputs.NewContainer("access-person-account")
	access_person_account.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	access_person_status := inputs.NewLabel("access-person-status", "")
	access_person_status.Typography = theme.UITextStyleCaption
	access_person_account.AddChild(access_person_status)
	access_person_account_button := inputs.NewButton("access-person-account-button", "Disable account")
	catalog.ApplyVariant(access_person_account_button, "Button", "Outlined")
	access_person_account.AddChild(access_person_account_button)
	accessPerson.AddChild(access_person_account)
	access_person_confirm := dialogs.NewDialog("access-person-confirm")
	access_person_confirm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	access_person_confirm.Title = "Confirm"
	access_person_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	access_person_confirm_msg := inputs.NewLabel("access-person-confirm-msg", "")
	access_person_confirm_msg.Wrap = true
	access_person_confirm.AddChild(access_person_confirm_msg)
	access_person_confirm_actions := inputs.NewContainer("access-person-confirm-actions")
	access_person_confirm_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	access_person_confirm_actions.SetLayoutCrossAlign(core.AlignEnd)
	access_person_confirm_spacer := inputs.NewSpacer("access-person-confirm-spacer")
	access_person_confirm_actions.AddChild(access_person_confirm_spacer)
	access_person_confirm_cancel := inputs.NewButton("access-person-confirm-cancel", "Cancel")
	catalog.ApplyVariant(access_person_confirm_cancel, "Button", "Text")
	access_person_confirm_actions.AddChild(access_person_confirm_cancel)
	access_person_confirm_ok := inputs.NewButton("access-person-confirm-ok", "Confirm")
	catalog.ApplyVariant(access_person_confirm_ok, "Button", "Filled")
	access_person_confirm_actions.AddChild(access_person_confirm_ok)
	access_person_confirm.AddChild(access_person_confirm_actions)
	accessPerson.AddChild(access_person_confirm)
	access_person_check_dialog := dialogs.NewDialog("access-person-check-dialog")
	access_person_check_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	access_person_check_dialog.Title = "Check access"
	access_person_check_dialog.MaxWidthVariant = dialogs.DialogMaxWidthMD
	access_person_check_dialog.FullWidth = true
	access_check := NewAccessCheck()
	access_person_check_dialog.AddChild(access_check)
	access_person_check_actions := inputs.NewContainer("access-person-check-actions")
	access_person_check_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	access_person_check_actions.SetLayoutCrossAlign(core.AlignEnd)
	access_person_check_spacer := inputs.NewSpacer("access-person-check-spacer")
	access_person_check_actions.AddChild(access_person_check_spacer)
	access_person_check_close := inputs.NewButton("access-person-check-close", "Close")
	catalog.ApplyVariant(access_person_check_close, "Button", "Text")
	access_person_check_actions.AddChild(access_person_check_close)
	access_person_check_dialog.AddChild(access_person_check_actions)
	accessPerson.AddChild(access_person_check_dialog)

	// Wires
	access_person_signin.SubscribeRowAction(func(v inputs.RowActionEvent) { accessPerson.onKeyAction(v) })
	access_person_account_button.SubscribeClicked(func() { accessPerson.askToggleAccount() })
	access_person_confirm_cancel.SubscribeClicked(func() { accessPerson.cancelConfirm() })
	access_person_confirm_ok.SubscribeClicked(func() { accessPerson.confirmPending() })
	access_person_check.SubscribeClicked(func() { accessPerson.openCheck() })
	access_person_check_close.SubscribeClicked(func() { accessPerson.closeCheck() })
}
