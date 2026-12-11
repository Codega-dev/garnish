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
func (trainingMining *TrainingMining) Build() {
	trainingMining.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingMining.SetStretch(1, 1)
	stage_mining := inputs.NewCard("stage-mining")
	catalog.ApplyVariant(stage_mining, "Card", "Outlined")
	stage_mining.SetStretch(1, 1)
	mining_unreached := inputs.NewLabel("mining-unreached", "Not reached.")
	mining_unreached.SetSelectable(true)
	stage_mining.AddChild(mining_unreached)
	mining_empty := inputs.NewLabel("mining-empty", "Not implemented in this pilot; parks with a comment.")
	mining_empty.SetSelectable(true)
	mining_empty.SetVisible(false)
	stage_mining.AddChild(mining_empty)
	trainingMining.AddChild(stage_mining)
}
