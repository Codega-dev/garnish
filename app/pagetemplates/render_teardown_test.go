package pagetemplates

import (
	"image"
	"runtime"
	"testing"
	"time"
	"weak"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/pagegen"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// renderTemplateForTest instantiates the named template, materializes the
// resulting page, previews it, lays it out and draws it onto a CPU surface —
// the same materialize+preview+layout+draw path
// conformance/pagecheck.RenderDocument takes — and unmounts the tree when the
// test ends.
//
// The unmount is the point: every widget whose style carries theme tokens
// registers a theme-change hook that holds the widget, and with it the
// widget's whole subtree and cache layers, for the life of the process. A
// test that renders without unmounting leaks the tree it drew — the
// pagetemplates test binary held 5.8 GB that way. t.Cleanup runs
// FireUnmount, which cancels those hooks, so the tree is collectable once
// the test drops it.
func renderTemplateForTest(t *testing.T, id string) (*image.RGBA, *inputs.Container) {
	t.Helper()
	tmpl, ok := Get(id)
	if !ok {
		t.Fatalf("%s not registered — the test would prove nothing", id)
	}
	reg := catalog.New()
	inst, _, err := Instantiate(reg, tmpl, "sample_page")
	if err != nil {
		t.Fatalf("instantiate %s: %v", id, err)
	}
	root, ok := cards.Materialize(reg, inst.Page.Document).(*inputs.Container)
	if !ok || root == nil {
		t.Fatalf("Materialize(%s) did not build a Container root (got %T) — the test would prove nothing", id, cards.Materialize(reg, inst.Page.Document))
	}
	gateRuns.Add(1)
	core.PreviewTree(root)
	root.Measure(render.Constraints{MaxW: pagegen.PreviewWidth, MaxH: pagegen.PreviewHeight})
	root.Layout(render.Rect{X: 0, Y: 0, W: pagegen.PreviewWidth, H: pagegen.PreviewHeight})
	surf := canvas.NewCPUSurface(pagegen.PreviewWidth, pagegen.PreviewHeight)
	surf.FillRect(image.Rect(0, 0, pagegen.PreviewWidth, pagegen.PreviewHeight), theme.Active().Tokens.SurfaceDim)
	root.Draw(surf)
	t.Cleanup(func() { core.FireUnmount(root) })
	return surf.Image(), root
}

// renderedTemplateRef renders the named template in a subtest and returns a
// weak pointer to its root after the subtest (and so its cleanups) has
// ended. Not inlined, so the tree cannot linger in the caller's frame.
//
//go:noinline
func renderedTemplateRef(t *testing.T, id string) weak.Pointer[inputs.Container] {
	t.Helper()
	var ref weak.Pointer[inputs.Container]
	t.Run(id, func(t *testing.T) {
		img, root := renderTemplateForTest(t, id)
		if ink := inkFraction(img); ink < 0.01 {
			t.Fatalf("%s rendered essentially blank — only %.2f%% of pixels differ from the background", id, ink*100)
		}
		ref = weak.Make(root)
	})
	return ref
}

// settledGoroutines collects and waits until the goroutine count stops
// falling, then returns it.
func settledGoroutines() int {
	n := runtime.NumGoroutine()
	for same := 0; same < 5; {
		runtime.GC()
		time.Sleep(20 * time.Millisecond)
		if m := runtime.NumGoroutine(); m < n {
			n, same = m, 0
		} else {
			same++
		}
	}
	return n
}

// renderedTemplateIDs are the templates this test renders: the master-detail
// arrangement most pages use, and the dashboard, which draws charts and is
// the most expensive tree the corpus builds.
func renderedTemplateIDs() []string { return []string{"list-detail", "dashboard"} }

// TestRenderedTemplate_IsFreedWhenItsTestEnds is the regression for the
// pagetemplates test binary that peaked at 6.9 GB during an ordinary -short
// gate and held 5.8 GB live at the end: no rendered tree was ever unmounted,
// so every widget with a token-bound style stayed reachable through
// glimmer's theme-change hooks, holding its subtree and its cache layers
// with it.
//
// It renders a template in a subtest, ends the test that built it, and
// requires the root to be collectable, its theme hooks gone, and its
// goroutines settled. A render path that starts something and never stops it
// fails here by name.
func TestRenderedTemplate_IsFreedWhenItsTestEnds(t *testing.T) {
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())

	// One render first, so process-once costs (font loading, the HTTP
	// transport) are in the baseline.
	renderedTemplateRef(t, "list-detail")
	baseline := settledGoroutines()
	baseHooks := theme.LiveThemeChangeHooks()

	refs := map[string]weak.Pointer[inputs.Container]{}
	for _, id := range renderedTemplateIDs() {
		refs[id] = renderedTemplateRef(t, id)
	}

	deadline := time.Now().Add(5 * time.Second)
	var held []string
	for {
		runtime.GC()
		held = held[:0]
		for _, id := range renderedTemplateIDs() {
			if refs[id].Value() != nil {
				held = append(held, id)
			}
		}
		hooks := theme.LiveThemeChangeHooks()
		if len(held) == 0 && hooks <= baseHooks && runtime.NumGoroutine() <= baseline {
			return
		}
		if time.Now().After(deadline) {
			if len(held) != 0 {
				t.Errorf("rendered templates still reachable after their tests ended: %v", held)
			}
			if hooks > baseHooks {
				t.Errorf("theme hooks = %d, baseline %d — unmounting the tree left its theme bindings behind", hooks, baseHooks)
			}
			if n := runtime.NumGoroutine(); n > baseline {
				t.Errorf("goroutines = %d, baseline %d — rendering started goroutines nothing stopped", n, baseline)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}
