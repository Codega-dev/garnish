package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/render"
)

// TestBgFitName_RoundTrip locks the fit name <-> enum mapping both the
// inspector (persist) and applyStyleProps/emit (read) depend on.
func TestBgFitName_RoundTrip(t *testing.T) {
	for _, f := range []render.BackgroundFit{render.BackgroundCover, render.BackgroundContain, render.BackgroundStretch, render.BackgroundTile} {
		if got := BgFitFromName(BgFitName(f)); got != f {
			t.Errorf("round-trip fit %d -> %q -> %d", f, BgFitName(f), got)
		}
	}
	// Unknown / empty defaults to Cover.
	if BgFitFromName("") != render.BackgroundCover || BgFitFromName("bogus") != render.BackgroundCover {
		t.Errorf("unknown fit name should default to Cover")
	}
}

// TestEmitStyleProps_ImageBackground verifies an image background emits a
// loader call (after any SetStyle) so generated code reproduces it.
func TestEmitStyleProps_ImageBackground(t *testing.T) {
	props := map[string]interface{}{
		StyleKey: map[string]interface{}{
			// Token-bound: a style slot no longer emits a colour literal, so a
			// literal backdrop would produce no SetStyle for the image to
			// compose over.
			"background": "token:Theme/Surface",
			"bgImage":    "assets/bg.png",
			"bgFit":      "Contain",
		},
	}
	lines, _ := emitStyleProps("w", props)
	joined := strings.Join(lines, "\n")
	want := `inputs.SetWidgetBackgroundImage(w, "assets/bg.png", render.BackgroundContain)`
	if !strings.Contains(joined, want) {
		t.Errorf("emitStyleProps missing image bg call.\nwant substring: %s\ngot:\n%s", want, joined)
	}
	// The base color still emits its SetStyle so the image composes over it.
	if !strings.Contains(joined, ".SetStyle(") {
		t.Errorf("expected a SetStyle line for the backdrop color; got:\n%s", joined)
	}
}

// TestEmitStyleProps_NoImage leaves the image call out when no path is set.
func TestEmitStyleProps_NoImage(t *testing.T) {
	props := map[string]interface{}{StyleKey: map[string]interface{}{"background": "#102030"}}
	lines, _ := emitStyleProps("w", props)
	if strings.Contains(strings.Join(lines, "\n"), "SetWidgetBackgroundImage") {
		t.Errorf("did not expect an image bg call for a solid background")
	}
}
