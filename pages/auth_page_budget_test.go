package pages

import (
	"testing"

	"example.com/garnish/conformance"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestAuthPagePrimaryWithinButtonBudget: the sign-in card has a bounded
// width, so the full-width Filled primary spans the card and stays within the
// button-area budget at 1000-by-700.
func TestAuthPagePrimaryWithinButtonBudget(t *testing.T) {
	theme.SetTheme(themes.Light())
	p := unmountAtEnd(t, NewAuthPage(func() {}))
	w, h := pagecheck.DefaultPageW, pagecheck.DefaultPageH
	for _, f := range pagecheck.CheckWidget(p, "auth_page.glimmer.go", w, h) {
		if f.Rule == conformance.RuleButtonAreaBudget {
			t.Errorf("button-area-budget: %s", f.Message)
		}
	}

	p.Measure(render.Constraints{MaxW: w, MaxH: h})
	p.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	card, ok := core.FindByID(p, "auth-card").(*inputs.Container)
	if !ok || card == nil {
		t.Fatal("auth-card missing")
	}
	btn, ok := core.FindByID(p, "auth-signin").(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("auth-signin missing")
	}
	if btn.Variant != theme.ButtonFilled {
		t.Errorf("auth-signin variant = %v, want Filled", btn.Variant)
	}
	pad := card.EffectivePadding()
	if want := card.Bounds().W - pad.Left - pad.Right; btn.Bounds().W != want {
		t.Errorf("auth-signin width = %d, want card inner width %d", btn.Bounds().W, want)
	}
	if area, max := btn.Bounds().W*btn.Bounds().H, w*h*2/100; area > max {
		t.Errorf("auth-signin covers %d px², budget %d", area, max)
	}
}
