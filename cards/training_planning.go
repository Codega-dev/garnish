package cards

import (
	"fmt"

	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingPlanning is the planning step of the Training page's Stepper: the
// strata the planner works from, as the page's runsfeed.CorpusSource pages
// them (SetGrid), with the per-stratum row quotas it derives and its
// GPU-hours cap. The quotas are planning guesses, not gates, so they read in
// the caps chip rather than as a column that implies each stratum must meet
// them. Its chrome is defined in training_planning.glimmer.go (Build), which
// declares the anatomy's Outlined stage-planning Card with its body children
// added through AddChild and its buttons as the actions row (Card routes
// AddChild to its body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** the busy indicator shows only while the run is in planning;
// a planner that is not working has nothing to be busy about.
type TrainingPlanning struct {
	*core.BaseWidget

	card *inputs.Card

	run runsfeed.Run
}

// NewTrainingPlanning constructs the card: runs Build() to install the
// designed tree.
func NewTrainingPlanning() *TrainingPlanning {
	c := &TrainingPlanning{BaseWidget: core.NewBaseWidget("training-planning")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-planning").(*inputs.Card)
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// SetGrid binds the plan table to the page's corpus source.
func (c *TrainingPlanning) SetGrid(src inputs.DataSource) { bindGrid(treeByID(c, "plan-table"), src) }

// Refill refills the card from the run ticket.
func (c *TrainingPlanning) Refill(run runsfeed.Run, _ []runsfeed.Score, _ int) {
	c.run = run
	c.render()
}

func (c *TrainingPlanning) render() {
	reached := c.run.Reached("planning")
	gate(c, "planning", reached, "plan-table", "plan-caps")
	busy := reached && c.run.StateName == "planning"
	setShown(c, busy, "plan-busy", "plan-progress")
	if !reached {
		return
	}
	caps := absent
	if v := c.run.DataFloat("plan", "gpu_hours_cap"); v != nil {
		caps = fmt.Sprintf("%g", *v)
	}
	setChip(chipByID(c, "plan-caps"), fmt.Sprintf("Quota %s per stratum · GPU-hours cap %s", runsfeed.Quotas(c.run), caps))
}
