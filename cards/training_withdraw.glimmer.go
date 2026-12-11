package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (trainingWithdraw *TrainingWithdraw) Build() {
	trainingWithdraw.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	withdraw_dialog := dialogs.NewDialog("withdraw-dialog")
	withdraw_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(4)))
	withdraw_dialog.Title = "Withdraw run"
	withdraw_reason_input := inputs.NewTextInput("withdraw-reason-input")
	catalog.ApplyVariant(withdraw_reason_input, "TextInput", "Outlined")
	withdraw_reason_input.SetHelperText("Kept on the run; the withdrawn step shows it.")
	withdraw_reason_input.SetLabel("Reason")
	withdraw_dialog.AddChild(withdraw_reason_input)
	withdraw_confirm := inputs.NewButton("withdraw-confirm", "Withdraw")
	catalog.ApplyVariant(withdraw_confirm, "Button", "Filled")
	withdraw_dialog.AddChild(withdraw_confirm)
	withdraw_cancel := inputs.NewButton("withdraw-cancel", "Cancel")
	catalog.ApplyVariant(withdraw_cancel, "Button", "Text")
	withdraw_dialog.AddChild(withdraw_cancel)
	trainingWithdraw.AddChild(withdraw_dialog)
}
