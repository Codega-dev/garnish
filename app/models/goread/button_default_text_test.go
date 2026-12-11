package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// TestParseSource_ButtonDefaultsToText proves Plan 447's contract on the
// garnish side of the Button default change:
//
// (a) a Build() whose Button names no variant loads as Text (the new
// NewButton default), not Filled;
// (b) a Button set to Filled is written with its variant and loads as Filled;
// (c) a Button set to Text survives a save and load as Text, whatever
// spelling the writer chooses (explicit ApplyVariant or omission, since
// Text is now the default).
func TestParseSource_ButtonDefaultsToText(t *testing.T) {
	reg := catalog.New()

	// (a) No variant named: loads as Text.
	plain := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	b := inputs.NewButton("b", "OK")
	p.AddChild(b)
}
`)
	doc, err := ParseSource("p.glimmer.go", plain, reg)
	if err != nil {
		t.Fatalf("ParseSource plain: %v", err)
	}
	if len(doc.Root.Children) != 1 {
		t.Fatalf("plain: expected 1 child, got %d", len(doc.Root.Children))
	}
	props := doc.Root.Children[0].Props
	if v, ok := props["Variant"]; ok {
		t.Errorf("plain: Props[Variant] = %v, want absent (unstated variant)", v)
	}
	if vn, ok := props["VariantName"]; ok && vn != "" && vn != "Text" {
		t.Errorf("plain: Props[VariantName] = %v, want absent or Text", vn)
	}
	w := sourcetrip.Construct("*inputs.Button", "b", props)
	b, ok := w.(*inputs.Button)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.Button", w)
	}
	if b.Variant != theme.ButtonText {
		t.Errorf("(a) unstated Button loads as Variant = %v, want ButtonText (%v)", b.Variant, theme.ButtonText)
	}

	// (b) Filled is written with its variant and loads as Filled.
	filled := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	b := inputs.NewButton("b", "OK")
	b.SetVariant(theme.ButtonFilled)
	p.AddChild(b)
}
`)
	docF, err := ParseSource("p.glimmer.go", filled, reg)
	if err != nil {
		t.Fatalf("ParseSource filled: %v", err)
	}
	if got := docF.Root.Children[0].Props["VariantName"]; got != "Filled" {
		t.Fatalf("filled: Props[VariantName] = %v, want Filled", got)
	}
	outF, err := gowrite.EmitFile(reg, docF, "main", "P")
	if err != nil {
		t.Fatalf("EmitFile filled: %v", err)
	}
	if !strings.Contains(string(outF), `"Filled"`) {
		t.Errorf("(b) filled emit omits its variant:\n%s", outF)
	}
	docF2, err := ParseSource("p.glimmer.go", outF, reg)
	if err != nil {
		t.Fatalf("re-parse filled: %v", err)
	}
	wF := sourcetrip.Construct("*inputs.Button", "b", docF2.Root.Children[0].Props)
	bF, ok := wF.(*inputs.Button)
	if !ok {
		t.Fatalf("Construct filled returned %T", wF)
	}
	if bF.Variant != theme.ButtonFilled {
		t.Errorf("(b) filled round-trip loads as %v, want ButtonFilled", bF.Variant)
	}

	// (c) Text survives a save and load as Text, whatever the writer emits.
	texted := []byte(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	b := inputs.NewButton("b", "OK")
	b.SetVariant(theme.ButtonText)
	p.AddChild(b)
}
`)
	docT, err := ParseSource("p.glimmer.go", texted, reg)
	if err != nil {
		t.Fatalf("ParseSource text: %v", err)
	}
	if got := docT.Root.Children[0].Props["VariantName"]; got != "Text" {
		t.Fatalf("text: Props[VariantName] = %v, want Text", got)
	}
	outT, err := gowrite.EmitFile(reg, docT, "main", "P")
	if err != nil {
		t.Fatalf("EmitFile text: %v", err)
	}
	// The writer may pin Text explicitly or omit it (Text is the default);
	// either spelling must load as Text. Only a Filled spelling is wrong.
	if strings.Contains(string(outT), `"Filled"`) {
		t.Errorf("(c) text emit wrongly names Filled:\n%s", outT)
	}
	docT2, err := ParseSource("p.glimmer.go", outT, reg)
	if err != nil {
		t.Fatalf("re-parse text: %v", err)
	}
	wT := sourcetrip.Construct("*inputs.Button", "b", docT2.Root.Children[0].Props)
	bT, ok := wT.(*inputs.Button)
	if !ok {
		t.Fatalf("Construct text returned %T", wT)
	}
	if bT.Variant != theme.ButtonText {
		t.Errorf("(c) text round-trip loads as %v, want ButtonText", bT.Variant)
	}
}
