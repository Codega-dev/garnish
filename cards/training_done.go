package cards

import (
	"fmt"
	"strings"

	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingDone is the done step of the Training page's Stepper: the
// signed-off outcome of an adopted run, the model directory and the scores
// it was adopted on. Its chrome is defined in training_done.glimmer.go
// (Build), which declares the anatomy's Outlined stage-done Card with its
// body children added through AddChild and its buttons as the actions row
// (Card routes AddChild to its body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** only the parts of the summary the ticket records are shown;
// a score the run never recorded is left out, not written as zero.
type TrainingDone struct {
	*core.BaseWidget

	card *inputs.Card
}

// NewTrainingDone constructs the card: runs Build() to install the designed
// tree.
func NewTrainingDone() *TrainingDone {
	c := &TrainingDone{BaseWidget: core.NewBaseWidget("training-done")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-done").(*inputs.Card)
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// Refill refills the card from the run ticket.
func (c *TrainingDone) Refill(run runsfeed.Run, _ []runsfeed.Score, _ int) {
	reached := run.Reached("done")
	gate(c, "done", reached, "done-summary")
	if !reached {
		return
	}
	parts := []string{"model " + dash(run.OutDir)}
	if run.TunedScore != nil {
		parts = append(parts, "tuned mean score "+score3(run.TunedScore))
	}
	if run.WorstClass != nil && run.WorstClassAccuracy != nil {
		parts = append(parts, fmt.Sprintf("worst %s %.3f", *run.WorstClass, *run.WorstClassAccuracy))
	}
	setChip(chipByID(c, "done-summary"), strings.Join(parts, " · "))
}
