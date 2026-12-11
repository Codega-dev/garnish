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
func (trainingGenerating *TrainingGenerating) Build() {
	trainingGenerating.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingGenerating.SetStretch(1, 1)
	stage_generating := inputs.NewCard("stage-generating")
	catalog.ApplyVariant(stage_generating, "Card", "Outlined")
	stage_generating.SetStretch(1, 1)
	generating_unreached := inputs.NewLabel("generating-unreached", "Not reached.")
	generating_unreached.SetSelectable(true)
	stage_generating.AddChild(generating_unreached)
	coverage_table := inputs.NewTree("coverage-table")
	catalog.ApplyVariant(coverage_table, "Tree", "Table")
	coverage_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Resizable: true}, inputs.TreeColumn{Title: "Train", Resizable: true}, inputs.TreeColumn{Title: "Holdout", Resizable: true}, inputs.TreeColumn{Title: "Base", Resizable: true}, inputs.TreeColumn{Title: "Tuned", Resizable: true}, inputs.TreeColumn{Title: "Change", Resizable: true}, inputs.TreeColumn{Title: "Macro", Resizable: true}})
	coverage_table.SetVisible(false)
	coverage_table.OverflowY = inputs.OverflowAuto
	coverage_table.SetStretch(1, 1)
	stage_generating.AddChild(coverage_table)
	generating_note := inputs.NewNotificationList("generating-note")
	catalog.ApplyVariant(generating_note, "NotificationList", "Stack")
	generating_note.SetVisible(false)
	generating_note.MaxVisible = 1
	generating_note_notice := inputs.NewNotice("generating-note-notice", "This run generates nothing: coverage comes from the files on disk. It parks only on a stratum with no holdout rows; a stratum with no training rows is reported.")
	generating_note.AddNotice(generating_note_notice)
	stage_generating.AddChild(generating_note)
	trainingGenerating.AddChild(stage_generating)
}
