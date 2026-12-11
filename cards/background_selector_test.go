package cards

import (
	"image/color"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestBackgroundSelector_EmitsActiveTabFill verifies the selector reports the
// fill kind of the active tab and re-emits when the tab switches.
func TestBackgroundSelector_EmitsActiveTabFill(t *testing.T) {
	bs := NewBackgroundSelector()
	if bs.tabs == nil || bs.color == nil || bs.gradient == nil {
		t.Fatal("selector skeleton not wired (tabs/color/gradient nil)")
	}

	var last render.Fill
	got := 0
	bs.SubscribeChanged(func(f render.Fill) { last = f; got++ })

	// Seeding from a fill must not emit (it's binding, not editing).
	bs.SetFill(render.Fill{Color: color.RGBA{R: 0x10, A: 0xff}})
	if got != 0 {
		t.Errorf("SetFill should not publish; got %d emissions", got)
	}

	// A color edit on the (active) Color tab emits a solid fill.
	bs.color.SetColor(color.RGBA{R: 0x20, G: 0x30, A: 0xff})
	if got == 0 || last.IsGradient() || last.IsImage() {
		t.Errorf("color edit should emit a solid fill, got %+v (emits=%d)", last, got)
	}

	// Switching to the Gradient tab re-emits as a gradient.
	bs.tabs.Select(bgTabGradient)
	if !last.IsGradient() {
		t.Errorf("after selecting Gradient tab, fill should be a gradient, got %+v", last)
	}

	// Seed an image fill (selects the Image tab silently), then toggle tabs so
	// the switch back to Image re-emits a fill carrying the seeded path + fit.
	bs.SetFill(render.Fill{ImagePath: "assets/p.png", ImageFit: render.BackgroundContain})
	bs.tabs.Select(bgTabColor)
	bs.tabs.Select(bgTabImage)
	if last.ImagePath != "assets/p.png" || last.ImageFit != render.BackgroundContain {
		t.Errorf("image tab fill: got %+v", last)
	}
}

// TestBackgroundSelector_SolidColorValueRoundTrip proves the Color tab carries a
// theme.ColorValue: a token binding seeded via SetColorValue reads back as the
// same token (not the flattened literal render.Fill would give), so a token-bound
// background can persist as a token.
func TestBackgroundSelector_SolidColorValueRoundTrip(t *testing.T) {
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })

	bs := NewBackgroundSelector()

	bs.SetColorValue(theme.TokenColor(theme.ColorPrimary))
	if got := bs.ColorValue(); !got.IsToken() || got.Token != theme.ColorPrimary {
		t.Errorf("ColorValue() = %+v, want the Primary token", got)
	}
	// Selecting the color tab and reading Fill still gives the RESOLVED color.
	if bs.Fill().Color != theme.Active().Tokens.Primary {
		t.Errorf("Fill().Color = %v, want resolved Primary %v", bs.Fill().Color, theme.Active().Tokens.Primary)
	}

	// A custom color clears the binding.
	custom := color.RGBA{R: 0x01, G: 0x02, B: 0x03, A: 0xff}
	bs.SetColorValue(theme.LiteralColor(custom))
	if got := bs.ColorValue(); got.IsToken() || got.Literal != custom {
		t.Errorf("ColorValue() = %+v, want the literal cleared of any token", got)
	}
}

// TestBackgroundSelector_DeclaresChildIDsInEachMode proves the converted
// Build() owns the full tab tree: every editor id resolves in every
// background mode and the Image tab keeps path + fit above the preview.
func TestBackgroundSelector_DeclaresChildIDsInEachMode(t *testing.T) {
	bs := NewBackgroundSelector()

	want := []string{
		"TabView5",
		"Container4", "backgroundSelector_color",
		"GradientEditor7",
		"Container8", "backgroundSelector_imgpath", "backgroundSelector_imgfit", "Image9",
	}
	childIDs := func(id string) []string {
		w := core.FindByID(bs, id)
		if w == nil {
			return nil
		}
		var out []string
		for _, ch := range w.Children() {
			out = append(out, ch.ID())
		}
		return out
	}
	equalIDs := func(a, b []string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}

	modes := []struct {
		name    string
		fill    render.Fill
		wantTab int
	}{
		{"color", render.Fill{Color: color.RGBA{R: 0x10, A: 0xff}}, bgTabColor},
		{"gradient", render.Fill{Gradient: &render.Gradient{}}, bgTabGradient},
		{"image", render.Fill{ImagePath: "assets/p.png", ImageFit: render.BackgroundContain}, bgTabImage},
	}
	for _, m := range modes {
		bs.SetFill(m.fill)
		if bs.tabs == nil || bs.tabs.Active() != m.wantTab {
			got := -1
			if bs.tabs != nil {
				got = bs.tabs.Active()
			}
			t.Errorf("%s mode: active tab = %d, want %d", m.name, got, m.wantTab)
		}
		for _, id := range want {
			if core.FindByID(bs, id) == nil {
				t.Errorf("%s mode: id %q missing from Build tree", m.name, id)
			}
		}
		if got := childIDs("Container4"); !equalIDs(got, []string{"backgroundSelector_color"}) {
			t.Errorf("%s mode: Container4 children = %v, want [backgroundSelector_color]", m.name, got)
		}
		if got := childIDs("Container8"); !equalIDs(got, []string{"backgroundSelector_imgpath", "backgroundSelector_imgfit", "Image9"}) {
			t.Errorf("%s mode: Container8 children = %v, want [imgpath imgfit Image9]", m.name, got)
		}
	}
}
