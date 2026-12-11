package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// configureDataModal wraps an already-configured wizard in openBindingWizard's
// modal shape and Shows it. Split out so gesture tests can stage the wizard
// (a different step, an unsynced combo) before the dialog opens.
func configureDataModal(ct *ConfigureData, host core.Widget, screenW, screenH int) *dialogs.Dialog {
	modal := dialogs.NewDialog("configure-data")
	modal.Title = "Configure data — grid"
	modal.MaxWidthVariant = dialogs.DialogMaxWidthMD
	modal.FullWidth = true
	modal.SetContent(ct)
	modal.SetParent(host)

	closeBtn := inputs.NewButton("configure-close", "")
	closeBtn.SetVariant(theme.ButtonIcon)
	closeBtn.SetFlat(true)
	closeBtn.SetIconName(theme.IconClose)
	closeBtn.SubscribeClicked(func() { modal.Close() })
	modal.AddHeaderAction(closeBtn)

	modal.Show(screenW, screenH)
	return modal
}
