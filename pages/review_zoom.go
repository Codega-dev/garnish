package pages

import (
	"image"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// ReviewZoom is the body of the review's native-size dialog: the candidate
// and the baseline side by side, each under its title, at 1:1 in a pane
// that scrolls both ways. Built per open; SetImages fills it.
type ReviewZoom struct {
	*inputs.Container
	candidate, baseline *inputs.Image
}

// NewReviewZoom builds an empty body.
func NewReviewZoom() *ReviewZoom {
	z := &ReviewZoom{Container: inputs.NewContainer("review-zoom-wrap")}
	z.SetSelf(z)
	z.Build()
	z.candidate, _ = core.FindByID(z, "review-zoom-candidate-img").(*inputs.Image)
	z.baseline, _ = core.FindByID(z, "review-zoom-baseline-img").(*inputs.Image)
	return z
}

// SetImages shows the candidate and the baseline.
func (z *ReviewZoom) SetImages(candidate, baseline image.Image) {
	if z.candidate != nil {
		z.candidate.Source = candidate
		z.candidate.Repaint()
	}
	if z.baseline != nil {
		z.baseline.Source = baseline
		z.baseline.Repaint()
	}
}
