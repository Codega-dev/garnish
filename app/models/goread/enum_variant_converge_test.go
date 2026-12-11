package goread

import (
	"fmt"
	"testing"

	"example.com/garnish/app/catalog"
)

// TestParseSource_EnumVariantConverges proves the enum-variant → catalog-variant
// migration across widget families and both authoring forms: a legacy
// SetVariant(enum) call or a bare `w.Variant = enum` assignment converges onto
// the unified props["VariantName"] and retires props["Variant"], so the node
// re-emits via catalog.ApplyVariant and shows in the merged inspector picker.
//
// It covers both matcher paths in sourcetrip.variantNameForEnumConst:
//   - base-prefixed consts (TreeList, ChipOutlined) — the fast path;
//   - reused-enum consts whose prefix isn't the base name (RadioRing on
//     RadioButton) — the CamelCase-suffix general path.
func TestParseSource_EnumVariantConverges(t *testing.T) {
	cases := []struct {
		name    string
		ctor    string // widget construction line
		setter  string // the variant authoring line
		wantVar string
	}{
		{"tree-setvariant", `w := inputs.NewTree("w")`, `w.SetVariant(inputs.TreeList)`, "List"},
		{"chip-field", `w := inputs.NewChip("w", "Chip")`, `w.Variant = inputs.ChipOutlined`, "Outlined"},
		{"radio-setvariant-mismatch", `w := inputs.NewRadioButton("w", nil)`, `w.SetVariant(inputs.RadioCard)`, "Card"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(fmt.Sprintf(`package main

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

func (p *P) Build() {
	p.SetLayout(layout.NewVerticalLayout(0))
	%s
	%s
	p.AddChild(w)
}
`, tc.ctor, tc.setter))
			doc, err := ParseSource("p.glimmer.go", src, catalog.New())
			if err != nil {
				t.Fatalf("ParseSource: %v", err)
			}
			if len(doc.Root.Children) != 1 {
				t.Fatalf("expected 1 child, got %d", len(doc.Root.Children))
			}
			w := doc.Root.Children[0]
			if w.Props["VariantName"] != tc.wantVar {
				t.Errorf("VariantName: got %v want %v", w.Props["VariantName"], tc.wantVar)
			}
			if _, stillEnum := w.Props["Variant"]; stillEnum {
				t.Errorf("legacy Props[Variant] should be retired, got %v", w.Props["Variant"])
			}
		})
	}
}
