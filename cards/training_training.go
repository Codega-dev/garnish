package cards

import (
	"fmt"
	"strings"
	"time"

	"example.com/garnish/app/runsfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TrainingTraining is the training step of the Training page's Stepper: the
// GPU job that trains the model, where it stands in the queue, and how far
// it has got. Its chrome is defined in training_training.glimmer.go (Build),
// which declares the anatomy's Outlined stage-training Card with its body
// children added through AddChild and its buttons as the actions row (Card
// routes AddChild to its body).
//
// **invariant:** every resolved control is nil-tolerated, so a renamed or
// deleted control degrades to a card that lacks that piece rather than
// panicking.
// **invariant:** the progress bar shows only when the run records a step and
// a step total; Pause and Resume stay hidden because the GPU queue offers no
// pause route to call, and a control that cannot act is not drawn.
// **invariant:** the GPU queue link shows only while a route is set.
type TrainingTraining struct {
	*core.BaseWidget

	card *inputs.Card

	run runsfeed.Run
	job runsfeed.Job
	// openQueue is the shell's route to the GPU queue.
	openQueue func()
}

// NewTrainingTraining constructs the card: runs Build() to install the
// designed tree and wires the queue link.
func NewTrainingTraining() *TrainingTraining {
	c := &TrainingTraining{BaseWidget: core.NewBaseWidget("training-training")}
	c.Build()
	c.card, _ = core.FindByID(c, "stage-training").(*inputs.Card)
	if l := linkByID(c, "training-queue-link"); l != nil {
		l.SubscribeClicked(func() {
			if c.openQueue != nil {
				c.openQueue()
			}
		})
	}
	c.Refill(runsfeed.Run{}, nil, -1)
	return c
}

// SetOnOpenGPUQueue sets the shell's route to the GPU queue; a nil route
// hides the link.
func (c *TrainingTraining) SetOnOpenGPUQueue(fn func()) {
	c.openQueue = fn
	c.render()
}

// SetJob gives the card the run's place in the GPU queue.
func (c *TrainingTraining) SetJob(job runsfeed.Job) {
	c.job = job
	c.render()
}

// Refill refills the card from the run ticket.
func (c *TrainingTraining) Refill(run runsfeed.Run, _ []runsfeed.Score, _ int) {
	c.run = run
	c.render()
}

func (c *TrainingTraining) render() {
	reached := c.run.Reached("training")
	gate(c, "training", reached, "job-chips", "training-wait")
	setShown(c, false, "pause", "resume")
	if !reached {
		setShown(c, false, "train-progress", "training-queue-link")
		return
	}
	setShown(c, c.openQueue != nil, "training-queue-link")

	var parts []string
	if c.run.JobKey != "" {
		parts = append(parts, "job "+c.run.JobKey)
	}
	if c.job.State == "running" {
		parts = append(parts, fmt.Sprintf("card %d", c.job.Card), "running "+duration(c.job.Elapsed))
	}
	if e, n := c.run.DataFloat("training", "epoch"), c.run.DataFloat("training", "epochs"); e != nil {
		if n != nil {
			parts = append(parts, fmt.Sprintf("epoch %g of %g", *e, *n))
		} else {
			parts = append(parts, fmt.Sprintf("epoch %g", *e))
		}
	}
	if l := c.run.DataFloat("training", "loss"); l != nil {
		parts = append(parts, fmt.Sprintf("loss %.3f", *l))
	}
	chips := absent
	if len(parts) > 0 {
		chips = strings.Join(parts, " · ")
	}
	setChip(chipByID(c, "job-chips"), chips)

	step, steps := c.run.DataFloat("training", "step"), c.run.DataFloat("training", "steps")
	showBar := step != nil && steps != nil && *steps > 0
	setShown(c, showBar, "train-progress")
	if bar, ok := core.FindByID(c, "train-progress").(*inputs.ProgressBar); ok && showBar {
		bar.SetValue(*step / *steps)
	}

	wait := ""
	if c.job.State == "queued" {
		wait = fmt.Sprintf("Waiting for the card: place %d of %d in the queue.", c.job.Position, c.job.Total)
	}
	setLabelText(labelByID(c, "training-wait"), wait)
	setShown(c, wait != "", "training-wait")
}

// duration renders an elapsed time compactly (1h 42m, 7m, 40s).
func duration(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%ds", s)
}
