package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (trainingAdopting *TrainingAdopting) Build() {
	trainingAdopting.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingAdopting.SetStretch(1, 1)
	stage_adopting := inputs.NewCard("stage-adopting")
	catalog.ApplyVariant(stage_adopting, "Card", "Outlined")
	stage_adopting.SetStretch(1, 1)
	adopting_unreached := inputs.NewLabel("adopting-unreached", "Not reached.")
	adopting_unreached.SetSelectable(true)
	stage_adopting.AddChild(adopting_unreached)
	adopt_table := inputs.NewTree("adopt-table")
	catalog.ApplyVariant(adopt_table, "Tree", "Table")
	adopt_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Item", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Value", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "OK", Resizable: true, Sortable: true}})
	adopt_table.SetVisible(false)
	adopt_table.OverflowY = inputs.OverflowAuto
	adopt_table.SetStretch(1, 1)
	stage_adopting.AddChild(adopt_table)
	adopt_fail := inputs.NewNotificationList("adopt-fail")
	catalog.ApplyVariant(adopt_fail, "NotificationList", "Stack")
	adopt_fail.MaxVisible = 1
	stage_adopting.AddChild(adopt_fail)
	adopt := inputs.NewButton("adopt", "Adopt")
	catalog.ApplyVariant(adopt, "Button", "Filled")
	adopt.SetVisible(false)
	next_arm := inputs.NewButton("next-arm", "Next arm")
	catalog.ApplyVariant(next_arm, "Button", "Outlined")
	next_arm.SetVisible(false)
	withdraw_adopting := inputs.NewButton("withdraw-adopting", "Withdraw")
	catalog.ApplyVariant(withdraw_adopting, "Button", "Text")
	withdraw_adopting.SetVisible(false)
	stage_adopting.SetActions(adopt, next_arm, withdraw_adopting)
	trainingAdopting.AddChild(stage_adopting)
}
