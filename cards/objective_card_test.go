package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"github.com/ricochet2200/glimmer/theme"
)

func TestObjectiveCard_ResolvesChildren(t *testing.T) {
	card := NewObjectiveCard()
	for name, got := range map[string]any{
		"card": card.card, "value": card.value,
		"children": card.children, "samples": card.samples,
		"funnel": card.funnel,
	} {
		if got == nil {
			t.Errorf("NewObjectiveCard left %q unresolved", name)
		}
	}
	if !card.card.Selectable {
		t.Error("objective card should be selectable so clicks open the ticket")
	}
}

func TestObjectiveCard_RecordInputDeclared(t *testing.T) {
	ins := catalog.DeclaredRecordInputs("ObjectiveCard")
	if len(ins) == 0 {
		t.Fatal("ObjectiveCard declares no record input, so the container wizard never offers it as a row template")
	}
	if ins[0].Setter != "SetTitle" {
		t.Errorf("primary input setter = %q, want SetTitle", ins[0].Setter)
	}
}

func TestObjectiveCard_SettersFill(t *testing.T) {
	card := NewObjectiveCard()
	card.SetTitle("Local fixes land")
	card.SetDescription("Week trailing share")
	if card.card.Headline() != "Local fixes land" {
		t.Errorf("headline = %q, want the title", card.card.Headline())
	}
	if card.card.Supporting() != "Week trailing share" {
		t.Errorf("supporting = %q, want the description", card.card.Supporting())
	}

	cur := 0.62
	card.SetValue(&cur, 0.5)
	if card.value.Text != "0.62 / 0.5" {
		t.Errorf("value = %q, want current against target", card.value.Text)
	}
	card.SetValue(nil, 0.5)
	if card.value.Text != "— / 0.5" {
		t.Errorf("missing current = %q, want an em dash rather than a zero that never sampled", card.value.Text)
	}

	card.SetChildren(1)
	if card.children.Text != "1 child" {
		t.Errorf("children = %q, want singular", card.children.Text)
	}
	card.SetChildren(3)
	if card.children.Text != "3 children" {
		t.Errorf("children = %q, want plural", card.children.Text)
	}
}

func TestObjectiveCard_StateBorder(t *testing.T) {
	for state, want := range map[string]theme.ColorToken{
		"missed": theme.ColorError, "met": theme.ColorSuccess,
		"active": theme.ColorWarning, "proposed": theme.ColorOutlineVariant,
	} {
		card := NewObjectiveCard()
		card.SetState(state)
		if card.card.BorderColor != theme.TokenColor(want) {
			t.Errorf("state %q border = %v, want token %v", state, card.card.BorderColor, want)
		}
	}
}

func TestObjectiveCard_BindFunnel(t *testing.T) {
	card := NewObjectiveCard()
	card.BindFunnel("http://localhost:8080/query", "key", "bugs")
	if card.funnel == nil {
		t.Fatal("no funnel chart on the card")
	}
	if card.funnel.VariantName != "Flow" {
		t.Errorf("funnel variant = %q, want Flow", card.funnel.VariantName)
	}
	if card.funnel.Source() == nil {
		t.Error("binding did not set the funnel's frame source")
	}
}

func TestObjectiveCard_BindSamplesGoalLine(t *testing.T) {
	card := NewObjectiveCard()
	card.SetMetric("fix.local_rate")
	card.BindSamples("http://localhost:8080/query", "key", "objectiveSamplesSeries", "obj-1", "7d", 0.5)
	if card.samples.Title != "fix.local_rate" {
		t.Errorf("chart title = %q, want the metric", card.samples.Title)
	}
	if len(card.samples.Layers) != 2 {
		t.Fatalf("chart layers = %d, want line plus goal rule", len(card.samples.Layers))
	}
	rule := card.samples.Layers[1]
	if rule.Horizontal || rule.Value != 0.5 {
		t.Errorf("goal rule = %+v, want a horizontal rule at the target", rule)
	}
}

func TestObjectiveCard_OpenRoutes(t *testing.T) {
	card := NewObjectiveCard()
	fired := 0
	card.OnOpen = func() { fired++ }
	card.open()
	if fired != 1 {
		t.Errorf("open fired %d times, want 1", fired)
	}
	// Nil route must not panic: no ticket surface is wired yet.
	card.OnOpen = nil
	card.open()
}

func TestObjectiveCard_NilTolerant(t *testing.T) {
	card := &ObjectiveCard{}
	cur := 1.0
	card.SetTitle("t")
	card.SetDescription("d")
	card.SetValue(&cur, 2)
	card.SetValue(nil, 2)
	card.SetChildren(2)
	card.SetState("missed")
	card.SetMetric("m")
	card.BindSamples("", "", "", "", "", 0)
	card.BindFunnel("", "", "")
	card.open()
}

func TestObjectiveCard_ChildIDsSurviveData(t *testing.T) {
	childIDs := func() (root, body []string) {
		card := NewObjectiveCard()
		for _, ch := range card.Children() {
			root = append(root, ch.ID())
		}
		if card.card != nil {
			for _, ch := range card.card.Body().Children() {
				body = append(body, ch.ID())
			}
		}
		return root, body
	}
	wantRoot := []string{"objective-card"}
	wantBody := []string{"objective-value", "objective-children", "objective-samples", "objective-funnel"}
	equal := func(got, want []string) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}
	empty := NewObjectiveCard()
	if root, body := childIDs(); !equal(root, wantRoot) || !equal(body, wantBody) {
		t.Fatalf("empty card ids root=%v body=%v, want root=%v body=%v", root, body, wantRoot, wantBody)
	}
	if empty.samples == nil || empty.samples.VariantName != "TimeSeries" {
		t.Errorf("samples variant = %v, want TimeSeries", empty.samples)
	}
	if empty.funnel == nil || empty.funnel.VariantName != "Flow" {
		t.Errorf("funnel variant = %v, want Flow", empty.funnel)
	}
	full := NewObjectiveCard()
	full.SetTitle("Local fixes land")
	full.SetDescription("Week trailing share")
	cur := 0.62
	full.SetValue(&cur, 0.5)
	full.SetChildren(3)
	full.SetState("active")
	full.SetMetric("fix.local_rate")
	full.BindSamples("http://localhost:8080/query", "key", "objectiveSamplesSeries", "obj-1", "7d", 0.5)
	full.BindFunnel("http://localhost:8080/query", "key", "bugs")
	var root, body []string
	for _, ch := range full.Children() {
		root = append(root, ch.ID())
	}
	for _, ch := range full.card.Body().Children() {
		body = append(body, ch.ID())
	}
	if !equal(root, wantRoot) || !equal(body, wantBody) {
		t.Fatalf("fed card ids root=%v body=%v, want root=%v body=%v", root, body, wantRoot, wantBody)
	}
	if full.value.Text != "0.62 / 0.5" {
		t.Errorf("value = %q, want current against target", full.value.Text)
	}
	if full.samples.Source() == nil || full.funnel.Source() == nil {
		t.Error("bindings did not attach both chart sources")
	}
}
