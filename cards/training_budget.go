package cards

import (
	"fmt"

	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingBudget is the budget step of the Training page's Stepper: the
// discriminating budget a run recorded, how many rows separate any two
// models, and the band that routes the run to training or mining. Its chrome
// is defined in training_budget.glimmer.go (Build), which declares the
// anatomy's Outlined stage-budget Card with its body children added through
// AddChild and its buttons as the actions row (Card routes AddChild to its
// body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** the band is derived from the recorded separating count and
// the two thresholds the rule box states (80 adequate, fewer than 20 weak);
// with no count recorded the card says so instead of picking a band.
type TrainingBudget struct {
	*core.BaseWidget

	card *inputs.Card
}

// NewTrainingBudget constructs the card: runs Build() to install the
// designed tree.
func NewTrainingBudget() *TrainingBudget {
	c := &TrainingBudget{BaseWidget: core.NewBaseWidget("training-budget")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-budget").(*inputs.Card)
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// Refill refills the card from the run ticket.
func (c *TrainingBudget) Refill(run runsfeed.Run, _ []runsfeed.Score, _ int) {
	reached := run.Reached("budget")
	gate(c, "budget", reached, "budget-chips", "budget-rule", "budget-route")
	if !reached {
		return
	}
	b := runsfeed.BudgetOf(run)
	chips := absent
	route := "No discriminating budget is recorded for this run."
	if b.Separating != nil {
		chips = fmt.Sprintf("separating %d · unmatched %s · %s", *b.Separating, countOrAbsent(b.Unmatched), b.Band)
		switch b.Band {
		case "adequate":
			route = "Adequate: the budget routes the run to training."
		case "weak":
			route = "Weak: the budget routes the run to mining, not to training."
		default:
			route = "Between the two bands: the budget stage decides between training and mining."
		}
	}
	setChip(chipByID(c, "budget-chips"), chips)
	setLabelText(labelByID(c, "budget-route"), route)
}

func countOrAbsent(n *int) string {
	if n == nil {
		return absent
	}
	return count(*n)
}
