package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (objectiveCard *ObjectiveCard) Build() {
	objectiveCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	objectiveCard.SetStretch(1, 0)
	objective_card := inputs.NewCard("objective-card")
	objective_card.Selectable = true
	objective_card.SetHeadline("Objective")
	objective_card.SetStretch(1, 1)
	objective_value := inputs.NewLabel("objective-value", "")
	objective_value.Typography = theme.UITextStyleSubtitle
	objective_card.AddChild(objective_value)
	objective_children := inputs.NewLabel("objective-children", "")
	objective_children.Typography = theme.UITextStyleCaption
	objective_card.AddChild(objective_children)
	objective_samples := charts.NewChart("objective-samples")
	catalog.ApplyVariant(objective_samples, "Chart", "TimeSeries")
	objective_samples.SetStretch(0, 1)
	objective_card.AddChild(objective_samples)
	objective_funnel := charts.NewChart("objective-funnel")
	catalog.ApplyVariant(objective_funnel, "Chart", "Flow")
	objective_funnel.SetStretch(0, 1)
	objective_card.AddChild(objective_funnel)
	objectiveCard.AddChild(objective_card)
}
