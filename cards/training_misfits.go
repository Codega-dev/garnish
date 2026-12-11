package cards

import (
	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingMisfits is the misfits step of the Training page's Stepper: the
// training rows the tuned model resists are relabelled to its prediction
// (the original kept), and the families that carve out go to Labels tickets
// for a person. The card shows the open Labels queue for the run's dataset,
// by family and stratum. Its chrome is defined in
// training_misfits.glimmer.go (Build), which declares the anatomy's Outlined
// stage-misfits Card with its body children added through AddChild and its
// buttons as the actions row (Card routes AddChild to its body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** the table counts only Labels tickets whose training set is
// the run's dataset (runsfeed.MisfitCells filters); the Relabelled and
// Carve-out columns read "—" because no source records them per stratum.
// **invariant:** the Labels queue link shows only while a route is set.
type TrainingMisfits struct {
	*core.BaseWidget

	card *inputs.Card

	run    runsfeed.Run
	cells  []runsfeed.MisfitCell
	labels int
	// openQueue is the shell's route to the Labels queue.
	openQueue func()
}

// NewTrainingMisfits constructs the card: runs Build() to install the
// designed tree and wires the queue link.
func NewTrainingMisfits() *TrainingMisfits {
	c := &TrainingMisfits{BaseWidget: core.NewBaseWidget("training-misfits"), labels: -1}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-misfits").(*inputs.Card)
	alignRight(treeByID(c, "misfits-table"), 2, 3)
	if l := linkByID(c, "labels-queue-link"); l != nil {
		l.SubscribeClicked(func() {
			if c.openQueue != nil {
				c.openQueue()
			}
		})
	}
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// SetOnOpenLabelsQueue sets the shell's route to the Labels queue; a nil
// route hides the link.
func (c *TrainingMisfits) SetOnOpenLabelsQueue(fn func()) {
	c.openQueue = fn
	c.render()
}

// SetCells gives the card the open Labels queue for the run's dataset,
// grouped by family and stratum.
func (c *TrainingMisfits) SetCells(cells []runsfeed.MisfitCell) {
	c.cells = cells
	c.render()
}

// Refill refills the card from the run ticket and the open Labels count
// (negative when the queue could not be read).
func (c *TrainingMisfits) Refill(run runsfeed.Run, _ []runsfeed.Score, labels int) {
	c.run, c.labels = run, labels
	c.render()
}

func (c *TrainingMisfits) render() {
	reached := c.run.Reached("misfits")
	gate(c, "misfits", reached, "misfits-table", "misfits-rule")
	if !reached {
		setShown(c, false, "labels-queue-link")
		return
	}
	setShown(c, c.openQueue != nil, "labels-queue-link")
	var rows [][]string
	for _, cell := range c.cells {
		rows = append(rows, []string{cell.Family, cell.Stratum, count(cell.Rows), absent, absent})
	}
	if len(rows) > 0 {
		rows = append(rows, []string{"All strata", "", count(runsfeed.OpenCount(c.cells)), absent, absent})
	}
	note := "No Labels tickets are open for this run's dataset."
	if c.labels < 0 {
		note = "The Labels queue could not be read, so no count is shown."
	}
	fillTable(treeByID(c, "misfits-table"), rows, note)
}
