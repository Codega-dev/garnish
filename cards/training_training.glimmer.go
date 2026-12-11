package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (trainingTraining *TrainingTraining) Build() {
	trainingTraining.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingTraining.SetStretch(1, 1)
	stage_training := inputs.NewCard("stage-training")
	catalog.ApplyVariant(stage_training, "Card", "Outlined")
	stage_training.SetStretch(1, 1)
	training_unreached := inputs.NewLabel("training-unreached", "Not reached.")
	training_unreached.SetSelectable(true)
	stage_training.AddChild(training_unreached)
	job_chips := inputs.NewChip("job-chips", "")
	catalog.ApplyVariant(job_chips, "Chip", "Outlined")
	job_chips.SetVisible(false)
	stage_training.AddChild(job_chips)
	train_progress := inputs.NewProgressBar("train-progress")
	train_progress.SetVisible(false)
	stage_training.AddChild(train_progress)
	training_queue_link := inputs.NewLink("training-queue-link", "GPU queue")
	training_queue_link.SetVisible(false)
	stage_training.AddChild(training_queue_link)
	training_wait := inputs.NewLabel("training-wait", "")
	training_wait.SetSelectable(true)
	training_wait.SetVisible(false)
	stage_training.AddChild(training_wait)
	pause := inputs.NewButton("pause", "Pause")
	catalog.ApplyVariant(pause, "Button", "Outlined")
	pause.SetVisible(false)
	resume := inputs.NewButton("resume", "Resume")
	catalog.ApplyVariant(resume, "Button", "Outlined")
	resume.SetVisible(false)
	stage_training.SetActions(pause, resume)
	trainingTraining.AddChild(stage_training)
}
