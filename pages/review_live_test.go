package pages

import (
	"image"
	"testing"

	"example.com/garnish/app/adjudication"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The live pane once showed headers with nothing under them: the host
// containers had no layout engine, measured zero height, and collapsed.
// showLive must leave non-zero hosts painting real pixels.
func TestModelsSetLiveSwapsThroughTheCard(t *testing.T) {
	r := NewModels()
	r.setLive("review-img-a", "review-live-a", inputs.NewLabel("live-1", "x"))
	got := r.liveWidget("review-live-a")
	if got == nil || got.ID() != "live-1" {
		t.Fatalf("live slot holds %v, want live-1", got)
	}
	r.setLive("review-img-a", "review-live-a", inputs.NewLabel("live-2", "y"))
	got = r.liveWidget("review-live-a")
	if got == nil || got.ID() != "live-2" {
		t.Fatalf("live slot holds %v, want live-2", got)
	}
	if core.FindByID(r, "live-1") != nil {
		t.Error("evicted widget live-1 is still in the tree")
	}
	r.setLive("review-img-a", "review-live-a", nil)
	if got := r.liveWidget("review-live-a"); got != nil {
		t.Errorf("live slot holds %v, want nil", got.ID())
	}
}

func TestShowLivePanePaints(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	r := NewModels()
	pair, ok := liveMutants["syn-switch-on-off"]
	if !ok {
		t.Fatal("pilot mutant missing from registry")
	}
	it := adjudication.Item{}
	it.Row.FindingID = "syn-switch-on-off"
	it.Row.Widget = "ButtonGroup"
	r.showLive(pair, it)

	const w, h = 1000, 700
	r.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})

	for _, id := range []string{"review-live-a", "review-live-b"} {
		host := core.FindByID(r, id)
		if host == nil {
			t.Fatalf("%s missing", id)
		}
		b := host.Bounds()
		if b.W <= 0 || b.H <= 0 {
			t.Errorf("%s has zero bounds %+v", id, b)
		}
	}

	for _, id := range []string{"review", "review-split", "review-card", "review-images", "review-col-a"} {
		if wd := core.FindByID(r, id); wd != nil {
			t.Logf("%s bounds=%+v visible=%v", id, wd.Bounds(), wd.Base().IsVisible())
		} else {
			t.Logf("%s MISSING", id)
		}
	}
	if host := core.FindByID(r, "review-live-a"); host != nil {
		for _, ch := range host.Children() {
			t.Logf("host child %s bounds=%+v visible=%v", ch.ID(), ch.Bounds(), ch.Base().IsVisible())
		}
	}
	surf := canvas.NewCPUSurface(w, h)
	bg := theme.Active().Tokens.SurfaceDim
	surf.FillRect(image.Rect(0, 0, w, h), bg)
	r.Draw(surf)
	host := core.FindByID(r, "review-live-a")
	b := host.Bounds()
	img := surf.Image()
	base := img.RGBAAt(0, 0)
	diff := 0
	for y := b.Y; y < b.Y+b.H; y += 2 {
		for x := b.X; x < b.X+b.W; x += 2 {
			if img.RGBAAt(x, y) != base {
				diff++
			}
		}
	}
	if diff == 0 {
		t.Errorf("live host %+v paints only background", b)
	}
}
