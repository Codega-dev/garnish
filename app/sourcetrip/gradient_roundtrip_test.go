package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// gradientStorage is the FillGradient the round-trip test authors: a
// three-stop, 45-degree, token-bound gradient — stops at offsets 0, 0.5 and 1,
// the middle one at Opacity 0.5 — in the canonical theme.GradientValue.String
// form.
const gradientStorage = "45deg;token:Theme/Primary 0;token:Theme/SurfaceDim 0.5 0.5;token:Theme/OnSurface 1"

// TestFillGradientAndFrostRoundTrip pins the Container gradient and frost
// round-trip: a three-stop, 45-degree, token-bound FillGradient (one stop with
// Opacity 0.5) and Frost 4 emit Go source and parse back to the same props; a
// Container with no FillGradient emits no gradient line. The token refs
// resolve against a loaded theme, as in the designer.
func TestFillGradientAndFrostRoundTrip(t *testing.T) {
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())

	props := map[string]interface{}{
		"FillGradient": gradientStorage,
		"Frost":        4,
	}
	lines, _, _ := Emit("*inputs.Container", "c1", "c1", props)
	if len(lines) == 0 {
		t.Fatal("Emit produced no lines")
	}
	// The gradient emits as one composite line: the authored angle, every
	// stop's token colour, and the one non-zero Opacity.
	wantGradient := `c1.FillGradient = theme.GradientValue{Angle: 45, Stops: []theme.GradientStopValue{` +
		`theme.GradientStopValue{Offset: 0, Color: theme.ColorValue{Token: "Primary"}}, ` +
		`theme.GradientStopValue{Offset: 0.5, Color: theme.ColorValue{Token: "SurfaceDim"}, Opacity: 0.5}, ` +
		`theme.GradientStopValue{Offset: 1, Color: theme.ColorValue{Token: "OnSurface"}}}}`
	var frostLines []string
	gradientLines := 0
	for _, ln := range lines {
		switch {
		case ln == wantGradient:
			gradientLines++
		case strings.HasPrefix(ln, "c1.Frost = "):
			frostLines = append(frostLines, ln)
		}
	}
	if gradientLines != 1 {
		t.Errorf("FillGradient line: got %d of %d line(s) equal to the composite, want 1\nlines: %q", gradientLines, len(lines), lines)
	}
	if len(frostLines) != 1 || frostLines[0] != "c1.Frost = 4" {
		t.Errorf("Frost line: got %q, want %q", frostLines, "c1.Frost = 4")
	}

	id, got, err := parseLinesAsNode(t, "*inputs.Container", lines)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if id != "c1" {
		t.Errorf("id: got %q, want c1", id)
	}
	if got["FillGradient"] != gradientStorage {
		t.Errorf("FillGradient round-trip: got %v, want %q", got["FillGradient"], gradientStorage)
	}
	if got["Frost"] != 4 {
		t.Errorf("Frost round-trip: got %v (%T), want 4", got["Frost"], got["Frost"])
	}

	// A Container with no FillGradient emits no gradient line.
	plain, _, _ := Emit("*inputs.Container", "c2", "c2", map[string]interface{}{})
	for _, ln := range plain {
		if strings.Contains(ln, "Gradient") {
			t.Errorf("no-gradient emit has a gradient line: %q", ln)
		}
	}
}

// TestOneStopGradientRoundTrip pins the single-stop edge: a one-stop value
// round-trips as it is.
func TestOneStopGradientRoundTrip(t *testing.T) {
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())

	const one = "90deg;token:Theme/Error 0.25"
	lines, _, _ := Emit("*inputs.Container", "c1", "c1", map[string]interface{}{"FillGradient": one})
	_, got, err := parseLinesAsNode(t, "*inputs.Container", lines)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got["FillGradient"] != one {
		t.Errorf("one-stop round-trip: got %v, want %q", got["FillGradient"], one)
	}
}

// TestInvalidGradientRejected pins the invalid-values side: a FillGradient
// prop theme.ParseGradientValue refuses ("nope" is not a colour) is reported
// by InvalidValues, naming the widget, field, value and the storage form, as
// a bad colour is.
func TestInvalidGradientRejected(t *testing.T) {
	got := InvalidValues("*inputs.Container", "c1", map[string]interface{}{
		"FillGradient": "45deg;nope 0",
	})
	if len(got) != 1 {
		t.Fatalf("InvalidValues = %+v, want one report", got)
	}
	iv := got[0]
	if iv.WidgetID != "c1" || iv.Field != "FillGradient" || iv.Value != "45deg;nope 0" {
		t.Errorf("report = %+v, want c1 / FillGradient / 45deg;nope 0", iv)
	}
	if iv.Kind != "gradient" {
		t.Errorf("Kind = %q, want gradient", iv.Kind)
	}
	if !strings.Contains(iv.Want, "deg") {
		t.Errorf("Want = %q, want the storage form", iv.Want)
	}
}
