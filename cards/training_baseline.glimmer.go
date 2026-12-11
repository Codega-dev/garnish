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
func (trainingBaseline *TrainingBaseline) Build() {
	trainingBaseline.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingBaseline.SetStretch(1, 1)
	stage_baseline := inputs.NewCard("stage-baseline")
	catalog.ApplyVariant(stage_baseline, "Card", "Outlined")
	stage_baseline.SetStretch(1, 1)
	baseline_unreached := inputs.NewLabel("baseline-unreached", "Not reached.")
	baseline_unreached.SetSelectable(true)
	stage_baseline.AddChild(baseline_unreached)
	baseline_chips := inputs.NewChip("baseline-chips", "")
	catalog.ApplyVariant(baseline_chips, "Chip", "Outlined")
	baseline_chips.SetVisible(false)
	stage_baseline.AddChild(baseline_chips)
	baseline_table := inputs.NewTree("baseline-table")
	catalog.ApplyVariant(baseline_table, "Tree", "Table")
	baseline_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Resizable: true}, inputs.TreeColumn{Title: "Train", Resizable: true}, inputs.TreeColumn{Title: "Holdout", Resizable: true}, inputs.TreeColumn{Title: "Base", Resizable: true}, inputs.TreeColumn{Title: "Tuned", Resizable: true}, inputs.TreeColumn{Title: "Change", Resizable: true}, inputs.TreeColumn{Title: "Macro", Resizable: true}})
	baseline_table.SetVisible(false)
	baseline_table.OverflowY = inputs.OverflowAuto
	baseline_table.SetStretch(1, 1)
	stage_baseline.AddChild(baseline_table)
	baseline_route := inputs.NewLabel("baseline-route", "If the gap is too wide the run routes back to spec or generating.")
	baseline_route.SetSelectable(true)
	baseline_route.SetVisible(false)
	stage_baseline.AddChild(baseline_route)
	trainingBaseline.AddChild(stage_baseline)
}
