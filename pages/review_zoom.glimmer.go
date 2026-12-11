// Edit this file visually:
//
//	GARNISH_OPEN=pages/review_zoom.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (reviewZoom *ReviewZoom) Build() {
	reviewZoom.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	reviewZoom.OverflowX = inputs.OverflowAuto
	reviewZoom.OverflowY = inputs.OverflowAuto
	review_zoom_candidate := inputs.NewContainer("review-zoom-candidate")
	review_zoom_candidate.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	review_zoom_candidate.SetStretch(1, 0)
	review_zoom_candidate_title := inputs.NewLabel("review-zoom-candidate-title", "Candidate")
	review_zoom_candidate.AddChild(review_zoom_candidate_title)
	review_zoom_candidate_img := inputs.NewImage("review-zoom-candidate-img", nil)
	review_zoom_candidate_img.Fit = inputs.FitNone
	review_zoom_candidate.AddChild(review_zoom_candidate_img)
	reviewZoom.AddChild(review_zoom_candidate)
	review_zoom_baseline := inputs.NewContainer("review-zoom-baseline")
	review_zoom_baseline.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	review_zoom_baseline.SetStretch(1, 0)
	review_zoom_baseline_title := inputs.NewLabel("review-zoom-baseline-title", "Baseline")
	review_zoom_baseline.AddChild(review_zoom_baseline_title)
	review_zoom_baseline_img := inputs.NewImage("review-zoom-baseline-img", nil)
	review_zoom_baseline_img.Fit = inputs.FitNone
	review_zoom_baseline.AddChild(review_zoom_baseline_img)
	reviewZoom.AddChild(review_zoom_baseline)
}
