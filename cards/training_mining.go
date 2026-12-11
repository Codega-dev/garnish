package cards

import (
	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingMining is the mining step of the Training page's Stepper: the
// route a run takes when its budget is exhausted. The pilot does not mine,
// so the step only says so while a run is parked in it. Its chrome is
// defined in training_mining.glimmer.go (Build), which declares the
// anatomy's Outlined stage-mining Card with its body children added through
// AddChild and its buttons as the actions row (Card routes AddChild to its
// body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** the step is reached only while the run is in mining; a run
// past it may or may not have taken the route and the ticket does not say.
type TrainingMining struct {
	*core.BaseWidget

	card *inputs.Card
}

// NewTrainingMining constructs the card: runs Build() to install the
// designed tree.
func NewTrainingMining() *TrainingMining {
	c := &TrainingMining{BaseWidget: core.NewBaseWidget("training-mining")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-mining").(*inputs.Card)
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// Refill refills the card from the run ticket.
func (c *TrainingMining) Refill(run runsfeed.Run, _ []runsfeed.Score, _ int) {
	gate(c, "mining", run.Reached("mining"), "mining-empty")
}
