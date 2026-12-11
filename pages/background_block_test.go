package pages

import (
	"image/color"
	"testing"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"

	"example.com/garnish/cards"
)

// TestStyleMapFillRoundTrip exercises the inspector's background round-trip:
// writeFillToStyleMap then fillFromStyleMap must reproduce each fill kind, and
// switching kinds must clear the other representations so only one persists.
func TestStyleMapFillRoundTrip(t *testing.T) {
	t.Parallel() // local style-map round-trip; valid hex never reaches the theme fallback
	sm := map[string]interface{}{}

	// Image.
	writeFillToStyleMap(sm, render.Fill{ImagePath: "assets/bg.png", ImageFit: render.BackgroundTile})
	if sm["bgImage"] != "assets/bg.png" || sm["bgFit"] != "Tile" {
		t.Fatalf("image write: got bgImage=%v bgFit=%v", sm["bgImage"], sm["bgFit"])
	}
	if got := fillFromStyleMap(sm, nil); got.ImagePath != "assets/bg.png" || got.ImageFit != render.BackgroundTile {
		t.Errorf("image read: got %+v", got)
	}

	// Switch to gradient — image keys must be gone.
	g := render.Gradient{Start: color.RGBA{R: 0x11, A: 0xff}, End: color.RGBA{B: 0x22, A: 0xff}, Direction: "horizontal"}
	writeFillToStyleMap(sm, render.Fill{Gradient: &g})
	if _, ok := sm["bgImage"]; ok {
		t.Errorf("gradient write left a stale bgImage key")
	}
	if sm["gradDir"] != "horizontal" {
		t.Errorf("gradient write: gradDir=%v", sm["gradDir"])
	}
	if got := fillFromStyleMap(sm, nil); !got.IsGradient() || got.Gradient.Direction != "horizontal" {
		t.Errorf("gradient read: got %+v", got)
	}

	// Switch to solid — gradient keys must be gone.
	writeFillToStyleMap(sm, render.Fill{Color: color.RGBA{R: 0xab, G: 0xcd, B: 0xef, A: 0xff}})
	if _, ok := sm["gradStart"]; ok {
		t.Errorf("solid write left a stale gradient key")
	}
	if got := fillFromStyleMap(sm, nil); got.IsGradient() || got.IsImage() {
		t.Errorf("solid read should be a plain color, got %+v", got)
	}
}

// TestBackgroundBlock_TokenBackgroundRoundTrips proves the inspector's background
// block persists a THEME TOKEN solid background as a token (not a flattened hex),
// and seeds the selector's Color tab back from that token — the bug 3 fix. The
// whole point is that a token-bound background keeps following the theme.
func TestBackgroundBlock_TokenBackgroundRoundTrips(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	// Seed the block from a token-bound background and read back the value the
	// selector's Color tab now holds.
	ref := theme.RefForToken(theme.ColorPrimary)
	sm := map[string]interface{}{"background": ref}
	blk := buildBackgroundBlock(sm, nil, nil)
	sel, ok := blk.(*cards.BackgroundSelector)
	if !ok {
		t.Fatalf("background block = %T, want *cards.BackgroundSelector", blk)
	}
	if got := sel.ColorValue(); !got.IsToken() || got.Token != theme.ColorPrimary {
		t.Errorf("seeded Color tab = %+v, want the Primary token (a hex seed would lose it)", got)
	}

	// Writing a token-bound solid persists the token string, not a hex.
	writeSolidColorValue(sm, theme.TokenColor(theme.ColorError))
	if got := sm["background"]; got != theme.RefForToken(theme.ColorError) {
		t.Errorf("persisted background = %v, want the Error token ref", got)
	}
	// And it round-trips back to the same token through the style map.
	if cv, ok := theme.ParseColorValue(sm["background"].(string)); !ok || cv.Token != theme.ColorError {
		t.Errorf("re-read background = %+v ok=%v, want the Error token", cv, ok)
	}

	// A literal solid still persists as canonical hex.
	writeSolidColorValue(sm, theme.LiteralColor(color.RGBA{R: 0xab, G: 0xcd, B: 0xef, A: 0xff}))
	if got := sm["background"]; got != "#abcdefff" {
		t.Errorf("literal background = %v, want #abcdefff", got)
	}
}
