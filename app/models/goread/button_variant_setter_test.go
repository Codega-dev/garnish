package goread

import (
	"testing"

	"example.com/garnish/app/catalog"
)

// TestParseSource_ButtonSetVariantRoundTrips guards the fix for the
// "designer save strips button variants" bug: a hand-authored setter-form
// variant (b.SetVariant(theme.ButtonText)) must be captured just like the
// field-assignment form (b.Variant = theme.ButtonText). The parser records it
// as props["Variant"], which the legacy convergence maps to the unified
// VariantName so the next emit re-applies it via catalog.ApplyVariant instead
// of dropping it silently.
func TestParseSource_ButtonSetVariantRoundTrips(t *testing.T) {
	src := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	back := inputs.NewButton("back", "Back")
	back.SetVariant(theme.ButtonText)
	p.AddChild(back)
}
`)
	doc, err := ParseSource("p.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
	}
	back := doc.Root.Children[0]
	if back.Props["VariantName"] != "Text" {
		t.Errorf("button VariantName after SetVariant round-trip: got %v want Text", back.Props["VariantName"])
	}
}
