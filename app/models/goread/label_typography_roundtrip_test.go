package goread

import (
	"fmt"
	"testing"

	"example.com/garnish/app/catalog"
)

// TestParseSource_LabelTypography covers the Variant→Typography field rename on
// Label: the current form (lbl.Typography = …) parses to props["Typography"],
// and a legacy file (lbl.Variant = …) converges onto the same key via the
// consumer-local field renames, so old .glimmer.go keeps loading after the rename.
func TestParseSource_LabelTypography(t *testing.T) {
	cases := []struct{ name, setter string }{
		{"current-typography-field", `lbl.Typography = theme.UITextStyleTitle`},
		{"legacy-variant-field", `lbl.Variant = theme.UITextStyleTitle`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(fmt.Sprintf(`package main

import (
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	lbl := inputs.NewLabel("lbl", "Hi")
	%s
	p.AddChild(lbl)
}
`, tc.setter))
			doc, err := ParseSource("p.glimmer.go", src, catalog.New())
			if err != nil {
				t.Fatalf("ParseSource: %v", err)
			}
			lbl := doc.Root.Children[0]
			if lbl.Props["Typography"] != "UITextStyleTitle" {
				t.Errorf("Typography: got %v want UITextStyleTitle", lbl.Props["Typography"])
			}
			if _, stale := lbl.Props["Variant"]; stale {
				t.Errorf("legacy Props[Variant] should be renamed away, got %v", lbl.Props["Variant"])
			}
		})
	}
}
