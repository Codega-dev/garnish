package labelfeed

import (
	"context"
	"strings"
	"testing"
)

func TestQuestionNamesBothRivals(t *testing.T) {
	l := Label{Stored: "neutral", Model: "entailment"}
	q := l.Question()
	if !strings.Contains(q, "neutral") || !strings.Contains(q, "entailment") {
		t.Errorf("question %q does not name both rivals", q)
	}
	if strings.Contains(strings.ToLower(q), "premise") {
		t.Errorf("question %q leaks context into the question", q)
	}
}

func TestDecideRejectsUnknownVerdict(t *testing.T) {
	f := Feed{}
	if err := f.Decide(nil, "id", "maybe"); err == nil {
		t.Error("Decide accepted an unknown verdict")
	}
}

func TestClassIndex(t *testing.T) {
	for i, name := range ClassNames {
		if got := ClassIndex(name); got != i {
			t.Errorf("ClassIndex(%q) = %d, want %d", name, got, i)
		}
		if got := ClassIndex("  " + name + " "); got != i {
			t.Errorf("ClassIndex(padded %q) = %d, want %d", name, got, i)
		}
	}
	if got := ClassIndex("keep"); got != -1 {
		t.Errorf("ClassIndex(keep) = %d, want -1 (not a verdict class)", got)
	}
}

func TestQuestionWithMissingRivals(t *testing.T) {
	if q := (Label{Stored: "", Model: ""}).Question(); !strings.Contains(q, "?") {
		t.Errorf("question with no rivals = %q, want placeholders not blanks", q)
	}
}

// An unconfigured feed reads as empty and writes as an error — never a
// silent accept it cannot record.
func TestInertFeed(t *testing.T) {
	f := Feed{}
	if f.Configured() {
		t.Error("zero Feed reports configured")
	}
	items, err := f.Open(context.Background())
	if err != nil || items != nil {
		t.Errorf("inert Open = %v, %v; want nil, nil", items, err)
	}
	for name, fn := range map[string]func() error{
		"Decide":     func() error { return f.Decide(context.Background(), "id", "model") },
		"Transition": func() error { return f.Transition(context.Background(), "id", "confirmed") },
	} {
		if err := fn(); err == nil {
			t.Errorf("inert %s accepted a write it cannot record", name)
		}
	}
}
