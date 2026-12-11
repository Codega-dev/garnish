package cards

import (
	"reflect"
	"testing"

	"example.com/garnish/app/labelfeed"
	"example.com/garnish/app/tickets"
)

// The Labels kind resolves to the dedicated panel, not the BaseTicket
// fallback — this is the registration the blank-looking ticket was
// missing.
func TestLabelTicketPanel_Registered(t *testing.T) {
	spec, ok := tickets.Lookup("labels")
	if !ok || spec.New == nil {
		t.Fatalf("labels lookup ok=%v new=%v, want a registered panel", ok, spec.New != nil)
	}
	p, ok := spec.New().(*LabelTicketPanel)
	if !ok || p == nil {
		t.Fatalf("labels panel = %T, want *LabelTicketPanel", spec.New())
	}
}

func labelV1Row() map[string]any {
	return map[string]any{
		"id":          "l1",
		"state":       map[string]any{"name": "detected"},
		"premise":     "The widget renders.",
		"hypothesis":  "It renders.",
		"storedLabel": "neutral",
		"modelLabel":  "entailment",
		"confidence":  0.95,
		"stratum":     "paraphrase",
		"scorer":      "m",
	}
}

// A pushed v1 row renders question, context, and one button per class
// plus Drop.
func TestLabelTicketPanel_SetRowRendersQuestion(t *testing.T) {
	p := NewLabelTicketPanel()
	p.SetRow(labelV1Row())
	if got := p.FindingText(); got != "Which is right: neutral or entailment?" {
		t.Errorf("headline = %q", got)
	}
	want := []string{"entailment", "neutral", "contradiction", "Drop"}
	if got := p.ActionLabels(); !reflect.DeepEqual(got, want) {
		t.Errorf("actions = %v, want %v", got, want)
	}
}

// A v2 row uses its stored question verbatim.
func TestLabelTicketPanel_SetRowPrefersStoredQuestion(t *testing.T) {
	p := NewLabelTicketPanel()
	p.SetRow(map[string]any{
		"id":       "l2",
		"state":    map[string]any{"name": "detected"},
		"question": "Is this pair entailment?",
		"contextA": "A sentence.",
		"contextB": "Another.",
		"optionA":  "yes",
		"optionB":  "no",
	})
	if got := p.FindingText(); got != "Is this pair entailment?" {
		t.Errorf("headline = %q, want the stored question", got)
	}
}

// Nil clears every face (the host invariant); a pair-less row degrades to
// an honest empty state with no actions, never a "?" question.
func TestLabelTicketPanel_ClearAndEmpty(t *testing.T) {
	p := NewLabelTicketPanel()
	p.SetRow(labelV1Row())
	p.SetRow(nil)
	if got := p.FindingText(); got != "" {
		t.Errorf("after clear, headline = %q, want empty", got)
	}
	if got := p.ActionLabels(); len(got) != 0 {
		t.Errorf("after clear, actions = %v, want none", got)
	}
	p.SetRow(map[string]any{"id": "l3", "state.name": "detected"})
	if got := p.ActionLabels(); len(got) != 0 {
		t.Errorf("pair-less row actions = %v, want none", got)
	}
	p.SetRecordID("")
	if got := p.FindingText(); got != "" {
		t.Errorf("after SetRecordID(\"\"), headline = %q, want empty", got)
	}
}

// Settled rows render read-only: no verdict buttons once the ticket left
// detected.
func TestLabelTicketPanel_SettledRowHasNoActions(t *testing.T) {
	p := NewLabelTicketPanel()
	row := labelV1Row()
	row["state"] = map[string]any{"name": "confirmed"}
	p.SetRow(row)
	if got := p.ActionLabels(); len(got) != 0 {
		t.Errorf("settled row actions = %v, want none", got)
	}
	if got := p.FindingText(); got == "" {
		t.Errorf("settled row should still read, got empty headline")
	}
}

// verdictFor maps pressed buttons to feed calls without touching the
// network: rivals by verdict word, anything else by class index.
func TestVerdictFor(t *testing.T) {
	mk := func() LabelTicket {
		return LabelTicket{OptionA: "neutral", OptionB: "entailment"}
	}
	if action, _ := verdictFor(mk(), "neutral"); action != "stored" {
		t.Errorf("stored rival action = %q", action)
	}
	if action, _ := verdictFor(mk(), "ENTAILMENT"); action != "model" {
		t.Errorf("model rival (case-insensitive) action = %q", action)
	}
	if action, idx := verdictFor(mk(), "contradiction"); action != "relabel-index" || idx != 2 {
		t.Errorf("third class = %q,%d, want relabel-index,2", action, idx)
	}
	if action, _ := verdictFor(mk(), "bogus"); action != "" {
		t.Errorf("unknown class action = %q, want empty (never call the feed)", action)
	}
}

// Fetched feed rows convert with rivals, context, and state intact.
func TestLabelTicketFromLabel(t *testing.T) {
	l := labelfeed.Label{ID: "l1", State: "detected", Premise: "P", Hypothesis: "H",
		Stored: "neutral", Model: "entailment", Confidence: 0.5, Stratum: "s"}
	got := labelTicketFromLabel(l)
	if got.OptionA != "neutral" || got.OptionB != "entailment" || got.ContextA != "P" || got.ContextB != "H" {
		t.Errorf("converted = %+v", got)
	}
	if got.Question != "Which label is right: neutral (stored) or entailment (model)?" {
		t.Errorf("question = %q", got.Question)
	}
}
