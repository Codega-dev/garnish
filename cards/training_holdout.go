package cards

import (
	"fmt"
	"sort"

	"example.com/garnish/app/runsfeed"
	"example.com/garnish/app/trainingdata"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingHoldout is the holdout step of the Training page's Stepper: the
// document-partitioned split, train and holdout rows per stratum as the
// page's runsfeed.CorpusSource pages them. Floor and Ceiling narrow the grid
// to the strata whose train count lies between them (0 leaves a bound off);
// the bounds belong to this card, so it binds a mirror of the page's source
// (SetGrid) and the other cards' grids are untouched. Its chrome is defined
// in training_holdout.glimmer.go (Build), which declares the anatomy's
// Outlined stage-holdout Card with its body children added through AddChild
// and its buttons as the actions row (Card routes AddChild to its body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** the train-mix warning reads the files' composition (the
// spread of the strata's shares of the train rows), never a score: no model
// has scored anything when the split happens.
type TrainingHoldout struct {
	*core.BaseWidget

	card *inputs.Card

	run    runsfeed.Run
	corpus runsfeed.Corpus
	scores []runsfeed.Score
	// grid is this card's mirror of the page's source, nil until SetGrid.
	grid *runsfeed.CorpusSource
}

// NewTrainingHoldout constructs the card: runs Build() to install the
// designed tree and wires the two filters.
func NewTrainingHoldout() *TrainingHoldout {
	c := &TrainingHoldout{BaseWidget: core.NewBaseWidget("training-holdout")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-holdout").(*inputs.Card)
	for _, id := range []string{"strata-floor", "strata-ceiling"} {
		if n, ok := core.FindByID(c, id).(*inputs.NumberInput); ok {
			n.Min, n.Step = 0, 1
			n.SubscribeChanged(func(float64) { c.applyBounds() })
		}
	}
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// SetGrid binds the strata grid to a mirror of the page's corpus source, the
// mirror the floor and ceiling narrow.
func (c *TrainingHoldout) SetGrid(src *runsfeed.CorpusSource) {
	if src == nil {
		return
	}
	c.grid = src.Filtered()
	c.applyBounds()
	bindGrid(treeByID(c, "strata-table"), c.grid)
	c.render()
}

// SetCorpus gives the card the per-stratum counts of the run's dataset and
// holdout files.
func (c *TrainingHoldout) SetCorpus(corpus runsfeed.Corpus) {
	c.corpus = corpus
	c.render()
}

// Refill refills the card from the run ticket and its holdout scores. Once a
// model has scored, the scored cells' row counts are the authoritative
// holdout counts; before that, and for a run whose holdout file is not on
// disk, the files are the evidence.
func (c *TrainingHoldout) Refill(run runsfeed.Run, scores []runsfeed.Score, _ int) {
	c.run, c.scores = run, scores
	c.render()
}

// bound reads a filter's value; 0 is no bound.
func (c *TrainingHoldout) bound(id string) int {
	if n, ok := core.FindByID(c, id).(*inputs.NumberInput); ok {
		return int(n.Value())
	}
	return 0
}

// applyBounds narrows the grid to the strata between the floor and the
// ceiling.
func (c *TrainingHoldout) applyBounds() {
	if c.grid != nil {
		c.grid.SetTrainBounds(c.bound("strata-floor"), c.bound("strata-ceiling"))
	}
}

func (c *TrainingHoldout) render() {
	reached := c.run.Reached("holdout")
	gate(c, "holdout", reached, "holdout-split", "strata-table", "strata-bounds", "guard-contract")
	if !reached {
		setAlert(alertByID(c, "train-mix-alert"), false, inputs.NoticeWarning, "")
		return
	}

	scored := runsfeed.HoldoutByStratum(c.scores)
	holdout := map[string]int{}
	holdoutKnown := c.corpus.HoldoutOK || len(scored) > 0
	for _, h := range runsfeed.ByStratum(c.corpus.Holdout) {
		holdout[runsfeed.StratumKey(h.Family, h.Stratum)] = h.N
	}
	if !c.corpus.HoldoutOK {
		for key, n := range scored {
			holdout[key] = n
		}
	}
	// A run whose dataset file is not on disk still has its scored strata.
	train := runsfeed.ByStratum(c.corpus.Train)
	trainKnown := c.corpus.TrainOK
	if !trainKnown && len(scored) > 0 {
		for _, key := range sortedStrata(scored) {
			train = append(train, trainingdata.StratumCount{Stratum: key, N: -1})
		}
	}

	split := absent
	if holdoutKnown && trainKnown {
		covered := 0
		for _, tr := range train {
			if holdout[runsfeed.StratumKey(tr.Family, tr.Stratum)] > 0 {
				covered++
			}
		}
		total := 0
		for _, n := range holdout {
			total += n
		}
		split = fmt.Sprintf("Train %d · Holdout %d · Strata covered %d of %d", runsfeed.Total(train), total, covered, len(train))
	}
	setChip(chipByID(c, "holdout-split"), split)

	gap, ok := runsfeed.TrainMixGap(c.corpus.Train)
	warn := c.corpus.TrainOK && ok && gap > runsfeed.TrainMixGapPoints
	setAlert(alertByID(c, "train-mix-alert"), warn, inputs.NoticeWarning,
		fmt.Sprintf("The train rows are uneven across strata: the largest and smallest strata differ by %.1f points of the whole. No model has scored yet, so this spread is the gap to read.", gap))
}

// sortedStrata lists a stratum map's keys in order (the scored cells' keys
// are already family/stratum, so they stand as the entry's stratum).
func sortedStrata(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
