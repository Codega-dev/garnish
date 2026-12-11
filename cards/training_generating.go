package cards

import (
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingGenerating is the generating step of the Training page's Stepper:
// which strata the run can report. The step generates nothing; it parks only
// on a stratum with no holdout rows, since such a stratum cannot be scored.
// A stratum with no training rows is reported, never parked: its holdout
// score is the evidence of how far the model generalises. The coverage grid
// is bound to the page's runsfeed.CorpusSource (SetGrid), Family → Domain →
// Stratum with train and holdout counts. Its chrome is defined in
// training_generating.glimmer.go (Build), which declares the anatomy's
// Outlined stage-generating Card with its body children added through
// AddChild and its buttons as the actions row (Card routes AddChild to its
// body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
type TrainingGenerating struct {
	*core.BaseWidget

	card *inputs.Card

	run    runsfeed.Run
	corpus runsfeed.Corpus
	// note is the designed body of the generating note, kept so the card
	// can add what the counts say to it.
	note string
}

// NewTrainingGenerating constructs the card: runs Build() to install the
// designed tree.
func NewTrainingGenerating() *TrainingGenerating {
	c := &TrainingGenerating{BaseWidget: core.NewBaseWidget("training-generating")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-generating").(*inputs.Card)
	if n := noteNotice(c); n != nil {
		c.note = n.Body
	}
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// SetGrid binds the coverage grid to the page's corpus source.
func (c *TrainingGenerating) SetGrid(src inputs.DataSource) {
	bindGrid(treeByID(c, "coverage-table"), src)
}

// SetCorpus gives the card the run's file counts; the grid reads them through
// the source, the note names the strata the holdout cannot score.
func (c *TrainingGenerating) SetCorpus(corpus runsfeed.Corpus) {
	c.corpus = corpus
	c.render()
}

// Refill refills the card from the run ticket.
func (c *TrainingGenerating) Refill(run runsfeed.Run, _ []runsfeed.Score, _ int) {
	c.run = run
	c.render()
}

func (c *TrainingGenerating) render() {
	reached := c.run.Reached("generating")
	gate(c, "generating", reached, "coverage-table", "generating-note")
	if !reached {
		return
	}
	n := noteNotice(c)
	if n == nil {
		return
	}
	body := c.note
	switch {
	case !c.corpus.TrainOK && !c.corpus.HoldoutOK:
		body += " The dataset and holdout files are not on disk, so there is no coverage to show."
	case !c.corpus.HoldoutOK:
		body += " The holdout file is not on disk, so no stratum can be scored yet."
	default:
		if empty := unscorable(c.corpus); len(empty) > 0 {
			body += fmt.Sprintf(" %d with no holdout rows: %s.", len(empty), strings.Join(empty, ", "))
		}
	}
	n.SetBody(body)
}

// noteNotice is the generating note's designed message: the Notice the
// .glimmer.go file authors inside the "generating-note" list. The card edits
// that notice rather than posting to the list, so the list never holds the
// designed copy and a second, posted message side by side.
func noteNotice(c *TrainingGenerating) *inputs.Notice {
	n, _ := core.FindByID(c, "generating-note-notice").(*inputs.Notice)
	return n
}

// unscorable names the strata, as family/stratum, that have training rows but
// no holdout rows, sorted: the ones the run cannot report.
func unscorable(corpus runsfeed.Corpus) []string {
	held := map[string]bool{}
	for _, h := range runsfeed.ByStratum(corpus.Holdout) {
		if h.N > 0 {
			held[runsfeed.StratumKey(h.Family, h.Stratum)] = true
		}
	}
	var out []string
	for _, s := range runsfeed.ByStratum(corpus.Train) {
		if k := runsfeed.StratumKey(s.Family, s.Stratum); !held[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
