package pagegen

import (
	"image"
	"runtime"
	"testing"
	"time"
	"weak"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// renderHeadlessForTest materializes doc, previews it, lays it out and draws
// it onto a CPU surface — the same materialize+preview+layout+draw path
// conformance/pagecheck.RenderDocument takes — and unmounts the tree when the
// test ends.
//
// The unmount is the point: every widget whose style carries theme tokens
// registers a theme-change hook that holds the widget, and with it the
// widget's whole subtree and cache layers, for the life of the process. A
// test that renders without unmounting leaks the tree it drew — the pagegen
// test binary held 1.7 GB that way. t.Cleanup runs FireUnmount, which cancels
// those hooks, so the tree is collectable once the test drops it.
func renderHeadlessForTest(t *testing.T, doc *models.Document) (*image.RGBA, *inputs.Container) {
	t.Helper()
	reg := catalog.New()
	root, ok := cards.Materialize(reg, doc).(*inputs.Container)
	if !ok || root == nil {
		t.Fatalf("Materialize did not build a Container root (got %T) — the test would prove nothing", cards.Materialize(reg, doc))
	}
	core.PreviewTree(root)
	root.Measure(render.Constraints{MaxW: PreviewWidth, MaxH: PreviewHeight})
	root.Layout(render.Rect{X: 0, Y: 0, W: PreviewWidth, H: PreviewHeight})
	surf := canvas.NewCPUSurface(PreviewWidth, PreviewHeight)
	surf.FillRect(image.Rect(0, 0, PreviewWidth, PreviewHeight), theme.Active().Tokens.SurfaceDim)
	root.Draw(surf)
	t.Cleanup(func() { core.FireUnmount(root) })
	return surf.Image(), root
}

// renderedPageRef renders the generated page in a subtest and returns a weak
// pointer to its root after the subtest (and so its cleanups) has ended. Not
// inlined, so the tree cannot linger in the caller's frame.
//
//go:noinline
func renderedPageRef(t *testing.T, name string, doc *models.Document) weak.Pointer[inputs.Container] {
	t.Helper()
	var ref weak.Pointer[inputs.Container]
	t.Run(name, func(t *testing.T) {
		img, root := renderHeadlessForTest(t, doc)
		if uniform(img.Pix) {
			t.Fatalf("%s rendered a single flat colour — the test would prove nothing", name)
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

// generatedDoc is one generated page: a table over the customer entities the
// layout tests bind against, under a section with a form. Both halves are
// covered because a regression that only draws one shape would miss a leak in
// the other's bindings.
func generatedDoc() *models.Document {
	reg := catalog.New()
	page, _ := NewResolver(reg, customerEntities()).ResolvePage(PageLayout{
		Name: "Sweep",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Section", Props: map[string]any{"title": "New customer"}, Children: []Block{
				{Primitive: "Form", Entity: "Customers"},
			}},
			{Primitive: "Table", Entity: "Customers", Fields: []string{"name", "email", "tier"}},
		}},
	})
	return page.Document
}

// TestRenderedPage_IsFreedWhenItsTestEnds is the regression for the pagegen
// test binary that held 1.7 GB live at the end of a -short run: no rendered
// tree was ever unmounted, so every widget with a token-bound style stayed
// reachable through glimmer's theme-change hooks, holding its subtree and
// its cache layers with it.
//
// It renders a generated page in a subtest, ends the test that built it, and
// requires the root to be collectable, its theme hooks gone, and its
// goroutines settled. A render path that starts something and never stops it
// fails here by name.
func TestRenderedPage_IsFreedWhenItsTestEnds(t *testing.T) {
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())

	// One render first, so process-once costs (font loading, the HTTP
	// transport) are in the baseline.
	renderedPageRef(t, "warmup", generatedDoc())
	baseline := settledGoroutines()
	baseHooks := theme.LiveThemeChangeHooks()

	refs := map[string]weak.Pointer[inputs.Container]{}
	for _, name := range []string{"table-form", "table-form-again"} {
		refs[name] = renderedPageRef(t, name, generatedDoc())
	}

	deadline := time.Now().Add(5 * time.Second)
	var held []string
	for {
		runtime.GC()
		held = held[:0]
		for _, name := range []string{"table-form", "table-form-again"} {
			if refs[name].Value() != nil {
				held = append(held, name)
			}
		}
		hooks := theme.LiveThemeChangeHooks()
		if len(held) == 0 && hooks <= baseHooks && runtime.NumGoroutine() <= baseline {
			return
		}
		if time.Now().After(deadline) {
			if len(held) != 0 {
				t.Errorf("rendered pages still reachable after their tests ended: %v", held)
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
