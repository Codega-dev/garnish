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
func (trainingHoldout *TrainingHoldout) Build() {
	trainingHoldout.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingHoldout.SetStretch(1, 1)
	stage_holdout := inputs.NewCard("stage-holdout")
	catalog.ApplyVariant(stage_holdout, "Card", "Outlined")
	stage_holdout.SetStretch(1, 1)
	holdout_unreached := inputs.NewLabel("holdout-unreached", "Not reached.")
	holdout_unreached.SetSelectable(true)
	stage_holdout.AddChild(holdout_unreached)
	holdout_split := inputs.NewChip("holdout-split", "")
	catalog.ApplyVariant(holdout_split, "Chip", "Outlined")
	holdout_split.SetVisible(false)
	stage_holdout.AddChild(holdout_split)
	train_mix_alert := inputs.NewNotificationList("train-mix-alert")
	catalog.ApplyVariant(train_mix_alert, "NotificationList", "Stack")
	train_mix_alert.MaxVisible = 1
	stage_holdout.AddChild(train_mix_alert)
	strata_table := inputs.NewTree("strata-table")
	catalog.ApplyVariant(strata_table, "Tree", "Table")
	strata_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Resizable: true}, inputs.TreeColumn{Title: "Train", Resizable: true}, inputs.TreeColumn{Title: "Holdout", Resizable: true}, inputs.TreeColumn{Title: "Base", Resizable: true}, inputs.TreeColumn{Title: "Tuned", Resizable: true}, inputs.TreeColumn{Title: "Change", Resizable: true}, inputs.TreeColumn{Title: "Macro", Resizable: true}})
	strata_table.SetVisible(false)
	strata_table.OverflowY = inputs.OverflowAuto
	strata_table.SetStretch(1, 1)
	stage_holdout.AddChild(strata_table)
	strata_bounds := inputs.NewContainer("strata-bounds")
	catalog.ApplyVariant(strata_bounds, "Container", "Plain")
	strata_bounds.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	strata_bounds.SetVisible(false)
	strata_floor := inputs.NewNumberInput("strata-floor")
	catalog.ApplyVariant(strata_floor, "NumberInput", "Outlined")
	strata_floor.SetLabel("Floor")
	strata_bounds.AddChild(strata_floor)
	strata_ceiling := inputs.NewNumberInput("strata-ceiling")
	catalog.ApplyVariant(strata_ceiling, "NumberInput", "Outlined")
	strata_ceiling.SetLabel("Ceiling")
	strata_bounds.AddChild(strata_ceiling)
	stage_holdout.AddChild(strata_bounds)
	guard_contract := inputs.NewContainer("guard-contract")
	catalog.ApplyVariant(guard_contract, "Container", "Outlined")
	guard_contract.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	guard_contract.SetVisible(false)
	guard_contract_text := inputs.NewLabel("guard-contract-text", "Guard contract: no document appears on both sides.")
	guard_contract_text.SetSelectable(true)
	guard_contract_text.Wrap = true
	guard_contract.AddChild(guard_contract_text)
	stage_holdout.AddChild(guard_contract)
	trainingHoldout.AddChild(stage_holdout)
}
