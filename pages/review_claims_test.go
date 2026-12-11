package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/claimfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func claimFixture() []claimfeed.Claim {
	return []claimfeed.Claim{
		{Key: "a", Premise: "the sky is blue", Hypothesis: "the sky is blue",
			Label: 0, Pred: 0, Probs: []float64{0.8, 0.1, 0.1}, Conf: 0.8, Op: "copy"},
		{Key: "b", Premise: "the sky is blue", Hypothesis: "the sky is always blue",
			Label: 0, Pred: 1, Probs: []float64{0.2, 0.7, 0.1}, Conf: 0.7, Op: "qualifier", Note: "adds always"},
		{Key: "c", Premise: "grass is green", Hypothesis: "grass is red",
			Label: 2, Pred: 2, Probs: []float64{0.05, 0.05, 0.9}, Conf: 0.9},
	}
}

// Runs group consecutive rows over one premise: the reader sees how many
// claims are left against a passage just read.
func TestClaimRun(t *testing.T) {
	claims := claimFixture()
	if g, pos, size := claimRun(claims, 0); g != 0 || pos != 1 || size != 2 {
		t.Errorf("run(0) = %d/%d/%d, want 0/1/2", g, pos, size)
	}
	if g, pos, size := claimRun(claims, 1); g != 0 || pos != 2 || size != 2 {
		t.Errorf("run(1) = %d/%d/%d, want 0/2/2", g, pos, size)
	}
	if g, pos, size := claimRun(claims, 2); g != 1 || pos != 1 || size != 1 {
		t.Errorf("run(2) = %d/%d/%d, want 1/1/1", g, pos, size)
	}
}

// The verdict line names every class with its probability and marks the
// stored label and the model prediction.
func TestClaimVerdicts(t *testing.T) {
	got := claimVerdicts(claimFixture()[1])
	for _, want := range []string{"entailment 20% · stored", "neutral 70% · model", "contradiction 10%"} {
		if !strings.Contains(got, want) {
			t.Errorf("verdicts = %q, missing %q", got, want)
		}
	}
	if got := claimVerdicts(claimFixture()[0]); !strings.Contains(got, "entailment 80% · stored · model") {
		t.Errorf("agreeing verdicts = %q", got)
	}
}

// Chips carry position, run, provenance, the why-note, and the inserted
// words the judgment usually turns on.
func TestClaimChips(t *testing.T) {
	claims := claimFixture()
	got := claimChips(claims, 1, 2, 2, claims[1])
	for _, want := range []string{"claim 2 of 3", "evidence 1 (2 of 2 here)", "qualifier", "Note: adds always", "New words: always"} {
		if !strings.Contains(got, want) {
			t.Errorf("chips = %q, missing %q", got, want)
		}
	}
}

// Claim mode trades the visual question row for claimlet's buttons; back
// to visual restores everything and hides every claim control.
func TestClaimActionsTradeWithVisual(t *testing.T) {
	r := NewModels()
	r.addCardExtras()
	r.wireActions()
	r.wireAskChat()
	r.wireTabs()
	r.wireClaims()
	visible := func(id string) bool {
		w := core.FindByID(r, id)
		return w != nil && w.Base().IsVisible()
	}
	r.source = reviewSourceClaims
	r.setClaimActionsVisible()
	for _, id := range []string{"review-keep", "review-drop", "review-prev", "review-next",
		"review-claim-0", "review-claim-1", "review-claim-2",
		"review-claim-set", "review-claim-mode", "review-premise"} {
		if !visible(id) {
			t.Errorf("claims hides %q", id)
		}
	}
	for _, id := range []string{"review-left-ok", "review-right-ok", "review-marks",
		"review-chat", "review-preview", "review-tabs",
		"review-set", "review-filter", "review-order"} {
		if visible(id) {
			t.Errorf("claims shows %q", id)
		}
	}
	r.source = reviewSourceVisual
	r.setVisualActionsVisible()
	for _, id := range []string{"review-left-ok", "review-right-ok", "review-next",
		"review-set", "review-tabs"} {
		if !visible(id) {
			t.Errorf("visual hides %q", id)
		}
	}
	for _, id := range []string{"review-claim-0", "review-claim-1", "review-claim-2",
		"review-keep", "review-drop", "review-claim-set", "review-premise"} {
		if visible(id) {
			t.Errorf("visual shows %q", id)
		}
	}
}

// Claim card paints evidence, claim, verdicts, and chips from one row.
func TestRenderClaimCard(t *testing.T) {
	r := NewModels()
	r.addCardExtras()
	r.wireClaims()
	r.source = reviewSourceClaims
	r.claims = claimFixture()
	r.at = 1
	r.renderClaimCard()
	text := func(id string) string {
		if lbl, ok := core.FindByID(r, id).(*inputs.Label); ok {
			return lbl.Text
		}
		return ""
	}
	if got := text("review-premise"); got != "the sky is blue" {
		t.Errorf("premise = %q", got)
	}
	if got := text("review-finding"); !strings.Contains(got, "always blue") {
		t.Errorf("finding = %q", got)
	}
	if got := text("review-oracle"); !strings.Contains(got, "neutral 70% · model") {
		t.Errorf("oracle = %q", got)
	}
	if got := text("review-votes"); !strings.Contains(got, "New words: always") {
		t.Errorf("votes = %q", got)
	}
}

func TestWireClaimsWiresTheDeclaredPickers(t *testing.T) {
	r := NewModels()
	header := core.FindByID(r, "review-header")
	if header == nil {
		t.Fatal("review-header missing")
	}
	for _, id := range []string{"review-source", "review-claim-set", "review-claim-mode"} {
		w := core.FindByID(r, id)
		if w == nil {
			t.Fatalf("%s missing before wiring", id)
		}
		if w.Base().Parent() != header {
			t.Errorf("%s not in review-header before wiring", id)
		}
	}
	for _, id := range []string{"review-claim-set", "review-claim-mode"} {
		if w := core.FindByID(r, id); w != nil && w.Base().IsVisible() {
			t.Errorf("%s visible before wiring", id)
		}
	}
	r.wireClaims()
	r.wireClaims()
	count := func(id string) int {
		n := 0
		var walk func(w core.Widget)
		walk = func(w core.Widget) {
			if w == nil {
				return
			}
			if w.ID() == id {
				n++
			}
			for _, ch := range w.Children() {
				walk(ch)
			}
		}
		walk(r)
		return n
	}
	for _, id := range []string{"review-source", "review-claim-set", "review-claim-mode"} {
		if got := count(id); got != 1 {
			t.Errorf("%s occurs %d times, want 1", id, got)
		}
	}
	if combo, ok := core.FindByID(r, "review-source").(*inputs.ComboBox); !ok {
		t.Error("review-source is not a ComboBox")
	} else if got := combo.Value(); got != reviewSourceVisual {
		t.Errorf("review-source = %q, want %q", got, reviewSourceVisual)
	}
}
