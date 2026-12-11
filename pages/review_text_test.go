package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/adjudication"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func demoTextItem() adjudication.Item {
	return adjudication.Item{
		Row: adjudication.Row{
			FindingID: "gen-rej-t1-1", Widget: "inputs", Rule: "sft-gen",
			Lens: "claude-harness", Severity: "0.50",
			Verdict: "false-positive", OracleVerdict: "real",
			Operator: "Button,Container",
		},
		Task:  "Make a card with a title.",
		Code:  "package widget\n\nfunc NewCard() {}",
		Rules: []string{"raw-color", "empty-widget"},
	}
}

func textLabel(t *testing.T, r *Models, id string) string {
	t.Helper()
	lbl, ok := core.FindByID(r, id).(*inputs.Label)
	if !ok {
		t.Fatalf("no label %q", id)
	}
	return lbl.Text
}

// The text card shows what a reviewer needs and nothing they can't use:
// task, code, score and refusing rules — with the shots pane hidden rather
// than rendered as a broken icon and an apology caption.
func TestTextCardShowsTaskCodeAndRules(t *testing.T) {
	r := NewModels()
	r.addCardExtras()
	r.filter = "disputes"
	r.renderTextCard(demoTextItem())
	if got := textLabel(t, r, "review-premise"); got != "Make a card with a title." {
		t.Errorf("premise = %q", got)
	}
	code := textLabel(t, r, "review-finding")
	if !strings.Contains(code, "func NewCard()") {
		t.Errorf("finding lacks the code:\n%s", code)
	}
	oracle := textLabel(t, r, "review-oracle")
	for _, want := range []string{"0.50", "raw-color", "empty-widget", "does it look right"} {
		if !strings.Contains(oracle, want) {
			t.Errorf("oracle line missing %q:\n%s", want, oracle)
		}
	}
	if box := core.FindByID(r, "review-images"); box == nil || box.Base().IsVisible() {
		t.Error("shots pane must hide on a text row")
	}
	if got := textLabel(t, r, "review-cap-a"); got != "" {
		t.Errorf("stale caption: %q", got)
	}
}

// The guidance names the queue's question: disputes ask whether the
// refusal was wrong, verify-all asks for a taste check.
func TestTextCardGuidanceFollowsFilter(t *testing.T) {
	r := NewModels()
	r.addCardExtras()
	r.filter = "verify-all"
	r.renderTextCard(demoTextItem())
	if got := textLabel(t, r, "review-oracle"); !strings.Contains(got, "Spot-check taste") {
		t.Errorf("verify-all guidance wrong:\n%s", got)
	}
}

// Leaving a text row restores the shots pane: visibility is per-card, and
// a hidden pane carried into the next visual row would read as a broken
// card rather than a mode.
func TestTextCardLeavesShotsVisibleBehind(t *testing.T) {
	r := NewModels()
	r.addCardExtras()
	r.renderTextCard(demoTextItem())
	r.showText(true)
	if box := core.FindByID(r, "review-images"); box == nil || !box.Base().IsVisible() {
		t.Error("shots pane stayed hidden after leaving the text row")
	}
}

// The action row trades pair-comparison for decide buttons: left/right,
// zoom, marks and preview decide about images that do not exist here.
// Tabs still say what to do with the row.
func TestTextCardShowsDecideActions(t *testing.T) {
	r := NewModels()
	r.addCardExtras()
	r.wireActions()
	r.renderTextCard(demoTextItem())
	visible := func(id string) bool {
		w := core.FindByID(r, id)
		return w != nil && w.Base().IsVisible()
	}
	for _, id := range []string{"review-keep", "review-to-real", "review-to-fp", "review-drop", "review-prev", "review-next"} {
		if !visible(id) {
			t.Errorf("text card hides %q", id)
		}
	}
	for _, id := range []string{"review-left-ok", "review-right-ok", "review-marks", "review-preview"} {
		if visible(id) {
			t.Errorf("text card shows visual-only %q", id)
		}
	}
}

// Tabs render as spaces: the UI font has no tab glyph and shows tofu
// boxes, which read as corrupted output rather than indentation.
func TestTextCardExpandsTabs(t *testing.T) {
	r := NewModels()
	r.addCardExtras()
	it := demoTextItem()
	it.Code = "package widget\n\nfunc F() {\n\treturn\n}"
	r.renderTextCard(it)
	if got := textLabel(t, r, "review-finding"); strings.Contains(got, "\t") {
		t.Errorf("tab survived into the card:\n%s", got)
	}
}

// Rows with images, and rows without task text, are not text rows — the
// visual card owns them as before.
func TestIsTextItemOnlyTextRows(t *testing.T) {
	text := demoTextItem()
	if !isTextItem(text) {
		t.Error("SFT row not recognised as text")
	}
	withShots := text
	withShots.Images = []string{"data:image/png;base64,AAA"}
	if isTextItem(withShots) {
		t.Error("a row with images must keep the visual card even with task text")
	}
	if isTextItem(adjudication.Item{}) {
		t.Error("empty item recognised as text")
	}
}

// isTextRow derives from the queue, never stored: modes must not disagree
// about which card is showing.
func TestIsTextRowReadsQueue(t *testing.T) {
	r := NewModels()
	if r.isTextRow() {
		t.Error("empty queue reads as a text row")
	}
	r.items = []adjudication.QueueItem{{FindingID: "a", Task: "Make a card."}}
	r.at = 0
	if !r.isTextRow() {
		t.Error("task row not recognised")
	}
	r.items[0].Task = ""
	if r.isTextRow() {
		t.Error("audit row reads as text")
	}
	r.at = 5
	if r.isTextRow() {
		t.Error("out-of-range cursor reads as text")
	}
}

// Queue rows read the task when there is one, the widget as before when
// there is not — every row distinguishable without opening it.
func TestTextQueueLabelUsesTask(t *testing.T) {
	if got := textQueueLabel("Make a card with a title."); got != "Make a card with a title." {
		t.Errorf("label = %q", got)
	}
	if got := textQueueLabel(""); got != "" {
		t.Errorf("empty task must leave the label to the widget path, got %q", got)
	}
	long := strings.Repeat("x", 200)
	if got := textQueueLabel(long); len(got) > 84 {
		t.Errorf("label not truncated: %d chars", len(got))
	}
}
