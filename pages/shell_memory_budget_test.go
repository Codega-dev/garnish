package pages

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The shell's memory has no watcher: on 2026-11-27 garnish held over 1 GB and
// finding out why took an instrumented build. The GPU side needs a live window
// and is covered by the --perf memory line (cmd/garnish); what can be measured
// headless is watched here: the cached widget layers and the shell's own heap
// are each capped, so growth fails a test by name instead of surfacing as a
// slow machine months later.

// shellLayerBudget caps the cached widget layers at 12 times the window's
// pixel count. The live window measured 8.4 on a page full of data
// (1920 x 1009, 297 layers); caching is by design, the budget is the watcher.
const shellLayerBudget = 12

// shellHeapBudgetMB caps how much live heap building and painting one shell
// grows, in MB.
//
// Calibration (2026-11-27, TestShell_HeapBudget run alone three times, each a
// fresh process, shell painted once at 1920 x 1080): 44.4 MB, 44.4 MB,
// 44.4 MB. Largest 44.4 x 1.5 = 66.6, rounded up to the next 10 = 70. (The
// earlier 2026-11-21 reading was about 60 MB at 1400 x 900, before the font
// sources were parsed once per file.)
//
// The figure is the cold-process cost of the first shell, which includes what
// the process builds once (font sources, icon masks). Run after other
// shell-building tests those caches are warm and the same test reads near 0,
// so a regression shows when the test runs alone or first:
// go test ./pages -run TestShell_HeapBudget.
const shellHeapBudgetMB = 70

// paintShellOnce builds a fresh shell, opens it in a window, lays it out at
// w x h, pumps frames the way the page-open tests do, and paints it once on
// the CPU backend. Returned shell and window are unmounted/closed by cleanup.
func paintShellOnce(t *testing.T, w, h int) (*MainPage, *mainwindow.MainWindow) {
	t.Helper()
	prevTheme := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prevTheme) })
	shell := newTestShell(t)
	mw := newTestWindow(t, shell)
	mw.MeasureAndLayout(w, h)
	pump(mw, render.Rect{X: 0, Y: 0, W: w, H: h}, 30)
	surf := canvas.NewCPUSurface(w, h)
	mw.DrawSurface(surf)
	return shell, mw
}

// cachedLayerInfo names one cached widget layer: its widget type and size.
type cachedLayerInfo struct {
	typ  string
	w, h int
	area int
}

// cachedSurfaceOf returns the layer w caches, or nil. Most widgets cache
// through their base; a widget with its own CacheImage wins when it has one.
func cachedSurfaceOf(w core.Widget) canvas.Surface {
	if c, ok := w.(interface{ CacheImage() canvas.Surface }); ok {
		if s := c.CacheImage(); s != nil {
			return s
		}
	}
	if b := w.Base(); b != nil {
		return b.CacheImage()
	}
	return nil
}

// sumCachedLayers walks the widget tree from root and totals the cached layer
// area (each layer's surface width times height), returning the total pixels
// and one entry per non-empty layer.
func sumCachedLayers(root core.Widget) (int, []cachedLayerInfo) {
	var total int
	var layers []cachedLayerInfo
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil {
			return
		}
		if s := cachedSurfaceOf(w); s != nil {
			b := s.Bounds()
			if area := b.Dx() * b.Dy(); area > 0 {
				total += area
				layers = append(layers, cachedLayerInfo{
					typ:  fmt.Sprintf("%T", w),
					w:    b.Dx(),
					h:    b.Dy(),
					area: area,
				})
			}
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(root)
	return total, layers
}

// largestLayers describes the n largest layers for a failure message.
func largestLayers(layers []cachedLayerInfo, n int) string {
	if len(layers) > n {
		layers = layers[:n]
	}
	parts := make([]string, 0, len(layers))
	for _, l := range layers {
		parts = append(parts, fmt.Sprintf("%s %dx%d (%d px)", l.typ, l.w, l.h, l.area))
	}
	return strings.Join(parts, ", ")
}

// TestShell_CachedLayerBudget caps what the shell keeps in cached widget
// layers. Layers are by design (a repainted widget blits its cache), but
// nothing watched them while they reached 65 MB — 297 layers, 8.4 times the
// window's pixel count. The budget fails loudly instead.
func TestShell_CachedLayerBudget(t *testing.T) {
	const w, h = 1920, 1080
	shell, _ := paintShellOnce(t, w, h)
	total, layers := sumCachedLayers(shell)
	window := w * h
	mult := float64(total) / float64(window)
	sort.Slice(layers, func(i, j int) bool { return layers[i].area > layers[j].area })
	if total > shellLayerBudget*window {
		t.Fatalf("cached widget layers cover %.1fx the %dx%d window (%d layers, %d px over a %d px window); ten largest: %s",
			mult, w, h, len(layers), total, window, largestLayers(layers, 10))
	}
	t.Logf("cached widget layers cover %.2fx the %dx%d window (%d layers)", mult, w, h, len(layers))
}

// settledHeap collects until the live heap stops falling, then returns it.
// Two collections are not enough after another test: the shell that test
// built is freed only once its goroutines have wound down, so a read taken
// right after the end of that test still counts it, and a later read does not.
func settledHeap() uint64 {
	var ms runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&ms)
	n := ms.HeapAlloc
	for same := 0; same < 5; {
		time.Sleep(20 * time.Millisecond)
		runtime.GC()
		runtime.ReadMemStats(&ms)
		if ms.HeapAlloc < n {
			n, same = ms.HeapAlloc, 0
		} else {
			same++
		}
	}
	return n
}

// TestShell_HeapBudget caps how much live heap one shell costs. The shell
// starts side work (subscriptions, watchers, validators) that used to keep
// every built shell reachable; the teardown tests pin the freeing, this one
// pins the size.
func TestShell_HeapBudget(t *testing.T) {
	before := settledHeap()

	const w, h = 1920, 1080
	shell, mw := paintShellOnce(t, w, h)

	after := settledHeap()
	runtime.KeepAlive(shell)
	runtime.KeepAlive(mw)

	growth := int64(after) - int64(before)
	if growth < 0 {
		// A warm process (an earlier test already paid the font and icon
		// caches) can build a shell for less than the collector's noise.
		growth = 0
	}
	const mb = int64(1 << 20)
	if growth > int64(shellHeapBudgetMB)*mb {
		t.Fatalf("building and painting one shell grew the live heap by %d MB (budget %d MB); find the cause: go test ./pages -run TestShell_HeapBudget -memprofile mem.out then go tool pprof -sample_index=inuse_space mem.out",
			growth/mb, shellHeapBudgetMB)
	}
	t.Logf("building and painting one shell grew the live heap by %.1f MB", float64(growth)/float64(mb))
}
