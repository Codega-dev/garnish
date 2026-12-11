package pages

import (
	"testing"

	"example.com/garnish/app/themestate"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestBaseFontFieldUnitIsTextUnits guards the base-size row's unit: it is a
// text-unit label (never "px"), and the seeded row shows it unclipped at the
// page's default width.
func TestBaseFontFieldUnitIsTextUnits(t *testing.T) {
	f := baseFontField()
	if f.unit == "px" {
		t.Fatalf("baseFontField().unit = %q, want a text-unit label (text units, 16 = body), not pixels", f.unit)
	}
	if f.unit == "" {
		t.Fatal("baseFontField().unit is empty, want a text-unit label")
	}

	t.Cleanup(func() { render.SetUIScale(1.0); themestate.Init() })
	render.SetUIScale(1.0)
	themestate.Init()

	// The row as theme_page.glimmer.go Build declares it and theme_page.go:900
	// seeds it: the fixed-88 NumberInput under the "theme-base-font" prefix.
	root := core.NewBaseWidget("root")
	in := inputs.NewNumberInput("theme-base-font-in")
	in.SetHelperText("1 rem = body")
	in.SetLabel("Base Size")
	in.SetValue(16)
	in.SetFixedSize(88, 0)
	in.SetStretch(0, 1)
	root.AddChild(in)
	seedIntRow(root, f, "theme-base-font", themestate.Logical())

	// intField.unit is the text shown after the input: surface it as the
	// trailing adornment, then lay out at the page's default width.
	in.SetSuffix(f.unit)
	root.Layout(render.Rect{X: 0, Y: 0, W: 1000, H: 700})

	suffix := core.FindByID(root, "theme-base-font-in_suffix")
	if suffix == nil {
		t.Fatalf("no suffix widget under the seeded row after SetSuffix(%q)", f.unit)
	}
	if want := render.MeasureUITextWidth(f.unit); suffix.Bounds().W < want {
		t.Errorf("unit label %q needs width %d, suffix bounds are %v (truncated)", f.unit, want, suffix.Bounds())
	}
	if want, got := 88, in.DigitsWidth(); got > want {
		t.Errorf("seeded row needs width %d for value + %q, fixed width is %d (unit overlaps the value)", got, f.unit, want)
	}
}
