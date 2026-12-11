package cards

import (
	"github.com/ricochet2200/glimmer/core"
)

// TrainingWithdraw is the Withdraw dialog of the Training page: the reason a
// person gives for withdrawing a run, sent with the move so the owner keeps
// it on the run (data.withdrawn.reason) and the withdrawn step shows it. Its
// chrome is defined in training_withdraw.glimmer.go (Build), which declares
// the withdraw-dialog Dialog; the page opens it from every Withdraw button
// and wires its two buttons.
//
// **invariant:** the dialog keeps the id "withdraw-dialog".
type TrainingWithdraw struct {
	*core.BaseWidget
}

// NewTrainingWithdraw constructs the dialog host: runs Build() to install
// the designed dialog.
func NewTrainingWithdraw() *TrainingWithdraw {
	c := &TrainingWithdraw{BaseWidget: core.NewBaseWidget("training-withdraw")}
	c.Build()
	return c
}
