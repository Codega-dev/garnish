package databinding

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// TestSetWidgetField_AccordionTitle feeds a workflow row's name into an
// Accordion's Title through the property address — the forcing scenario:
// a record scope on the Accordion itself, name → Title, same node.
func TestSetWidgetField_AccordionTitle(t *testing.T) {
	a := inputs.NewAccordion("a1", "Section")
	if err := SetWidgetField(a, "Accordion", "Title", "detected"); err != nil {
		t.Fatalf("SetWidgetField: %v", err)
	}
	if a.Title != "detected" {
		t.Errorf("Title = %q, want the bound name", a.Title)
	}
}

// TestSetWidgetField_CoercesScalarsIntoStyleSlots pins the runtime
// coercions hand-authored values and function returns rely on: token refs
// and hex into colors, ints/floats/strings into dims. Garbage errors
// instead of painting nonsense.
func TestSetWidgetField_CoercesScalarsIntoStyleSlots(t *testing.T) {
	card := inputs.NewCard("c1")
	if err := SetWidgetField(card, "Card", "Fill", "token:Theme/Primary"); err != nil {
		t.Fatalf("token ref: %v", err)
	}
	if card.Fill != theme.TokenColor(theme.ColorPrimary) {
		t.Errorf("Fill = %v, want the Primary token", card.Fill)
	}
	if err := SetWidgetField(card, "Card", "BorderWidth", "2"); err != nil {
		t.Fatalf("dim string: %v", err)
	}
	if card.BorderWidth != (theme.DimValue{Literal: 2}) {
		t.Errorf("BorderWidth = %v, want literal 2", card.BorderWidth)
	}
	for _, tc := range []struct {
		name  string
		field string
		val   any
	}{
		{"garbage color", "Fill", "not-a-color"},
		{"garbage dim", "BorderWidth", "wide"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := SetWidgetField(card, "Card", tc.field, tc.val); err == nil {
				t.Error("want an error, got nil")
			}
		})
	}
}

// TestSetWidgetField_ErrorsNeverPanic pins the refusal contract: unknown
// type, unknown property, nil widget, and wrong-typed value all report
// errors a generated Apply closure can ignore — none may panic.
func TestSetWidgetField_ErrorsNeverPanic(t *testing.T) {
	a := inputs.NewAccordion("a1", "Section")
	for _, tc := range []struct {
		name  string
		typ   string
		field string
		val   any
	}{
		{"unknown type", "Nope", "Title", "x"},
		{"unknown field", "Accordion", "Nope", "x"},
		{"wrong type", "Accordion", "Title", 42},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := SetWidgetField(a, tc.typ, tc.field, tc.val); err == nil {
				t.Errorf("want an error, got nil")
			}
		})
	}
	if err := SetWidgetField(nil, "Accordion", "Title", "x"); err == nil {
		t.Error("nil widget should error, not panic")
	}
}


// TestSetWidgetField_Visible opens the common Visible field: a row may show or
// hide a widget per row.
func TestSetWidgetField_Visible(t *testing.T) {
	b := inputs.NewButton("b", "x")
	if err := SetWidgetField(b, "Button", "Visible", false); err != nil {
		t.Fatalf("SetWidgetField: %v", err)
	}
	if b.IsVisible() {
		t.Errorf("IsVisible = true, want false")
	}
	if err := SetWidgetField(b, "Button", "Visible", true); err != nil {
		t.Fatalf("SetWidgetField: %v", err)
	}
	if !b.IsVisible() {
		t.Errorf("IsVisible = false, want true")
	}
}
