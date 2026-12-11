package cards

import (
	"fmt"
	"strings"

	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingComparing is the comparing step of the Training page's Stepper:
// the base and tuned models graded on the same holdout, family by family and
// stratum by stratum as the page's runsfeed.CorpusSource pages them
// (SetGrid), with the paired McNemar verdict over the same items. Its chrome
// is defined in training_comparing.glimmer.go (Build), which declares the
// anatomy's Outlined stage-comparing Card with its body children added
// through AddChild and its buttons as the actions row (Card routes AddChild
// to its body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** the grid joins the two sides by stratum; a stratum scored on
// one side only shows "—" for the other and no delta.
// **invariant:** the weak-test warning shows only when the McNemar discordant
// count is recorded and under 20: below that the test cannot separate two
// models, and "not significant" is not "equal".
type TrainingComparing struct {
	*core.BaseWidget

	card *inputs.Card
}

// NewTrainingComparing constructs the card: runs Build() to install the
// designed tree.
func NewTrainingComparing() *TrainingComparing {
	c := &TrainingComparing{BaseWidget: core.NewBaseWidget("training-comparing")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-comparing").(*inputs.Card)
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// SetGrid binds the comparison grid to the page's corpus source.
func (c *TrainingComparing) SetGrid(src inputs.DataSource) {
	bindGrid(treeByID(c, "compare-table"), src)
}

// Refill refills the card from the run ticket and its holdout scores.
func (c *TrainingComparing) Refill(run runsfeed.Run, scores []runsfeed.Score, _ int) {
	reached := run.Reached("comparing")
	gate(c, "comparing", reached, "compare-chips", "compare-table", "mcnemar-line")
	if !reached {
		setAlert(alertByID(c, "weak-alert"), false, inputs.NoticeWarning, "")
		return
	}

	var parts []string
	micro, ok1 := runsfeed.Micro(scores, runsfeed.SideTuned)
	macro, ok2 := runsfeed.Macro(scores, runsfeed.SideTuned)
	switch {
	case ok1 && ok2:
		parts = append(parts, fmt.Sprintf("tuned micro %.3f · macro %.3f", micro, macro))
	case run.TunedScore != nil:
		parts = append(parts, "tuned mean score "+score3(run.TunedScore))
	}
	if worst, ok := runsfeed.Worst(scores, runsfeed.SideTuned); ok {
		parts = append(parts, fmt.Sprintf("worst %s/%s %.3f", worst.Family, worst.Stratum, worst.Accuracy))
	} else if run.WorstClass != nil && run.WorstClassAccuracy != nil {
		parts = append(parts, fmt.Sprintf("worst %s %.3f", *run.WorstClass, *run.WorstClassAccuracy))
	}
	chips := absent
	if len(parts) > 0 {
		chips = strings.Join(parts, " · ")
	}
	setChip(chipByID(c, "compare-chips"), chips)

	line := "McNemar: " + absent
	discordant := run.DataFloat("mcnemar", "discordant")
	if p := run.DataFloat("mcnemar", "p"); p != nil && discordant != nil {
		line = fmt.Sprintf("McNemar: %d discordant items · p ≈ %.2f", int(*discordant), *p)
	} else if discordant != nil {
		line = fmt.Sprintf("McNemar: %d discordant items · p %s", int(*discordant), absent)
	}
	setLabelText(labelByID(c, "mcnemar-line"), line)

	weak := discordant != nil && *discordant < runsfeed.WeakDiscordant
	body := ""
	if weak {
		body = fmt.Sprintf("%d discordant items cannot separate these two models. \"Not significant\" is not \"equal\": a change is never waved through by a test too weak to object.", int(*discordant))
	}
	setAlert(alertByID(c, "weak-alert"), weak, inputs.NoticeWarning, body)
}
