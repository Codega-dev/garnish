package cards

import (
	"testing"

	"example.com/garnish/app/databinding"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/theme"
)

// TestWorkflowStateCard_CatalogProperties pins the bindable surface: five
// string data properties with Get/Set round-tripping through the widget's
// own setters.
func TestWorkflowStateCard_CatalogProperties(t *testing.T) {
	e, ok := glimcat.Get("WorkflowStateCard")
	if !ok {
		t.Fatal("WorkflowStateCard not registered in the glimmer catalog")
	}
	if len(e.Fields) != 5 {
		t.Fatalf("Fields = %d properties, want Title/Category/ActorKind/Handler/StateID", len(e.Fields))
	}
	card := NewWorkflowStateCard()
	cases := []struct {
		prop, value, want string
		check             func() string
	}{
		{"Title", "detected", "Detected", func() string { return card.TitleText() }},
		{"Category", "done", "done", func() string { return card.category }},
		{"ActorKind", "human", "human", func() string { return card.kind }},
		{"Handler", "mci.bugs.fix", "mci.bugs.fix", func() string { return card.Handler() }},
		{"StateID", "st-1", "st-1", func() string { return card.stateID }},
	}
	for _, tc := range cases {
		spec, ok := e.LookupField(tc.prop)
		if !ok || e.Group(tc.prop) != "Fields" {
			t.Fatalf("%s not a Fields property", tc.prop)
		}
		spec.Set(card, tc.value)
		if got := tc.check(); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.prop, got, tc.want)
		}
		if got := spec.Get(card); got != tc.want {
			t.Errorf("Get(%s) = %v, want %q", tc.prop, got, tc.want)
		}
	}
}

// TestWorkflowStateCard_PropertyBindingFeedsBorder proves the payoff: a
// category column bound to the Category property recolors the border
// through the widget's own refresh — the state-card look from data.
func TestWorkflowStateCard_PropertyBindingFeedsBorder(t *testing.T) {
	card := NewWorkflowStateCard()
	if err := databinding.SetWidgetField(card, "WorkflowStateCard", "Category", "done"); err != nil {
		t.Fatalf("SetWidgetField: %v", err)
	}
	if card.Card().BorderColor != theme.TokenColor(theme.ColorSuccess) {
		t.Errorf("border = %v, want Success for done", card.Card().BorderColor)
	}
	if err := databinding.SetWidgetField(card, "WorkflowStateCard", "ActorKind", "human"); err != nil {
		t.Fatalf("SetWidgetField: %v", err)
	}
	if card.ActorIcon() != theme.IconPerson {
		t.Errorf("icon = %q, want person", card.ActorIcon())
	}
}
