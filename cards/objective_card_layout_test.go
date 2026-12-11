package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestObjectiveCardChartsSplitTheCard guards the fill rule for the
// objective card: the two charts split the card evenly instead of the
// first one taking all of it.
func TestObjectiveCardChartsSplitTheCard(t *testing.T) {
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })
	card := NewObjectiveCard()
	card.Layout(render.Rect{W: 700, H: 900})
	samples := core.FindByID(card, "objective-samples")
	if samples == nil {
		t.Fatal("objective-samples missing from the card tree")
	}
	funnel := core.FindByID(card, "objective-funnel")
	if funnel == nil {
		t.Fatal("objective-funnel missing from the card tree")
	}
	if !samples.Base().IsVisible() {
		t.Error("objective-samples not visible")
	}
	if !funnel.Base().IsVisible() {
		t.Error("objective-funnel not visible")
	}
	cb := card.Bounds()
	for name, w := range map[string]core.Widget{"objective-samples": samples, "objective-funnel": funnel} {
		bb := w.Bounds()
		if bb.X < cb.X || bb.Y < cb.Y || bb.X+bb.W > cb.X+cb.W || bb.Y+bb.H > cb.Y+cb.H {
			t.Errorf("%s bounds %+v lie outside card bounds %+v", name, bb, cb)
		}
	}
	dh := samples.Bounds().H - funnel.Bounds().H
	if dh < 0 {
		dh = -dh
	}
	if dh > 1 {
		t.Errorf("chart heights differ by %d, want at most 1 (samples %d, funnel %d)", dh, samples.Bounds().H, funnel.Bounds().H)
	}
}
