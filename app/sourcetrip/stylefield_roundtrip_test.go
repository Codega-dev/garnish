package sourcetrip

import (
	"go/parser"
	"testing"

	"example.com/garnish/app/widgetschema"
)

// Style fields (theme.ColorValue / theme.DimValue) must survive the
// prop → source → prop round-trip: scalarToGoLit emits the authored value,
// parseScalarExpr reads it back unchanged. This is what lets a per-instance
// style override persist to and reload from a .glimmer.go file.
func TestStyleField_PropSourceRoundTrip(t *testing.T) {
	colorF := widgetschema.Field{Name: "Fill", GoType: "theme.ColorValue"}
	dimF := widgetschema.Field{Name: "BorderWidth", GoType: "theme.DimValue"}
	spaceF := widgetschema.Field{Name: "RowH", GoType: "theme.SpaceValue"}

	cases := []struct {
		name     string
		field    widgetschema.Field
		prop     any
		wantLit  string
		wantBack any
	}{
		{
			name:     "token-bound colour",
			field:    colorF,
			prop:     "token:Theme/Primary",
			wantLit:  `theme.ColorValue{Token: "Primary"}`,
			wantBack: "token:Theme/Primary",
		},
		{
			name:     "literal colour",
			field:    colorF,
			prop:     "#112233ff",
			wantLit:  "theme.ColorValue{Literal: color.RGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xff}}",
			wantBack: "#112233ff",
		},
		{
			name:     "dimension",
			field:    dimF,
			prop:     3,
			wantLit:  "theme.DimValue{Literal: 3}",
			wantBack: 3,
		},
		{
			name:     "space multiple",
			field:    spaceF,
			prop:     "space:10",
			wantLit:  "theme.SpaceValue{Units: 10}",
			wantBack: "space:10",
		},
		{
			name:     "space raw px",
			field:    spaceF,
			prop:     "24",
			wantLit:  "theme.SpaceValue{Px: 24, Raw: true}",
			wantBack: "24",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lit, _, ok := fieldToGoLit(tc.field, tc.prop)
			if !ok {
				t.Fatalf("fieldToGoLit(%v): not ok", tc.prop)
			}
			if lit != tc.wantLit {
				t.Fatalf("emit: got %q, want %q", lit, tc.wantLit)
			}
			expr, err := parser.ParseExpr(lit)
			if err != nil {
				t.Fatalf("emitted literal does not parse: %v", err)
			}
			back, ok := parseScalarExpr(expr, tc.field.GoType)
			if !ok {
				t.Fatalf("parseScalarExpr(%q): not ok", lit)
			}
			if back != tc.wantBack {
				t.Errorf("round-trip: got %v (%T), want %v (%T)", back, back, tc.wantBack, tc.wantBack)
			}
		})
	}
}
