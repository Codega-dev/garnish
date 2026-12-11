package pages

import (
	"image"

	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// equalColumns is the panel-owned equal-width layout, aliased here so older
// call sites (bugs page) keep compiling while the panel owns the behavior.
// New code calls panel.EnsureChrome() instead of installing this directly.
type equalColumns = cards.EqualColumns

// The actions row asks one question — which pane shows the correct widget —
// then offers Preview and Next. The old keep/relabel/drop buttons named the
// training operation, not the judgment, so every row read like a quiz about
// the tool instead of the widget. Drop survives on the keyboard (x) for rows
// whose shots are unusable; Prev survives on (k).
//
// **invariant:** exactly one mode's buttons are visible — training (left /
// right / preview / next / marks) or mutants (preview / stop / next). A
// decision control visible in mutants mode would record a training judgment
// on a non-training row.
// legacyActions are the Build() buttons this row supersedes. They stay in
// the designer file (and its ID test) but hide at runtime.
// (New runtime IDs use string literals at both ends — see wire_drift_test,
// which only sees literals.)
var legacyActions = []string{
	"review-keep", "review-to-real", "review-to-fp", "review-drop",
	"review-prev", "review-skip", "review-annot",
}

// wireActions installs the question-row wiring through the review card;
// idempotent.
func (r *Models) wireActions() {
	if r.actionsWired {
		return
	}
	r.actionsWired = true
	for _, id := range legacyActions {
		if btn, ok := core.FindByID(r, id).(*inputs.Button); ok {
			btn.SetVisible(false)
		}
	}
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.RemoveAction(cards.ActionZoom)
		panel.EnsureMarks(r.annotOn, func(v bool) {
			r.annotOn = v
			r.applyImages()
		})
	}
}

// decideLeftCorrect judges the candidate correct — the finding is a false
// positive. decideRightCorrect judges the baseline correct — the candidate
// is really defective. Each keeps when the row already says so.
func (r *Models) decideLeftCorrect() {
	if r.isMutants() || len(r.items) == 0 {
		return
	}
	if r.items[r.at].Verdict == "false-positive" {
		r.decide("keep", "")
		return
	}
	r.decide("relabel", "false-positive")
}

func (r *Models) decideRightCorrect() {
	if r.isMutants() || len(r.items) == 0 {
		return
	}
	if r.items[r.at].Verdict == "real" {
		r.decide("keep", "")
		return
	}
	r.decide("relabel", "real")
}

// toggleAnnot flips the marks switch, which repaints through its own
// subscription. Pre-Wire (no switch yet) it flips the flag directly.
func (r *Models) toggleAnnot() {
	if sw, ok := core.FindByID(r, "review-marks").(*inputs.ButtonGroup); ok {
		sw.SetSwitchOn(!sw.SwitchOn())
		return
	}
	r.annotOn = !r.annotOn
	r.applyImages()
}

// zoomPreview opens the pair at native size in a scrollable dialog: the
// card columns fit their panes to the layout, this one fits the layout to
// the pixels, for judgments too close to call at card scale.
func (r *Models) zoomPreview() {
	if len(r.clean) == 0 {
		r.setStatus("nothing to preview")
		return
	}
	b := r.Bounds()
	dlg := dialogs.NewDialog("review-zoom")
	dlg.Title = "Native size — candidate vs baseline"
	dlg.MaxWidthVariant = dialogs.DialogMaxWidthXL
	dlg.SetParent(r)
	srcs := [2]image.Image{}
	for i := range srcs {
		src := r.clean[i%len(r.clean)]
		if r.annotOn && r.region != nil {
			src = markRegion(src, *r.region)
		}
		srcs[i] = src
	}
	body := NewReviewZoom()
	body.SetImages(srcs[0], srcs[1])
	dlg.SetContent(body)
	closeBtn := inputs.NewButton("review-zoom-close", "Close")
	closeBtn.SetVariant(theme.ButtonText)
	closeBtn.SubscribeClicked(func() { dlg.Close() })
	dlg.AddAction(closeBtn)
	dlg.Show(b.W, b.H)
}

// setTrainingActionsVisible shows the question row through the panel and
// hides the mutant pair. The mutants side mirrors it in
// setMutantActionsVisible.
func (r *Models) setTrainingActionsVisible() {
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.SetTrainingActions(r.decideLeftCorrect, r.decideRightCorrect, func() { r.move(1) })
		panel.SetMarksVisible(true)
		panel.SetChatVisible(true)
	}
	for _, id := range []string{
		"review-preview", "review-stoppreview",
		"review-keep", "review-to-real", "review-to-fp", "review-drop", "review-prev",
		"review-claim-0", "review-claim-1", "review-claim-2",
	} {
		if w := core.FindByID(r, id); w != nil {
			w.Base().SetVisible(false)
		}
	}
}
