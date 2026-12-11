package cards

import (
	"github.com/ricochet2200/glimmer/core"
)

// TrainingNewRun is the New run dialog of the Training page: the dataset
// file, base model, out dir and adopt floor a run is filed with. Its chrome
// is defined in training_new_run.glimmer.go (Build), which declares the
// anatomy's new-run-dialog Dialog; the page opens that dialog and wires the
// two buttons.
//
// **invariant:** the dialog keeps the anatomy's id "new-run-dialog".
type TrainingNewRun struct {
	*core.BaseWidget
}

// NewTrainingNewRun constructs the dialog host: runs Build() to install the
// designed dialog.
func NewTrainingNewRun() *TrainingNewRun {
	c := &TrainingNewRun{BaseWidget: core.NewBaseWidget("training-new-run")}
	c.Build()
	return c
}
