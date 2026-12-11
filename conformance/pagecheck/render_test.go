package pagecheck

import (
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/imagediff"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// TestRenderGlimmerFile_DrawsContent runs the render half of the sweep over
// garnish's own .glimmer.go pages: each that parses must render to a correctly
// sized *image.RGBA, and at least one must draw real (non-uniform) content —
// proving the materialize→preview→layout→Draw→CPU-surface path produces a real
// screenshot, not a blank frame. Like the check scan, it tolerates pages that
// can't build headless (logs and skips them).
func TestRenderGlimmerFile_DrawsContent(t *testing.T) {
	var files []string
	for _, glob := range []string{"../../pages/*.glimmer.go", "../../cards/*.glimmer.go"} {
		m, _ := filepath.Glob(glob)
		files = append(files, m...)
	}
	if len(files) == 0 {
		t.Skip("no .glimmer.go files found relative to package dir")
	}

	rendered, withContent := 0, 0
	for _, f := range files {
		img, err := RenderGlimmerFile(f, DefaultPageW, DefaultPageH)
		if err != nil {
			t.Logf("render skipped %s: %v", filepath.Base(f), err)
			continue
		}
		if img == nil {
			t.Errorf("%s: nil image with no error", filepath.Base(f))
			continue
		}
		if b := img.Bounds(); b.Dx() != DefaultPageW || b.Dy() != DefaultPageH {
			t.Errorf("%s: rendered %dx%d, want %dx%d", filepath.Base(f), b.Dx(), b.Dy(), DefaultPageW, DefaultPageH)
			continue
		}
		rendered++
		if nonUniform(img.Pix) {
			withContent++
		}
	}
	t.Logf("rendered %d/%d .glimmer.go files, %d drew non-uniform content", rendered, len(files), withContent)
	if rendered == 0 {
		t.Skip("no .glimmer.go file rendered headless in this tree")
	}
	if withContent == 0 {
		t.Error("every rendered page was a uniform frame — the Draw path drew nothing")
	}
}

// TestRenderGlimmerFile_Deterministic renders the same page twice and diffs the
// two renders — they must be pixel-identical. This is the load-bearing property
// of the whole golden approach: if a render isn't reproducible, a committed
// golden is meaningless. Runs on the first page that renders headless.
func TestRenderGlimmerFile_Deterministic(t *testing.T) {
	var files []string
	for _, glob := range []string{"../../pages/*.glimmer.go", "../../cards/*.glimmer.go"} {
		m, _ := filepath.Glob(glob)
		files = append(files, m...)
	}
	for _, f := range files {
		a, err := RenderGlimmerFile(f, DefaultPageW, DefaultPageH)
		if err != nil || a == nil {
			continue
		}
		b, err := RenderGlimmerFile(f, DefaultPageW, DefaultPageH)
		if err != nil || b == nil {
			continue
		}
		rep := imagediff.Compare(a, b, imagediff.Tolerance{})
		if rep.Changed() {
			t.Fatalf("%s: two renders differ (%d px, max Δ %d, bbox %v) — renders are not deterministic, goldens would be useless",
				filepath.Base(f), rep.ChangedPixels, rep.MaxChannelDelta, rep.DiffBBox)
		}
		t.Logf("determinism verified on %s (%d px identical)", filepath.Base(f), rep.TotalPixels)
		return
	}
	t.Skip("no .glimmer.go file rendered headless to check determinism")
}

// TestRenderAndCheck_UnmountTheTreeTheyBuild is the regression for the
// pagetemplates and pagegen test binaries that held 5.9 GB and 2.4 GB during an
// ordinary -short gate: RenderDocument and CheckDocument built a widget tree
// and returned without unmounting it. Every widget whose style carries theme
// tokens subscribes to theme changes, and glimmer keeps that subscription —
// with the widget, its subtree and its cache layers — until core.FireUnmount
// cancels it. Neither function hands its root back, so no caller could do the
// unmount for them; each call left a whole rendered page reachable for the life
// of the process, in the test binaries and in the running app alike.
//
// It takes a page whose tree does subscribe (so the assertion is not vacuous),
// then requires a render and a check to leave the live subscription count
// where they found it.
func TestRenderAndCheck_UnmountTheTreeTheyBuild(t *testing.T) {
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())

	var files []string
	for _, glob := range []string{"../../pages/*.glimmer.go", "../../cards/*.glimmer.go"} {
		m, _ := filepath.Glob(glob)
		files = append(files, m...)
	}
	for _, f := range files {
		reg := catalog.New()
		projectwidgets.RegisterAll(reg)
		doc, err := goread.ParseLenient(f, reg)
		if err != nil {
			continue
		}
		before := theme.LiveThemeChangeHooks()

		// Probe: the page must subscribe when built and let go when unmounted,
		// or it cannot show whether the functions under test unmount.
		var probe core.Widget
		if !guard(func() { probe = cards.Materialize(reg, doc) }) || probe == nil {
			continue
		}
		subscribed := theme.LiveThemeChangeHooks() > before
		guard(func() { core.FireUnmount(probe) })
		if !subscribed || theme.LiveThemeChangeHooks() != before {
			continue
		}

		if _, err := RenderDocument(reg, doc, DefaultPageW, DefaultPageH); err != nil {
			continue
		}
		if got := theme.LiveThemeChangeHooks(); got != before {
			t.Errorf("%s: RenderDocument left %d theme subscriptions behind — it did not unmount the tree it drew",
				filepath.Base(f), got-before)
		}
		before = theme.LiveThemeChangeHooks()
		CheckDocument(reg, doc, f, DefaultPageW, DefaultPageH)
		if got := theme.LiveThemeChangeHooks(); got != before {
			t.Errorf("%s: CheckDocument left %d theme subscriptions behind — it did not unmount the tree it laid out",
				filepath.Base(f), got-before)
		}
		return
	}
	t.Fatal("no .glimmer.go page both rendered headless and subscribed to theme changes — the test would prove nothing")
}

// nonUniform reports whether pix contains more than one distinct pixel, i.e. the
// render drew something over the flat background fill.
func nonUniform(pix []uint8) bool {
	if len(pix) < 8 {
		return false
	}
	first := pix[0:4]
	for i := 4; i+4 <= len(pix); i += 4 {
		if pix[i] != first[0] || pix[i+1] != first[1] || pix[i+2] != first[2] || pix[i+3] != first[3] {
			return true
		}
	}
	return false
}
