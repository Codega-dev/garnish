package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestSignInButtonsSpanTheCard: the primary sign-in button and the offline
// alternative each span the sign-in card's inner width at a 420-by-520
// layout with the light theme.
func TestSignInButtonsSpanTheCard(t *testing.T) {
	theme.SetTheme(themes.Light())
	p := unmountAtEnd(t, NewAuthPage(func() {}))
	p.Measure(render.Constraints{MaxW: 420, MaxH: 520})
	p.Layout(render.Rect{X: 0, Y: 0, W: 420, H: 520})

	card, ok := core.FindByID(p, "auth-card").(*inputs.Container)
	if !ok || card == nil {
		t.Fatal("auth-card missing")
	}
	pad := card.EffectivePadding()
	want := card.Bounds().W - pad.Left - pad.Right
	if want <= 0 {
		t.Fatalf("card inner width = %d, want positive (card %+v pad %+v)", want, card.Bounds(), pad)
	}
	for _, id := range []string{"auth-signin", "auth-offline"} {
		btn, ok := core.FindByID(p, id).(*inputs.Button)
		if !ok || btn == nil {
			t.Fatalf("%s: button missing", id)
		}
		if got := btn.Bounds().W; got != want {
			t.Errorf("%s width = %d, want parent inner width %d (card %+v)", id, got, want, card.Bounds())
		}
	}
}
