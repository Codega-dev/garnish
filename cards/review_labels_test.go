package cards

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func findAction(t *testing.T, panel *ReviewPanel, id string) *inputs.Button {
	t.Helper()
	btn, ok := core.FindByID(panel, id).(*inputs.Button)
	if !ok {
		t.Fatalf("no %s button in the action group", id)
	}
	return btn
}

// The headline names both rivals before any context: a reviewer answers
// from the first line and audits from the rest.
func TestLabelTicket_QuestionNamesBothRivals(t *testing.T) {
	v1 := LabelTicket{OptionA: "neutral", OptionB: "entailment"}
	if q := v1.QuestionText(); !strings.Contains(q, "neutral") || !strings.Contains(q, "entailment") {
		t.Errorf("derived question %q does not name both rivals", q)
	}
	stored := LabelTicket{Question: "Keep or discard this sentence?", OptionA: "keep", OptionB: "discard"}
	if q := stored.QuestionText(); q != "Keep or discard this sentence?" {
		t.Errorf("stored question = %q, want it verbatim", q)
	}
}

// Rows filed before the v2 columns read through the v1 names; v2 wins when
// both are present.
func TestLabelTicketFromRow_PrefersV2FallsBackToV1(t *testing.T) {
	v1row := map[string]any{
		"id": "1", "premise": "P", "hypothesis": "H",
		"storedLabel": "neutral", "modelLabel": "entailment",
		"stratum": "denied", "scorer": "ck-v3",
	}
	got := LabelTicketFromRow(v1row)
	if got.ContextA != "P" || got.ContextB != "H" || got.OptionA != "neutral" || got.OptionB != "entailment" {
		t.Errorf("v1 fallback mapped to %+v", got)
	}
	v2row := map[string]any{
		"id": "2", "question": "Q?", "contextA": "CA", "contextB": "CB",
		"optionA": "keep", "optionB": "discard",
		"premise": "STALE", "hypothesis": "STALE", "storedLabel": "STALE", "modelLabel": "STALE",
	}
	got = LabelTicketFromRow(v2row)
	if got.Question != "Q?" || got.ContextA != "CA" || got.ContextB != "CB" || got.OptionA != "keep" || got.OptionB != "discard" {
		t.Errorf("v2 did not win over stale v1: %+v", got)
	}
}

// The sub-line answers "says who", with confidence when the scorer
// reported one; missing rivals read as unknown, never blank.
func TestLabelTicket_RivalLine(t *testing.T) {
	got := LabelTicket{OptionA: "neutral", OptionB: "entailment", Conf: "0.97"}.RivalLine()
	for _, want := range []string{"neutral", "entailment", "0.97"} {
		if !strings.Contains(got, want) {
			t.Errorf("rival line %q lacks %q", got, want)
		}
	}
	if got := (LabelTicket{}).RivalLine(); strings.Contains(got, "  ") || !strings.Contains(got, "?") {
		t.Errorf("empty rival line = %q, want ? placeholders", got)
	}
}

// Pressing the verdict row records the class it names.
func TestReviewPanel_SetLabelActionsPress(t *testing.T) {
	panel := NewReviewPanel()
	var answers []string
	unsub := panel.SubscribeActionsPressed(func() {})
	defer unsub()
	panel.SetLabelActions(
		func(class string) { answers = append(answers, class) },
		func() { answers = append(answers, "drop") },
		[]string{"entailment", "contradiction"},
	)
	if got := panel.ActionLabels(); len(got) != 3 {
		t.Fatalf("actions = %q, want 2 classes + drop", got)
	}
	first := findAction(t, panel, "review-claim-0")
	first.TriggerClick()
	second := findAction(t, panel, "review-claim-1")
	second.TriggerClick()
	if strings.Join(answers, ",") != "entailment,contradiction" {
		t.Errorf("answers = %q, want entailment,contradiction", answers)
	}
}

// A blank secondary context stages nothing and panics nowhere: the slot
// stays hidden rather than showing an empty box.
func TestReviewPanel_SetLabelTicketEmptyContext(t *testing.T) {
	panel := NewReviewPanel()
	panel.SetLabelTicket(LabelTicket{OptionA: "keep", OptionB: "discard", ContextA: "A sentence."})
	if got := panel.PremiseText(); got != "A sentence." {
		t.Errorf("premise = %q", got)
	}
}

// One call fills every face: question headline, rivals sub-line, status,
// primary context, staged secondary context, and the keep/relabel/drop row.
func TestReviewPanel_SetLabelTicketFillsEveryFace(t *testing.T) {
	panel := NewReviewPanel()
	panel.SetLabelTicket(LabelTicket{
		Question: "Which label is right: neutral or entailment?",
		ContextA: "The Tree widget supports column resizing.",
		ContextB: "The Tree widget always supports column resizing.",
		OptionA:  "neutral", OptionB: "entailment",
		Stratum: "scope-always", Scorer: "ck-v3",
	})
	if got := panel.FindingText(); got != "Which label is right: neutral or entailment?" {
		t.Errorf("headline = %q, want the question", got)
	}
	if got := panel.OracleText(); !strings.Contains(got, "neutral") || !strings.Contains(got, "entailment") {
		t.Errorf("sub-line = %q, want both rivals", got)
	}
	if got := panel.VotesText(); !strings.Contains(got, "scope-always") || !strings.Contains(got, "ck-v3") {
		t.Errorf("status = %q, want stratum and scorer", got)
	}
	if got := panel.PremiseText(); got != "The Tree widget supports column resizing." {
		t.Errorf("premise = %q, want the primary context", got)
	}
	var answers []string
	panel.SetLabelActions(
		func(class string) { answers = append(answers, class) },
		func() { answers = append(answers, "drop") },
		[]string{"entailment"},
	)
	want := []string{"entailment", "Drop"}
	if got := panel.ActionLabels(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("actions = %q, want %q", got, want)
	}
}

// The verdict row names classes, never hotkeys, arrows, or ordinals: every
// family shows the same shape.
func TestReviewPanel_SetLabelActionsPlainClasses(t *testing.T) {
	panel := NewReviewPanel()
	panel.SetLabelActions(func(class string) {}, func() {},
		[]string{"entailment", "neutral", "contradiction"})
	for _, got := range panel.ActionLabels() {
		if strings.ContainsAny(got, "()→←") || strings.Contains(got, "Stored is right") {
			t.Errorf("action %q carries chrome, want the bare class", got)
		}
	}
}
