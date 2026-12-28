package variantio

import (
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Emit then Parse must reproduce the input variants over the supported scope.
// Style is expressed as FieldOverrides carrying theme.ColorValue / theme.DimValue
// (the unified model), alongside scalar and enum overrides.
func TestEmitParseRoundTrip(t *testing.T) {
	in := []catalog.Variant{
		{
			Base:    "Button",
			Name:    "Danger",
			Summary: "Destructive.",
			FieldOverrides: []catalog.FieldOverride{
				{Field: "FullWidth", Value: true},
				{Field: "Text", Value: "Delete"},
				{Field: "Count", Value: 7},
				{Field: "Ratio", Value: 0.5},
				// Whole-number floats must stay float64 across the round trip
				// (regression: they used to emit as "3"/"-4" and reload as int,
				// crashing ApplyVariant's typed Set).
				{Field: "Zoom", Value: float64(3)},
				{Field: "Offset", Value: float64(-4)},
				// Style-field overrides: a token ColorValue, a literal ColorValue, and
				// a DimValue — emitted as value composite literals and parsed back
				// (the unified-model replacement for the old StyleLayer half).
				{Field: "Fill", Value: theme.ColorValue{Token: theme.ColorError}},
				{Field: "TextColor", Value: theme.ColorValue{Literal: color.RGBA{R: 10, G: 20, B: 30, A: 255}}},
				{Field: "BorderWidth", Value: theme.DimValue{Literal: 2}},
				// A real enum field: emits the typed constant theme.ButtonSizeLarge
				// and parses back to the same typed value.
				{Field: "Size", Value: theme.ButtonSizeLarge},
			},
			InspectorFields: []string{"Text", "Enabled"},
		},
		{
			Base: "Container",
			Name: "Card",
			FieldOverrides: []catalog.FieldOverride{
				{Field: "Elevation", Value: theme.DimValue{Token: theme.DimSpacingBase}},
				{Field: "OverflowX", Value: inputs.OverflowAuto},
			},
		},
		{
			Base: "RuleEditor",
			Name: "Full",
			// Descendant styling round-trips as its own section: enum
			// values resolve against the CHILD base (ComboBox/TextInput
			// here, not RuleEditor), scalars pass through.
			Descendants: []catalog.DescendantRule{
				{Role: "rule-field", Base: "ComboBox", Overrides: []catalog.FieldOverride{
					{Field: "Variant", Value: theme.TextInputOutlined},
				}},
				{Role: "rule-message", Base: "TextInput", Overrides: []catalog.FieldOverride{
					{Field: "Variant", Value: theme.TextInputOutlined},
					{Field: "Size", Value: theme.TextInputSizeSmall},
				}},
				{Role: "rule-adder", Base: "Button", Overrides: []catalog.FieldOverride{
					{Field: "Enabled", Value: false},
					{Field: "Size", Value: theme.ButtonSizeSmall},
				}},
			},
		},
		{
			Base: "Tree",
			Name: "DescCase",
			// Virtual child kinds round-trip as their own section: the
			// CellBorder enum resolves against the owning parent's
			// (Tree's) schema, since kinds declare no schema of their own.
			Descendants: []catalog.DescendantRule{
				{Role: "cell", Base: "TreeCell", Overrides: []catalog.FieldOverride{
					{Field: "CellBorder", Value: inputs.CellBorderDashed},
					{Field: "CellBorderColor", Value: theme.ColorValue{Token: theme.ColorError}},
					{Field: "CellGap", Value: 1},
				}},
			},
		},
		{
			Base:  "Tree",
			Name:  "Strata",
			Owner: "mci",
			FieldOverrides: []catalog.FieldOverride{
				{Field: "CellGap", Value: 1},
			},
			ChildRules: []catalog.CondRule{
				{Column: 1, Op: "less_than", Value: "30", Fill: theme.ColorValue{Token: theme.ColorErrorContainer}, Opacity: 0.65},
				{Column: 2, Op: "is_one_of", Values: []string{"a", "b"}, Border: theme.ColorValue{Token: theme.ColorError}, NoBorder: true},
				{Tag: "under", Fill: theme.ColorValue{Token: theme.ColorErrorContainer}, Opacity: 0.65},
				{Column: 1, States: []string{"selected"}, Fill: theme.ColorValue{Token: theme.ColorErrorContainer}},
			},
		},
	}

	src := Emit(Package{Name: "pages"}, in)
	got, err := Parse("variants_gen.go", src)
	if err != nil {
		t.Fatalf("Parse: %v\n--- emitted ---\n%s", err, src)
	}
	if !reflect.DeepEqual(got, in) {
		t.Fatalf("round-trip mismatch:\n got: %#v\nwant: %#v\n--- emitted ---\n%s", got, in, src)
	}
}

// A style-less variant (no theme/color literals) must not emit unused imports —
// that produced a non-compiling variants_gen.go and broke the whole package
// build. Only catalog is referenced, so only catalog is imported.
func TestEmitStyleLessNoUnusedImports(t *testing.T) {
	src := string(Emit(Package{Name: "pages"}, []catalog.Variant{{Base: "Container", Name: "Rick"}}))
	if strings.Contains(src, `"image/color"`) {
		t.Errorf("style-less variant emitted an unused image/color import:\n%s", src)
	}
	if strings.Contains(src, `glimmer/theme"`) {
		t.Errorf("style-less variant emitted an unused theme import:\n%s", src)
	}
	if !strings.Contains(src, `glimmer/catalog"`) {
		t.Errorf("catalog import missing:\n%s", src)
	}
	if _, err := Parse("variants_gen.go", []byte(src)); err != nil {
		t.Fatalf("Parse: %v\n%s", err, src)
	}
}

// The emitted source must be valid, gofmt-parseable Go (Parse uses go/parser,
// so a successful Parse of a non-trivial variant already exercises this).
func TestEmitEmpty(t *testing.T) {
	src := Emit(Package{Name: "pages"}, nil)
	got, err := Parse("variants_gen.go", src)
	if err != nil {
		t.Fatalf("Parse of empty file: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no variants, got %d", len(got))
	}
}

// TestVariantEmitRefusesUnknownToken: a variant save refuses a colour token no
// theme defines — in a field override, a child rule, or a field conditional —
// naming the variant, field and value, and emits nothing; valid tokens save.
func TestVariantEmitRefusesUnknownToken(t *testing.T) {
	bad := []catalog.Variant{
		{Base: "Chip", Name: "Odd", FieldOverrides: []catalog.FieldOverride{
			{Field: "Fill", Value: theme.ColorValue{Token: "Tertiary"}},
		}},
		{Base: "Tree", Name: "Rules", ChildRules: []catalog.CondRule{
			{Column: 1, Op: "less_than", Value: "3", Fill: theme.ColorValue{Token: "Nope"}},
		}},
		{Base: "Chip", Name: "Cond", FieldConditionals: map[string][]catalog.Conditional{
			"Fill": {{When: "true", Value: "token:Theme/Nope"}},
		}},
	}
	src, err := EmitChecked(Package{Name: "pages"}, bad)
	if err == nil {
		t.Fatalf("EmitChecked accepted an unknown token:\n%s", src)
	}
	if src != nil {
		t.Errorf("a refused emit returned source:\n%s", src)
	}
	msg := err.Error()
	for _, want := range []string{`"Chip/Odd"`, "field Fill", `"Tertiary"`, "Primary", "and 2 more", "fix it before saving"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not mention %q", msg, want)
		}
	}
	for _, one := range bad[1:] {
		if err := CheckColorTokens([]catalog.Variant{one}); err == nil {
			t.Errorf("CheckColorTokens accepted %s/%s", one.Base, one.Name)
		}
	}
	// The variant-file save itself refuses before the compile check and leaves
	// the prior file byte-identical.
	dir := t.TempDir()
	prior := []byte("// prior variants file\npackage pages\n")
	if err := os.WriteFile(filepath.Join(dir, FileName), prior, 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := WriteFile(dir, FileName, Package{"pages", "example.com/garnish/pages"}, nil, bad); err == nil || !strings.Contains(err.Error(), `"Tertiary"`) {
		t.Errorf("WriteFile error = %v, want a refusal naming Tertiary", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, FileName)); string(got) != string(prior) {
		t.Errorf("a refused variant save changed the file:\n%s", got)
	}
	good := []catalog.Variant{{Base: "Chip", Name: "Fine", FieldOverrides: []catalog.FieldOverride{
		{Field: "Fill", Value: theme.ColorValue{Token: theme.ColorPrimary}},
	}}}
	if _, err := EmitChecked(Package{Name: "pages"}, good); err != nil {
		t.Fatalf("EmitChecked refused a valid token: %v", err)
	}
}
