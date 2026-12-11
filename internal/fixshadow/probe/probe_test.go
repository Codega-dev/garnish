package probe

import (
	"testing"

	gen "example.com/garnish/internal/fixshadow/gen"
	"github.com/ricochet2200/glimmer/canvas"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// Screens a demo patch before it wastes a round trip through the GUI: does the
// widget render at all, and does the fix change what it paints? Four candidates
// in a row failed one of those two and I only found out by looking at a shot.
func TestCandidate_RendersAndDiffers(t *testing.T) {
	theme.SetTheme(themes.Light())
	const widget = "Badge" // the catalog name the queued fix is about

	before, ok := gen.Before["demo-visible"]
	if !ok {
		// The untagged build links the empty registry, so there is nothing to
		// compare. Not a failure: this test only means anything in a review
		// build (go test -tags fixshadow, after garnish has generated shadows).
		t.Skip("no shadow for demo-visible — run with -tags fixshadow after a review build")
	}
	w, ok := glimcat.Get(widget)
	if !ok {
		t.Fatalf("no catalog widget %q", widget)
	}
	live := paint(t, w.New("live"))
	shadow := paint(t, before("shadow"))

	t.Logf("%s: live=%d colours, shadow=%d colours", widget, len(live), len(shadow))
	if len(live) == 0 {
		t.Errorf("%s paints nothing when dropped — the badge would float over blank canvas", widget)
	}
	if sameColours(live, shadow) {
		t.Errorf("%s paints IDENTICALLY either side of the fix — the toggle would look broken", widget)
	}
	for c := range live {
		if _, both := shadow[c]; !both {
			t.Logf("  only in the fixed build: %v", c)
		}
	}
	for c := range shadow {
		if _, both := live[c]; !both {
			t.Logf("  only in the original:    %v", c)
		}
	}
}

func paint(t *testing.T, w core.Widget) map[[3]uint8]bool {
	t.Helper()
	surf := canvas.NewCPUSurface(240, 120)
	sz := w.Measure(render.Constraints{MaxW: 200, MaxH: 100})
	if sz.W < 1 || sz.H < 1 {
		sz = render.Size{W: 200, H: 40}
	}
	w.Layout(render.Rect{X: 8, Y: 8, W: sz.W, H: sz.H})
	w.Draw(surf)

	out := map[[3]uint8]bool{}
	img := surf.Image()
	for y := 0; y < 120; y++ {
		for x := 0; x < 240; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if a>>8 < 250 {
				continue
			}
			out[[3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}] = true
		}
	}
	return out
}

func sameColours(a, b map[[3]uint8]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for c := range a {
		if !b[c] {
			return false
		}
	}
	return true
}
