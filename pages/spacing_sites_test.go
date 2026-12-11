package pages

import (
	"strings"
	"testing"

	garnishcards "example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// barContainer finds the named horizontal container under root.
func barContainer(t *testing.T, root core.Widget, id string) *inputs.Container {
	t.Helper()
	c, ok := core.FindByID(root, id).(*inputs.Container)
	if !ok || c == nil {
		t.Fatalf("container %q missing", id)
	}
	return c
}

// barGap returns the horizontal spacing of the named bar container.
func barGap(t *testing.T, root core.Widget, id string) int {
	t.Helper()
	c := barContainer(t, root, id)
	hl, ok := c.Base().LayoutEngine().(*layout.HorizontalLayout)
	if !ok || hl == nil {
		t.Fatalf("container %q has no horizontal layout", id)
	}
	return hl.Spacing
}

// assertChildGapsAre lays the named bar out at its natural size and asserts
// the gap between every pair of consecutive children is want.
func assertChildGapsAre(t *testing.T, root core.Widget, id string, want int) {
	t.Helper()
	c := barContainer(t, root, id)
	sz := c.Measure(render.Constraints{})
	if sz.W <= 0 || sz.H <= 0 {
		t.Fatalf("container %q measured empty: %+v", id, sz)
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: sz.W, H: sz.H})
	kids := c.Children()
	if len(kids) < 2 {
		t.Fatalf("container %q has %d children, want at least 2", id, len(kids))
	}
	for i := 1; i < len(kids); i++ {
		prev, cur := kids[i-1].Bounds(), kids[i].Bounds()
		if gap := cur.X - (prev.X + prev.W); gap != want {
			t.Errorf("container %q gap between child %d and %d = %d, want %d", id, i-1, i, gap, want)
		}
	}
}

// TestShellBarGapsAreTight pins the toolbar item gap: every shell bar and
// the scaffolded main-widget bars keep a 4px horizontal gap between
// children (theme.GapUnitTight at base 4), down from 8.
func TestShellBarGapsAreTight(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	tok := theme.Active().Tokens
	if tok.SpacingBase != 4 {
		t.Fatalf("SpacingBase = %d, want 4 (this test pins base-4 px)", tok.SpacingBase)
	}
	if want := tok.Space(theme.GapUnitTight); want != 4 {
		t.Fatalf("GapUnitTight resolves to %d, want 4 at base 4", want)
	}

	topbar := NewTopBarShell("tight-topbar")
	if got := barGap(t, topbar.Widget(), "tight-topbar-bar"); got != 4 {
		t.Errorf("topbar bar gap = %d, want 4", got)
	}
	assertChildGapsAre(t, topbar.Widget(), "tight-topbar-bar", 4)

	search := NewSearchShell("tight-search")
	if got := barGap(t, search.Widget(), "tight-search-bar"); got != 4 {
		t.Errorf("search bar gap = %d, want 4", got)
	}
	assertChildGapsAre(t, search.Widget(), "tight-search-bar", 4)

	drawer := NewDrawerShell("tight-drawer")
	if got := barGap(t, drawer.Widget(), "tight-drawer-bar"); got != 4 {
		t.Errorf("drawer bar gap = %d, want 4", got)
	}
	assertChildGapsAre(t, drawer.Widget(), "tight-drawer-bar", 4)

	sidebar := NewSidebarShell("tight-side")
	if got := barGap(t, sidebar.Widget(), "tight-side-side-header"); got != 4 {
		t.Errorf("sidebar header gap = %d, want 4", got)
	}
	assertChildGapsAre(t, sidebar.Widget(), "tight-side-side-header", 4)

	// The scaffolded main-widget bars live in New Project template
	// sources (not compiled code), so pin their text: the main-bar and
	// main-side-header rows use the tight gap through the theme, and no
	// raw 8px horizontal gap remains.
	for _, kind := range []ShellKind{ShellDrawer, ShellSidebar, ShellSearch, ShellTopBar} {
		src := shellGlimmerTemplate(kind, nil)
		if !strings.Contains(src, `"github.com/ricochet2200/glimmer/theme"`) {
			t.Errorf("shell %q template lacks the theme import", string(kind))
		}
		if !strings.Contains(src, "theme.Active().Tokens.Space(theme.GapUnitTight)") {
			t.Errorf("shell %q template has no tight bar gap", string(kind))
		}
		if strings.Contains(src, "layout.NewHorizontalLayout(8)") {
			t.Errorf("shell %q template still has a raw 8px horizontal gap", string(kind))
		}
	}

	// The shared bars outside the shells keep the same tight gap: the
	// wiki PDF/save bar and the print-preview Prev/Next row.
	wiki := NewWiki()
	if bar := wiki.wikiBar(); bar == nil {
		t.Fatal("wiki-pdfbar missing")
	} else if hl, ok := bar.Base().LayoutEngine().(*layout.HorizontalLayout); !ok || hl == nil {
		t.Fatal("wiki-pdfbar has no horizontal layout")
	} else if hl.Spacing != 4 {
		t.Errorf("wiki-pdfbar gap = %d, want 4", hl.Spacing)
	}
	pp := garnishcards.NewPrintPreview("tight-pp")
	nav, ok := core.FindByID(pp, "tight-pp-nav").(*inputs.Container)
	if !ok || nav == nil {
		t.Fatal("print-preview nav missing")
	}
	if hl, ok := nav.Base().LayoutEngine().(*layout.HorizontalLayout); !ok || hl == nil {
		t.Fatal("print-preview nav has no horizontal layout")
	} else if hl.Spacing != 4 {
		t.Errorf("print-preview nav gap = %d, want 4", hl.Spacing)
	}
}

// TestCommandPaletteScreenMargin pins the palette screen margin: on a
// 400x300 host the palette keeps 16px per side (theme.ScreenMarginUnits),
// so it is at most 368 wide and 268 tall.
func TestCommandPaletteScreenMargin(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	tok := theme.Active().Tokens
	if margin := tok.Space(theme.ScreenMarginUnits); margin != 16 {
		t.Fatalf("ScreenMarginUnits resolves to %d, want 16 at base 4", margin)
	}
	w, h := paletteSizeFor(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	if w != 368 || h != 268 {
		t.Errorf("paletteSizeFor(400x300) = %dx%d, want 368x268", w, h)
	}
	if w > 368 || h > 268 {
		t.Errorf("paletteSizeFor(400x300) = %dx%d exceeds the 16px-margin cap 368x268", w, h)
	}
	// Large hosts keep the default content size; tiny hosts keep the floor.
	if w, h := paletteSizeFor(render.Rect{X: 0, Y: 0, W: 2000, H: 1600}); w != 560 || h != 420 {
		t.Errorf("paletteSizeFor(2000x1600) = %dx%d, want 560x420", w, h)
	}
	if w, h := paletteSizeFor(render.Rect{X: 0, Y: 0, W: 100, H: 100}); w != 200 || h != 200 {
		t.Errorf("paletteSizeFor(100x100) = %dx%d, want the 200 floor", w, h)
	}
}
