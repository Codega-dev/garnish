package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"

	garnishcards "example.com/garnish/cards"
)

// TestObjectivesStampsCards pins the stamped host: wireCards hands the
// sorted objectives to the container, which stamps one ObjectiveCard per
// row in missed, active, met order; shrinking and emptying the list
// restamps and hides the host.
func TestObjectivesStampsCards(t *testing.T) {
	page := NewObjectives()
	host := page.cardsHost()
	if host == nil {
		t.Fatal("ObjectivesCards host missing")
	}
	empty, _ := core.FindByID(page, "ObjectivesEmpty").(*inputs.Card)
	if empty == nil {
		t.Fatal("ObjectivesEmpty missing")
	}

	headlines := func() []string {
		var out []string
		for _, ch := range host.Children() {
			card, ok := ch.(*garnishcards.ObjectiveCard)
			if !ok {
				t.Fatalf("host child is %T, want *garnishcards.ObjectiveCard", ch)
			}
			inner, _ := core.FindByID(card, "objective-card").(*inputs.Card)
			if inner == nil {
				t.Fatal("objective-card inner card missing")
			}
			out = append(out, inner.Headline())
		}
		return out
	}

	page.wireCards([]Objective{
		{ID: "m1", Title: "Met one", State: "met"},
		{ID: "x1", Title: "Missed one", State: "missed"},
		{ID: "a1", Title: "Active one", State: "active"},
	})
	host.Update()
	kids := host.Children()
	if len(kids) != 3 {
		t.Fatalf("host children = %d, want 3 stamped cards", len(kids))
	}
	for i, ch := range kids {
		if _, ok := ch.(*garnishcards.ObjectiveCard); !ok {
			t.Fatalf("child %d is %T, want *garnishcards.ObjectiveCard", i, ch)
		}
	}
	got := headlines()
	want := []string{"Missed one", "Active one", "Met one"}
	if len(got) != len(want) {
		t.Fatalf("headlines = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("headlines = %q, want %q", got, want)
		}
	}
	if !host.IsVisible() {
		t.Error("host not visible with 3 cards")
	}
	if empty.IsVisible() {
		t.Error("ObjectivesEmpty visible with 3 cards")
	}

	var opened string
	page.OnOpen = func(id string) { opened = id }
	first, _ := kids[0].(*garnishcards.ObjectiveCard)
	if first == nil || first.OnOpen == nil {
		t.Fatal("first card has no OnOpen route")
	}
	first.OnOpen()
	if opened != "x1" {
		t.Errorf("click opened %q, want the missed objective id %q", opened, "x1")
	}

	page.wireCards([]Objective{
		{ID: "n1", Title: "New one", State: "active"},
		{ID: "n2", Title: "New two", State: "met"},
	})
	host.Update()
	kids = host.Children()
	if len(kids) != 2 {
		t.Fatalf("host children = %d, want 2 stamped cards", len(kids))
	}
	got = headlines()
	want = []string{"New one", "New two"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("headlines = %q, want %q", got, want)
	}

	page.wireCards(nil)
	host.Update()
	if len(host.Children()) != 0 {
		t.Fatalf("host children = %d, want 0 after nil", len(host.Children()))
	}
	if host.IsVisible() {
		t.Error("host visible after nil, want hidden")
	}
	if !empty.IsVisible() {
		t.Error("ObjectivesEmpty hidden after nil, want visible")
	}
}
