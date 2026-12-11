package cards

import (
	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingAdopting is the adopting step of the Training page's Stepper: the
// human resting state after the grade. A checklist read from the ticket —
// the worst class against the floor filed with the run, the tuned mean
// score, the paired McNemar verdict, provenance — decides whether Adopt is
// offered; Next arm and Withdraw are always offered while the run waits
// here. Its chrome is defined in training_adopting.glimmer.go (Build), which
// declares the anatomy's Outlined stage-adopting Card with its body children
// added through AddChild and its buttons as the actions row (Card routes
// AddChild to its body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** Adopt shows only when the run is in adopting and every
// checklist item passes; a check whose value is absent fails, so an
// unmeasured run is never offered adoption. The owner's guard still has the
// last word on the move itself.
// **invariant:** the three decisions show only while the run is in adopting,
// the only state their edges leave; elsewhere they could not act.
type TrainingAdopting struct {
	*core.BaseWidget

	card *inputs.Card

	// onTransition raises a decision as the workflow state it targets.
	onTransition func(target string)
}

// NewTrainingAdopting constructs the card: runs Build() to install the
// designed tree and wires the three decisions.
func NewTrainingAdopting() *TrainingAdopting {
	c := &TrainingAdopting{BaseWidget: core.NewBaseWidget("training-adopting")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-adopting").(*inputs.Card)
	for id, target := range map[string]string{"adopt": "done", "next-arm": "training", "withdraw-adopting": "withdrawn"} {
		target := target
		if b := buttonByID(c, id); b != nil {
			b.SubscribeClicked(func() { c.raise(target) })
		}
	}
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// SetOnTransition sets the handler the three decisions call with the
// workflow state they target.
func (c *TrainingAdopting) SetOnTransition(fn func(target string)) { c.onTransition = fn }

func (c *TrainingAdopting) raise(target string) {
	if c.onTransition != nil {
		c.onTransition(target)
	}
}

// Refill refills the card from the run ticket.
func (c *TrainingAdopting) Refill(run runsfeed.Run, _ []runsfeed.Score, _ int) {
	reached := run.Reached("adopting")
	gate(c, "adopting", reached, "adopt-table")
	inAdopting := reached && run.StateName == "adopting"
	if !reached {
		setAlert(alertByID(c, "adopt-fail"), false, inputs.NoticeError, "")
		setShown(c, false, "adopt", "next-arm", "withdraw-adopting")
		return
	}
	checks := runsfeed.AdoptChecks(run)
	var rows [][]string
	for _, ck := range checks {
		ok := "no"
		if ck.OK {
			ok = "yes"
		}
		rows = append(rows, []string{ck.Item, ck.Value, ok})
	}
	fillTable(treeByID(c, "adopt-table"), rows, "")

	ready := runsfeed.AdoptReady(checks)
	setAlert(alertByID(c, "adopt-fail"), !ready, inputs.NoticeError, "Adoption is blocked. "+runsfeed.AdoptFailure(checks))
	setShown(c, inAdopting && ready, "adopt")
	setShown(c, inAdopting, "next-arm", "withdraw-adopting")
}
