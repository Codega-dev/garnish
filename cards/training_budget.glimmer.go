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
func (trainingBudget *TrainingBudget) Build() {
	trainingBudget.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingBudget.SetStretch(1, 1)
	stage_budget := inputs.NewCard("stage-budget")
	catalog.ApplyVariant(stage_budget, "Card", "Outlined")
	stage_budget.SetStretch(1, 1)
	budget_unreached := inputs.NewLabel("budget-unreached", "Not reached.")
	budget_unreached.SetSelectable(true)
	stage_budget.AddChild(budget_unreached)
	budget_chips := inputs.NewChip("budget-chips", "")
	catalog.ApplyVariant(budget_chips, "Chip", "Outlined")
	budget_chips.SetVisible(false)
	stage_budget.AddChild(budget_chips)
	budget_rule := inputs.NewContainer("budget-rule")
	catalog.ApplyVariant(budget_rule, "Container", "Outlined")
	budget_rule.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	budget_rule.SetVisible(false)
	budget_rule_text := inputs.NewLabel("budget-rule-text", "80 or more separating rows is adequate; fewer than 20 is weak.")
	budget_rule_text.SetSelectable(true)
	budget_rule_text.Wrap = true
	budget_rule.AddChild(budget_rule_text)
	stage_budget.AddChild(budget_rule)
	budget_route := inputs.NewLabel("budget-route", "")
	budget_route.SetSelectable(true)
	budget_route.SetVisible(false)
	budget_route.Wrap = true
	stage_budget.AddChild(budget_route)
	trainingBudget.AddChild(stage_budget)
}
