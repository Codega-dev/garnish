package goread

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/sourcetrip"
)

// expressionSizesGo carries every size-call shape the modelled hints path
// cannot take: a Space(n) call, a named constant, and an arithmetic
// expression — plus a literal SetMinSize (which has no modelled path at
// all) and a literal SetFixedSize control (which keeps the hints path).
// The source is already in canonical emit order, so the re-emit must be
// byte-identical: a no-op save changes nothing.
const expressionSizesGo = `package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	pad := inputs.NewContainer("pad")
	pad.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	pad.SetFixedSize(0, theme.Active().Tokens.Space(4))
	rt.AddChild(pad)
	bar := inputs.NewContainer("bar")
	bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	bar.SetFixedSize(dialogWidth, 0)
	rt.AddChild(bar)
	ed := inputs.NewContainer("ed")
	ed.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	ed.SetMinSize(2*colWidth+8, 480)
	rt.AddChild(ed)
	fixed := inputs.NewContainer("fixed")
	fixed.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	fixed.SetFixedSize(272, 0)
	rt.AddChild(fixed)
}
`

func TestParseSource_ExpressionSizes_RoundTripIdentical(t *testing.T) {
	doc, drops, err := ParseSourceWithDrops("rt.glimmer.go", []byte(expressionSizesGo), catalog.New())
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	for _, d := range drops {
		if d.Reason == sourcetrip.DropUnknownCall {
			t.Errorf("unexpected unknown-call drop %q — size calls must be modelled or opaque, never dropped", d.Stmt)
		}
	}
	if len(doc.Root.Children) != 4 {
		t.Fatalf("expected 4 children, got %d", len(doc.Root.Children))
	}
	got := string(writeViaCatalog(t, doc))
	if got != expressionSizesGo {
		t.Errorf("re-emit is not byte-identical:\n--- want ---\n%s\n--- got ---\n%s", expressionSizesGo, got)
	}
}
