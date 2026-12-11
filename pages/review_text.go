package pages

import (
	"strings"

	"example.com/garnish/app/adjudication"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"

	"example.com/garnish/cards"
)

// Text rows: SFT generation candidates, which have prose and code where an
// audit row has pixels. The card hides the shots pane outright (an empty
// box with "no second shot recorded" is a placeholder for evidence that
// will never arrive) and shows task, code, and the sidecar's refusal
// instead. Decision buttons are untouched — keep/relabel/drop/skip mean
// the same here; only the guidance names what they decide.
func isTextItem(it adjudication.Item) bool {
	return len(it.Images) == 0 && it.Task != ""
}

// renderTextCard paints the current SFT row through the panel: task as
// premise, candidate code as finding, score + refusing rules + teacher as
// oracle line, per-filter guidance as votes. Headers, captions, live panes
// and images all clear: there is nothing visual to show.
func (r *Models) renderTextCard(it adjudication.Item) {
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.SetPremise(it.Task)
	} else {
		ensurePremise(r)
		if lbl, ok := core.FindByID(r, "review-premise").(*inputs.Label); ok {
			lbl.SetText(it.Task)
		}
	}
	code := it.Code
	if strings.TrimSpace(code) == "" {
		code = "Candidate code was not retained for this row — judge the task and score only."
	} else {
		// The UI font has no tab glyph (renders as tofu boxes): code
		// indents with spaces on screen. Content unchanged — this is
		// display only, decisions join on finding_id.
		code = strings.ReplaceAll(code, "\t", "  ")
	}
	r.setFinding(code, textOracleLine(it, r.filter), textMetaLine(it))
	r.setHeaders("", "")
	r.setCaptions("", "")
	r.setLiveVisible(false)
	r.setImages(nil)
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.SetImagesVisible(false)
	} else if box := core.FindByID(r, "review-images"); box != nil {
		box.Base().SetVisible(false)
	}
	r.setTextActionsVisible()
	r.setStatus("")
}

// ensurePremise installs the task label through the panel (one premise label
// serves both text modes, created once). Kept for older trees; new code calls
// panel.SetPremise directly.
func ensurePremise(r *Models) {
	if core.FindByID(r, "review-premise") != nil {
		return
	}
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.SetPremise("")
		panel.HidePremise()
		return
	}
	card := core.FindByID(r, "review-card")
	if card == nil {
		return
	}
	premise := inputs.NewLabel("review-premise", "")
	premise.Wrap = true
	kids := append([]core.Widget{premise}, card.Children()...)
	card.Base().SetChildren(kids)
}

// setTextActionsVisible trades the visual question row for decide buttons
// through the panel. The pair-comparison buttons, zoom, marks and preview
// are visual-only. Ask chat stays: questions about a candidate are
// answerable.
func (r *Models) setTextActionsVisible() {
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.SetMarksVisible(false)
		panel.SetTextActions(
			func() { r.decide("keep", "") },
			func() { r.decide("relabel", "real") },
			func() { r.decide("relabel", "false-positive") },
			func() { r.decide("drop", "") },
			func() { r.move(-1) },
			func() { r.move(1) },
		)
		return
	}
	for _, id := range []string{"review-left-ok", "review-right-ok", "review-marks", "review-preview", "review-stoppreview"} {
		if w := core.FindByID(r, id); w != nil {
			w.Base().SetVisible(false)
		}
	}
	panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel)
	if !ok {
		return
	}
	panel.SetTextActions(
		func() { r.decide("keep", "") },
		func() { r.decide("relabel", "real") },
		func() { r.decide("relabel", "false-positive") },
		func() { r.decide("drop", "") },
		func() { r.move(-1) },
		func() { r.move(1) },
	)
}

// isTextRow reports whether the current queue item is a text (SFT) row:
// the Task field the server fills for text sets. Derived from the queue,
// not stored: modes must never disagree about which card is showing.
func (r *Models) isTextRow() bool {
	return len(r.items) > 0 && r.at >= 0 && r.at < len(r.items) && r.items[r.at].Task != ""
}

// showText restores the shots pane through the panel when leaving a text row
// for a visual one: visibility is per-card, not per-page.
func (r *Models) showText(v bool) {
	if panel, ok := core.FindByID(r, "review-card").(*cards.ReviewPanel); ok {
		panel.SetImagesVisible(v)
		return
	}
	if box := core.FindByID(r, "review-images"); box != nil {
		box.Base().SetVisible(v)
	}
}

// textOracleLine is the whole machine verdict in one line: score, what
// refused it, and what the reviewer is being asked.
func textOracleLine(it adjudication.Item, filter string) string {
	var b strings.Builder
	b.WriteString("sidecar score " + it.Row.Severity)
	if len(it.Rules) > 0 {
		b.WriteString(" · refused by: " + strings.Join(it.Rules, ", "))
	}
	switch filter {
	case "disputes":
		b.WriteString(" · The sidecar refused this — does it look right?")
	default:
		b.WriteString(" · Spot-check taste; conformance is already gated.")
	}
	return b.String()
}

// textMetaLine is provenance: who taught it and what it covers.
func textMetaLine(it adjudication.Item) string {
	meta := "teacher " + it.Row.Lens
	if it.Row.Operator != "" {
		meta += " · widgets " + it.Row.Operator
	}
	return meta
}

// textQueueLabel is what a text row shows in the queue list: the task,
// without which every row reads identically.
func textQueueLabel(task string) string {
	if task == "" {
		return ""
	}
	return trimText(task, 80)
}
