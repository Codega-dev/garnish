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
func (trainingWithdrawn *TrainingWithdrawn) Build() {
	trainingWithdrawn.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingWithdrawn.SetStretch(1, 1)
	stage_withdrawn := inputs.NewCard("stage-withdrawn")
	catalog.ApplyVariant(stage_withdrawn, "Card", "Outlined")
	stage_withdrawn.SetStretch(1, 1)
	withdrawn_unreached := inputs.NewLabel("withdrawn-unreached", "Not reached.")
	withdrawn_unreached.SetSelectable(true)
	stage_withdrawn.AddChild(withdrawn_unreached)
	withdrawn_reason := inputs.NewLabel("withdrawn-reason", "")
	withdrawn_reason.SetSelectable(true)
	withdrawn_reason.SetVisible(false)
	stage_withdrawn.AddChild(withdrawn_reason)
	trainingWithdrawn.AddChild(stage_withdrawn)
}
