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
func (trainingPlanning *TrainingPlanning) Build() {
	trainingPlanning.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingPlanning.SetStretch(1, 1)
	stage_planning := inputs.NewCard("stage-planning")
	catalog.ApplyVariant(stage_planning, "Card", "Outlined")
	stage_planning.SetStretch(1, 1)
	planning_unreached := inputs.NewLabel("planning-unreached", "Not reached.")
	planning_unreached.SetSelectable(true)
	stage_planning.AddChild(planning_unreached)
	plan_busy := inputs.NewContainer("plan-busy")
	catalog.ApplyVariant(plan_busy, "Container", "Plain")
	plan_busy.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	plan_busy.SetVisible(false)
	plan_busy_text := inputs.NewLabel("plan-busy-text", "The planner is working on this run.")
	plan_busy_text.SetSelectable(true)
	plan_busy.AddChild(plan_busy_text)
	stage_planning.AddChild(plan_busy)
	plan_progress := inputs.NewProgressBar("plan-progress")
	plan_progress.SetVisible(false)
	plan_progress.Indeterminate = true
	stage_planning.AddChild(plan_progress)
	plan_table := inputs.NewTree("plan-table")
	catalog.ApplyVariant(plan_table, "Tree", "Table")
	plan_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Resizable: true}, inputs.TreeColumn{Title: "Train", Resizable: true}, inputs.TreeColumn{Title: "Holdout", Resizable: true}, inputs.TreeColumn{Title: "Base", Resizable: true}, inputs.TreeColumn{Title: "Tuned", Resizable: true}, inputs.TreeColumn{Title: "Change", Resizable: true}, inputs.TreeColumn{Title: "Macro", Resizable: true}})
	plan_table.SetVisible(false)
	plan_table.OverflowY = inputs.OverflowAuto
	plan_table.SetStretch(1, 1)
	stage_planning.AddChild(plan_table)
	plan_caps := inputs.NewChip("plan-caps", "")
	catalog.ApplyVariant(plan_caps, "Chip", "Outlined")
	plan_caps.SetVisible(false)
	stage_planning.AddChild(plan_caps)
	trainingPlanning.AddChild(stage_planning)
}
