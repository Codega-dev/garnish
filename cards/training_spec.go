package cards

import (
	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingSpec is the spec step of the Training page's Stepper: the dataset
// a run was filed against, counted by family, domain and stratum, with the
// one human decision that starts automation. The grid is bound to the page's
// runsfeed.CorpusSource (SetGrid), so a family row expands to its domains
// and strata. The quotas planning derives are editable before Accept spec
// once the owner plugin takes them, but their controls are a later design
// round: this card's anatomy has none yet. Its chrome is defined in
// training_spec.glimmer.go (Build), which declares the anatomy's Outlined
// stage-spec Card with its body children added through AddChild and its
// buttons as the actions row (Card routes AddChild to its body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** Accept spec and Withdraw show only while the run is in spec,
// the only state the two edges leave; elsewhere they could not act, so they
// are not drawn.
type TrainingSpec struct {
	*core.BaseWidget

	card *inputs.Card

	run    runsfeed.Run
	corpus runsfeed.Corpus
	// note is the base text of the spec note, kept so the card can add
	// to it and take the addition away again.
	note string
	// onTransition raises a decision as the workflow state it targets.
	onTransition func(target string)
}

// NewTrainingSpec constructs the card: runs Build() to install the designed
// tree and wires the two decisions.
func NewTrainingSpec() *TrainingSpec {
	c := &TrainingSpec{BaseWidget: core.NewBaseWidget("training-spec")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-spec").(*inputs.Card)
	c.note = "No automation runs before a human accepts this spec."
	if b := buttonByID(c, "accept-spec"); b != nil {
		b.SubscribeClicked(func() { c.raise("planning") })
	}
	if b := buttonByID(c, "withdraw-spec"); b != nil {
		b.SubscribeClicked(func() { c.raise("withdrawn") })
	}
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// SetOnTransition sets the handler the two decisions call with the workflow
// state they target.
func (c *TrainingSpec) SetOnTransition(fn func(target string)) { c.onTransition = fn }

func (c *TrainingSpec) raise(target string) {
	if c.onTransition != nil {
		c.onTransition(target)
	}
}

// SetGrid binds the spec grid to the page's corpus source.
func (c *TrainingSpec) SetGrid(src inputs.DataSource) { bindGrid(treeByID(c, "spec-grid"), src) }

// SetCorpus gives the card the run's file counts; the grid reads them through
// its source, so the card keeps them only to say when the dataset file is not
// on disk.
func (c *TrainingSpec) SetCorpus(corpus runsfeed.Corpus) {
	c.corpus = corpus
	c.render()
}

// Refill refills the card from the run ticket. The spec step is reached by
// every run; the scores and the Labels count are not its evidence.
func (c *TrainingSpec) Refill(run runsfeed.Run, _ []runsfeed.Score, _ int) {
	c.run = run
	c.render()
}

func (c *TrainingSpec) render() {
	reached := c.run.Reached("spec")
	gate(c, "spec", reached, "spec-grid", "spec-note")
	inSpec := reached && c.run.StateName == "spec"
	setShown(c, inSpec, "accept-spec", "withdraw-spec")
	if !reached {
		return
	}
	// An empty source draws an empty grid, so the note says why.
	body := c.note
	if !c.corpus.TrainOK {
		body += " The dataset file is not on disk, so there are no strata to count."
	}
	if a := alertByID(c, "spec-note"); a != nil {
		a.SetBody(body)
	}
}
