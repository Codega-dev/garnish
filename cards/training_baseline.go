package cards

import (
	"fmt"

	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingBaseline is the baseline step of the Training page's Stepper: the
// base model graded on the holdout, overall (micro and macro) and per
// family, domain and stratum, as the page's runsfeed.CorpusSource pages them
// (SetGrid); the parents roll the strata up. Its chrome is defined in
// training_baseline.glimmer.go (Build), which declares the anatomy's
// Outlined stage-baseline Card with its body children added through AddChild
// and its buttons as the actions row (Card routes AddChild to its body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** a run with no scores recorded reads em dashes in the grid's
// Base column and the chip, never zeros.
type TrainingBaseline struct {
	*core.BaseWidget

	card *inputs.Card
}

// NewTrainingBaseline constructs the card: runs Build() to install the
// designed tree.
func NewTrainingBaseline() *TrainingBaseline {
	c := &TrainingBaseline{BaseWidget: core.NewBaseWidget("training-baseline")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-baseline").(*inputs.Card)
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// SetGrid binds the baseline grid to the page's corpus source.
func (c *TrainingBaseline) SetGrid(src inputs.DataSource) {
	bindGrid(treeByID(c, "baseline-table"), src)
}

// Refill refills the card from the run ticket and its holdout scores.
func (c *TrainingBaseline) Refill(run runsfeed.Run, scores []runsfeed.Score, _ int) {
	reached := run.Reached("baseline")
	gate(c, "baseline", reached, "baseline-chips", "baseline-table", "baseline-route")
	if !reached {
		return
	}
	chips := absent
	micro, ok1 := runsfeed.Micro(scores, runsfeed.SideBase)
	macro, ok2 := runsfeed.Macro(scores, runsfeed.SideBase)
	switch {
	case ok1 && ok2:
		chips = fmt.Sprintf("micro %.3f · macro %.3f", micro, macro)
	case run.BaselineScore != nil:
		chips = "mean score " + score3(run.BaselineScore)
	}
	setChip(chipByID(c, "baseline-chips"), chips)
}
