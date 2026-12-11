package cards

import (
	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingWithdrawn is the withdrawn step of the Training page's Stepper:
// the abandoned outcome of a withdrawn run, with the reason recorded so the
// next run does not repeat it. Its chrome is defined in
// training_withdrawn.glimmer.go (Build), which declares the anatomy's
// Outlined stage-withdrawn Card with its body children added through
// AddChild and its buttons as the actions row (Card routes AddChild to its
// body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** the step is reached only when the run is withdrawn; with no
// reason recorded it says so rather than inventing one.
type TrainingWithdrawn struct {
	*core.BaseWidget

	card *inputs.Card
}

// NewTrainingWithdrawn constructs the card: runs Build() to install the
// designed tree.
func NewTrainingWithdrawn() *TrainingWithdrawn {
	c := &TrainingWithdrawn{BaseWidget: core.NewBaseWidget("training-withdrawn")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-withdrawn").(*inputs.Card)
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// Refill refills the card from the run ticket.
func (c *TrainingWithdrawn) Refill(run runsfeed.Run, _ []runsfeed.Score, _ int) {
	reached := run.Reached("withdrawn")
	gate(c, "withdrawn", reached, "withdrawn-reason")
	if !reached {
		return
	}
	reason := run.DataString("withdrawn", "reason")
	if reason == "" {
		reason = "No reason was recorded for this withdrawal."
	}
	setLabelText(labelByID(c, "withdrawn-reason"), reason)
}
