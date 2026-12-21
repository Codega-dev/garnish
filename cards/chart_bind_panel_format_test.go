package cards_test

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestChartBindPanelFormatPicker pins the Format picker: picking a format sets
// Format (and clears Unit), picking a unit sets Unit (and clears Format), the
// Decimals picker shows only while a format is set, and clearing clears all
// four fields.
func TestChartBindPanelFormatPicker(t *testing.T) {
	p, dsp := chartPanel(t)
	spec := (*dsp).Series
	if spec == nil {
		t.Fatal("seeded panel has no SeriesSpec")
	}

	format, _ := core.FindByID(p, "ChartFormat").(*inputs.ComboBox)
	decimals, _ := core.FindByID(p, "ChartDecimals").(*inputs.ComboBox)
	if format == nil || decimals == nil {
		t.Fatal("ChartFormat or ChartDecimals missing")
	}

	// Seeded from rssBytes -> Bytes (a unit), so no format and no decimals.
	if spec.Unit != "bytes" {
		t.Fatalf("seeded unit = %q, want bytes", spec.Unit)
	}
	if decimals.IsVisible() {
		t.Error("decimals must hide while no format is set")
	}

	// Currency (USD) -> index 5 in chartFormats.
	p.ApplyFormat(5)
	if spec.Format != "currency" || spec.Unit != "" {
		t.Errorf("currency: spec = %+v", *spec)
	}
	if !decimals.IsVisible() {
		t.Error("decimals must show once a format is set")
	}

	// Milliseconds -> index 2.
	p.ApplyFormat(2)
	if spec.Unit != "ms" || spec.Format != "" {
		t.Errorf("milliseconds: spec = %+v", *spec)
	}
	if decimals.IsVisible() {
		t.Error("decimals must hide for a unit choice")
	}

	// Percent of 1 (×100) -> index 6.
	p.ApplyFormat(6)
	if spec.Format != "percent" || !spec.FromFraction || spec.Unit != "" {
		t.Errorf("percent of 1: spec = %+v", *spec)
	}
	p.ApplyDecimals(2)
	if spec.Decimals != 2 {
		t.Errorf("decimals = %d, want 2", spec.Decimals)
	}

	// Clearing clears all four.
	p.ApplyFormat(-1)
	if spec.Unit != "" || spec.Format != "" || spec.Decimals != 0 || spec.FromFraction {
		t.Errorf("cleared: spec = %+v", *spec)
	}
	if decimals.IsVisible() {
		t.Error("decimals must hide when cleared")
	}
}
