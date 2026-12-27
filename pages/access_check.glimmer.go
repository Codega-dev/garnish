// Edit this file visually:
//
//	GARNISH_OPEN=pages/access_check.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (accessCheck *AccessCheck) Build() {
	accessCheck.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	access_check_action := inputs.NewComboBox("access-check-action", []string{"view", "edit", "delete", "get live updates for", "run", "move", "assign", "change the owner of"})
	access_check_action.SortOptions = false
	access_check_action.SetLabel("Wants to")
	accessCheck.AddChild(access_check_action)
	access_check_what := inputs.NewComboBox("access-check-what", []string{})
	access_check_what.SetComboVariant(inputs.ComboFreeSolo)
	access_check_what.SetLabel("What")
	accessCheck.AddChild(access_check_what)
	access_check_group := inputs.NewComboBox("access-check-group", []string{})
	access_check_group.SetLabel("In group")
	accessCheck.AddChild(access_check_group)
	access_check_verdict := inputs.NewLabel("access-check-verdict", "Choose what to check.")
	access_check_verdict.Typography = theme.UITextStyleTitle
	access_check_verdict.Wrap = true
	accessCheck.AddChild(access_check_verdict)
	access_check_step1_title := inputs.NewLabel("access-check-step1-title", "1. Roles")
	access_check_step1_title.SetVisible(false)
	access_check_step1_title.Typography = theme.UITextStyleTitle
	accessCheck.AddChild(access_check_step1_title)
	access_check_step1 := inputs.NewLabel("access-check-step1", "")
	access_check_step1.SetVisible(false)
	access_check_step1.Wrap = true
	accessCheck.AddChild(access_check_step1)
	access_check_step2_title := inputs.NewLabel("access-check-step2-title", "2. Rules")
	access_check_step2_title.SetVisible(false)
	access_check_step2_title.Typography = theme.UITextStyleTitle
	accessCheck.AddChild(access_check_step2_title)
	access_check_step2 := inputs.NewLabel("access-check-step2", "")
	access_check_step2.SetVisible(false)
	access_check_step2.Wrap = true
	accessCheck.AddChild(access_check_step2)
	access_check_step3_title := inputs.NewLabel("access-check-step3-title", "3. Rows")
	access_check_step3_title.SetVisible(false)
	access_check_step3_title.Typography = theme.UITextStyleTitle
	accessCheck.AddChild(access_check_step3_title)
	access_check_step3 := inputs.NewLabel("access-check-step3", "")
	access_check_step3.SetVisible(false)
	access_check_step3.Wrap = true
	accessCheck.AddChild(access_check_step3)

	// Wires
	access_check_action.SubscribeChanged(func(v inputs.ComboChangeEvent) { accessCheck.onActionChanged(v) })
	access_check_what.SubscribeChanged(func(v inputs.ComboChangeEvent) { accessCheck.onWhatChanged(v) })
	access_check_group.SubscribeChanged(func(v inputs.ComboChangeEvent) { accessCheck.onGroupChanged(v) })
}
