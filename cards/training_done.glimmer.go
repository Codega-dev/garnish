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
func (trainingDone *TrainingDone) Build() {
	trainingDone.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingDone.SetStretch(1, 1)
	stage_done := inputs.NewCard("stage-done")
	catalog.ApplyVariant(stage_done, "Card", "Outlined")
	stage_done.SetStretch(1, 1)
	done_unreached := inputs.NewLabel("done-unreached", "Not reached.")
	done_unreached.SetSelectable(true)
	stage_done.AddChild(done_unreached)
	done_summary := inputs.NewChip("done-summary", "")
	catalog.ApplyVariant(done_summary, "Chip", "Outlined")
	done_summary.SetVisible(false)
	stage_done.AddChild(done_summary)
	trainingDone.AddChild(stage_done)
}
