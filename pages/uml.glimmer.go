// Edit this file visually:
//
//	GARNISH_OPEN=pages/uml.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/uml"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (uml_ *Uml) Build() {
	uml_.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	uml_.SetStretch(1, 1)
	uml_toolbar := core.NewBaseWidget("uml-toolbar")
	uml_toolbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	uml_preview := inputs.NewButton("uml-preview", "Preview")
	catalog.ApplyVariant(uml_preview, "Button", "Text")
	uml_toolbar.AddChild(uml_preview)
	uml_apply := inputs.NewButton("uml-apply", "Apply to server")
	catalog.ApplyVariant(uml_apply, "Button", "Outlined")
	uml_toolbar.AddChild(uml_apply)
	uml_auto_arrange := inputs.NewButton("uml-auto-arrange", "Auto arrange")
	catalog.ApplyVariant(uml_auto_arrange, "Button", "Text")
	uml_toolbar.AddChild(uml_auto_arrange)
	uml_dsl_status := inputs.NewLabel("uml-dsl-status", "")
	uml_toolbar.AddChild(uml_dsl_status)
	uml_.AddChild(uml_toolbar)
	uml_groups := inputs.NewContainer("uml-groups")
	catalog.ApplyVariant(uml_groups, "Container", "Plain")
	uml_groups.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	uml_groups.SetVisible(false)
	uml_.AddChild(uml_groups)
	uml_canvas := uml.NewDiagram("uml-canvas")
	uml_canvas.ShowGrid = true
	uml_canvas.SetStretch(1, 1)
	uml_empty_state := inputs.NewLabel("uml-empty-state", "Nothing shown yet. Pick a group above, or right-click a table to bring in what links to it.")
	uml_empty_state.SetVisible(false)
	uml_empty_state.Wrap = true
	uml_canvas.AddChild(uml_empty_state)
	uml_.AddChild(uml_canvas)
	uml_dialog := dialogs.NewDialog("uml-dialog")
	uml_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	uml_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	uml_dialog_msg := inputs.NewLabel("uml-dialog-msg", "")
	uml_dialog_msg.SetSelectable(true)
	uml_dialog_msg.Wrap = true
	uml_dialog_msg.SetMinSize(360, 0)
	uml_dialog.AddChild(uml_dialog_msg)
	uml_dialog_actions := inputs.NewContainer("uml-dialog-actions")
	uml_dialog_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	uml_dialog_actions.SetLayoutCrossAlign(core.AlignEnd)
	uml_dialog_spacer := inputs.NewSpacer("uml-dialog-spacer")
	uml_dialog_actions.AddChild(uml_dialog_spacer)
	uml_dialog_cancel := inputs.NewButton("uml-dialog-cancel", "Cancel")
	catalog.ApplyVariant(uml_dialog_cancel, "Button", "Text")
	uml_dialog_actions.AddChild(uml_dialog_cancel)
	uml_dialog_ok := inputs.NewButton("uml-dialog-ok", "")
	catalog.ApplyVariant(uml_dialog_ok, "Button", "Text")
	uml_dialog_ok.NormalStyle = &render.Style{TextColorToken: "token:Theme/Error"}
	uml_dialog_actions.AddChild(uml_dialog_ok)
	uml_dialog_close := inputs.NewButton("uml-dialog-close", "Close")
	catalog.ApplyVariant(uml_dialog_close, "Button", "Text")
	uml_dialog_actions.AddChild(uml_dialog_close)
	uml_dialog.AddChild(uml_dialog_actions)
	uml_.AddChild(uml_dialog)

	// Wires
	uml_dialog_cancel.SubscribeClicked(func() { uml_.umlDialogCancel() })
	uml_dialog_ok.SubscribeClicked(func() { uml_.umlDialogOk() })
	uml_dialog_close.SubscribeClicked(func() { uml_.umlDialogClose() })
}
