// Edit this file visually:
//
//	GARNISH_OPEN=pages/access_role_editor.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (accessRoleEditor *AccessRoleEditor) Build() {
	accessRoleEditor.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	accessRoleEditor.SetStretch(1, 1)
	editor_back := inputs.NewButton("editor-back", "Back to roles")
	catalog.ApplyVariant(editor_back, "Button", "Text")
	accessRoleEditor.AddChild(editor_back)
	editor_header := inputs.NewContainer("editor-header")
	editor_header.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	editor_title := inputs.NewLabel("editor-title", "")
	editor_title.Typography = theme.UITextStyleTitle
	editor_header.AddChild(editor_title)
	editor_chips := inputs.NewContainer("editor-chips")
	editor_chips.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	editor_chips.SetVisible(false)
	editor_header.AddChild(editor_chips)
	accessRoleEditor.AddChild(editor_header)
	editor_template := inputs.NewLabel("editor-template", "")
	editor_template.SetVisible(false)
	editor_template.Wrap = true
	accessRoleEditor.AddChild(editor_template)
	editor_readonly := inputs.NewLabel("editor-readonly", "")
	editor_readonly.SetVisible(false)
	editor_readonly.Wrap = true
	accessRoleEditor.AddChild(editor_readonly)
	editor_grid := inputs.NewContainer("editor-grid")
	editor_grid.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	editor_grid.SetVisible(false)
	editor_grid.SetStretch(1, 1)
	accessRoleEditor.AddChild(editor_grid)
	editor_detail := inputs.NewLabel("editor-detail", "")
	editor_detail.Wrap = true
	accessRoleEditor.AddChild(editor_detail)
	editor_switch := inputs.NewButtonGroup("editor-switch", 0)
	catalog.ApplyVariant(editor_switch, "ButtonGroup", "Segmented")
	editor_switch.AddButton("editor_switch_btn_0", "No rule")
	editor_switch.AddButton("editor_switch_btn_1", "Allow")
	editor_switch.AddButton("editor_switch_btn_2", "Deny")
	accessRoleEditor.AddChild(editor_switch)
	editor_conditional := inputs.NewLabel("editor-conditional", "This rule has a condition. It cannot be changed here yet.")
	editor_conditional.SetVisible(false)
	editor_conditional.Wrap = true
	accessRoleEditor.AddChild(editor_conditional)
	editor_summary := inputs.NewContainer("editor-summary")
	editor_summary.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	editor_summary.SetVisible(false)
	accessRoleEditor.AddChild(editor_summary)
	editor_status := inputs.NewLabel("editor-status", "")
	editor_status.Wrap = true
	accessRoleEditor.AddChild(editor_status)
	editor_error := inputs.NewLabel("editor-error", "")
	editor_error.Wrap = true
	accessRoleEditor.AddChild(editor_error)
	editor_actions := inputs.NewContainer("editor-actions")
	editor_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	editor_actions.SetLayoutCrossAlign(core.AlignEnd)
	editor_actions_spacer := inputs.NewSpacer("editor-actions-spacer")
	editor_actions.AddChild(editor_actions_spacer)
	editor_discard := inputs.NewButton("editor-discard", "Discard")
	catalog.ApplyVariant(editor_discard, "Button", "Text")
	editor_actions.AddChild(editor_discard)
	editor_save := inputs.NewButton("editor-save", "Save")
	catalog.ApplyVariant(editor_save, "Button", "Filled")
	editor_actions.AddChild(editor_save)
	accessRoleEditor.AddChild(editor_actions)

	// Wires
	editor_back.SubscribeClicked(func() { accessRoleEditor.goBack() })
	editor_switch.SubscribeChanged(func(v int) { accessRoleEditor.onSwitch(v) })
	editor_discard.SubscribeClicked(func() { accessRoleEditor.discard() })
	editor_save.SubscribeClicked(func() { accessRoleEditor.save() })
}
