package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// assertChromeRole checks a chrome label's effective TextAttr carries role
// v's font size and the given weight (0 = the role's own weight).
func assertChromeRole(t *testing.T, c *FontCard, id string, v theme.UITextStyleVariant, wantWeight int) {
	t.Helper()
	l, _ := core.FindByID(c, id).(*inputs.Label)
	if l == nil {
		t.Fatalf("%s: chrome label missing from card", id)
	}
	want := inputs.UITextAttr(v)
	if want == nil {
		t.Fatalf("%s: role %v has no populated TextAttr", id, v)
	}
	got := l.TextAttr
	if got == nil {
		got = inputs.UITextAttr(l.Typography)
	}
	if got == nil {
		t.Fatalf("%s: no effective TextAttr", id)
	}
	if got.FontSize != want.FontSize {
		t.Errorf("%s: FontSize = %d, want %d (role %v)", id, got.FontSize, want.FontSize, v)
	}
	if wantWeight == 0 {
		wantWeight = want.Weight
	}
	if got.Weight != wantWeight {
		t.Errorf("%s: Weight = %d, want %d", id, got.Weight, wantWeight)
	}
}

// assertChromeRows re-checks all four chrome labels against their roles.
func assertChromeRows(t *testing.T, c *FontCard) {
	t.Helper()
	assertChromeRole(t, c, "Label1", theme.UITextStyleLabel, 0)
	assertChromeRole(t, c, "fc-preview-overline", theme.UITextStyleOverline, 600)
	assertChromeRole(t, c, "fc-arch", theme.UITextStyleCaption, 600)
	assertChromeRole(t, c, "fc-size-badge", theme.UITextStyleCaption, 500)
}

// The chrome labels read their theme text roles under the reference theme:
// the usage line the Label role, the overline preview the Overline role, and
// the archetype pill and size badge the Caption role, with the card's
// explicit weights (600 / 600 / 500) kept on top of the roles.
func TestFontCardChromeReadsRoles(t *testing.T) {
	prev := theme.Active()
	defer restoreTheme(prev)
	useLightTheme()

	assertChromeRows(t, NewFontCard("fontCard"))
}

// After a theme change to a new base, the card's theme-change path re-applies
// the roles so the four chrome labels carry the base-22 role sizes instead of
// the old base's.
func TestFontCardChromeFollowsBase(t *testing.T) {
	prev := theme.Active()
	defer restoreTheme(prev)
	useLightTheme()

	c := NewFontCard("fontCard")
	assertChromeRows(t, c)

	tok := theme.Active().Tokens
	tok.BaseFontSize = 22
	theme.SetTheme(themes.Build(tok))

	assertChromeRows(t, c)
}

// The Overline specimen is driven by the card's own size, weight and family
// controls, not by the Overline role: a theme change must keep its
// user-driven type and only re-resolve the size against the new base
// (2.0rem -> 36 at base 18, 44 at base 22), while the other three chrome
// labels still pick up the new base's role sizes.
func TestFontCardOverlineSpecimenKeepsUserTypeOnThemeChange(t *testing.T) {
	prev := theme.Active()
	defer restoreTheme(prev)
	useLightTheme()

	c := NewFontCard("fontCard")
	c.SetArchetype(FontArchetypeOverline)
	c.SizeRemInput().SetValue(2.0)
	c.WeightInput().SetValue(300)

	l, _ := core.FindByID(c, "fc-preview-overline").(*inputs.Label)
	if l == nil || l.TextAttr == nil {
		t.Fatal("overline specimen label missing or has no TextAttr")
	}
	if got := l.TextAttr.FontSize; got != 36 {
		t.Fatalf("specimen FontSize = %d, want 36 (2.0rem at base 18)", got)
	}
	if got := l.TextAttr.Weight; got != 300 {
		t.Fatalf("specimen Weight = %d, want 300", got)
	}

	// An unrelated colour-token change still fires the theme-change path.
	tok := theme.Active().Tokens
	tok.Primary = tok.SurfaceHighest
	theme.SetTheme(themes.Build(tok))
	if got := l.TextAttr.FontSize; got != 36 {
		t.Errorf("after colour-only theme change: specimen FontSize = %d, want 36", got)
	}
	if got := l.TextAttr.Weight; got != 300 {
		t.Errorf("after colour-only theme change: specimen Weight = %d, want 300", got)
	}

	// A base change re-resolves the rem size but keeps the user's weight.
	tok = theme.Active().Tokens
	tok.BaseFontSize = 22
	theme.SetTheme(themes.Build(tok))
	if got := l.TextAttr.FontSize; got != 44 {
		t.Errorf("after base-22 theme change: specimen FontSize = %d, want 44 (2.0rem at base 22)", got)
	}
	if got := l.TextAttr.Weight; got != 300 {
		t.Errorf("after base-22 theme change: specimen Weight = %d, want 300 (user weight, not the role's)", got)
	}

	// The other chrome labels follow the new base's roles.
	assertChromeRole(t, c, "Label1", theme.UITextStyleLabel, 0)
	assertChromeRole(t, c, "fc-arch", theme.UITextStyleCaption, 600)
	assertChromeRole(t, c, "fc-size-badge", theme.UITextStyleCaption, 500)
}

// The header row's pill and badge still fit the row when laid out at the
// card's fixed width: both stay inside fc-head's bounds and share its
// height, so no chrome overflows the row.
func TestFontCardHeaderRowFitsChrome(t *testing.T) {
	prev := theme.Active()
	defer restoreTheme(prev)
	useLightTheme()

	c := NewFontCard("fontCard")
	c.Layout(render.Rect{W: 225, H: 600})

	head, _ := core.FindByID(c, "fc-head").(*inputs.Container)
	if head == nil {
		t.Fatal("fc-head missing from card")
	}
	hb := head.Bounds()
	if hb.W <= 0 || hb.H <= 0 {
		t.Fatalf("fc-head bounds = %+v, not laid out", hb)
	}
	for _, id := range []string{"fc-arch", "fc-size-badge"} {
		w, _ := core.FindByID(c, id).(*inputs.Label)
		if w == nil {
			t.Fatalf("%s missing from card", id)
		}
		b := w.Bounds()
		if b.X < hb.X || b.X+b.W > hb.X+hb.W || b.Y < hb.Y || b.Y+b.H > hb.Y+hb.H {
			t.Errorf("%s bounds %+v do not fit inside fc-head %+v", id, b, hb)
		}
		if b.H != hb.H {
			t.Errorf("%s height = %d, want the row's height %d", id, b.H, hb.H)
		}
	}
}
