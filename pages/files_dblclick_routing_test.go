package pages

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.com/garnish/app/localfs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/render"
)

// rowPointFor sweeps screen-y across the tree's bounds and returns a point
// whose RowAt maps to the visible node with the given path. ok=false if no
// y maps to that row (the node isn't laid out / visible).
func rowPointFor(fe *files.FileExplorer, p string) (render.Point, bool) {
	b := fe.Tree.Bounds()
	want := -1
	for i, n := range fe.Tree.VisibleNodes() {
		if e, ok := fe.EntryForNode(n); ok && e.Path == p {
			want = i
			break
		}
	}
	if want < 0 {
		return render.Point{}, false
	}
	x := b.X + 20
	for y := b.Y; y < b.Y+b.H; y++ {
		if fe.Tree.RowAt(render.Point{X: x, Y: y}) == want {
			return render.Point{X: x, Y: y}, true
		}
	}
	return render.Point{}, false
}

// TestFiles_DoubleClickRoutingSecondFile reproduces "I opened one .md file
// and then double clicking on any other one did nothing" — driving the real
// dispatcher (not fe.OnDoubleClick directly). Two distinct files
// double-clicked in sequence must open two tabs.
func TestFiles_DoubleClickRoutingSecondFile(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.md", "b.md"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("# "+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Drive through a real MainWindow so the package-level singleton
	// dispatcher + drag/overlay/popup/resize layers are wired exactly as in
	// the live app — a leaked CaptureMouse on the singleton (set by widgets
	// via package-level dispatch.CaptureMouse) would only surface here, not
	// with a bare NewDispatcher.
	prev, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })
	f := NewFiles()
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	f.Wire(func(string) {})
	mw := newTestWindow(t, f)
	mw.MeasureAndLayout(800, 600)

	fe, _ := core.FindByID(f, "files-page-explorer").(*files.FileExplorer)
	if fe == nil {
		t.Fatal("explorer not found")
	}
	// localfs is synchronous, but give the explorer a frame to flush its
	// directory listing into visible rows, then re-layout.
	fe.Update()
	mw.MeasureAndLayout(800, 600)

	aPath := filepath.ToSlash(filepath.Join(root, "a.md"))
	bPath := filepath.ToSlash(filepath.Join(root, "b.md"))

	pa, ok := rowPointFor(fe, aPath)
	if !ok {
		var paths []string
		for _, n := range fe.Tree.VisibleNodes() {
			if e, ok := fe.EntryForNode(n); ok {
				paths = append(paths, e.Path)
			}
		}
		t.Fatalf("a.md row not visible; visible=%v want=%v", paths, aPath)
	}
	pb, ok := rowPointFor(fe, bPath)
	if !ok {
		t.Fatalf("b.md row not visible")
	}

	d := mw.Dispatcher()
	dblClick := func(p render.Point) {
		now := time.Now()
		d.SimulateClick(f, core.MouseButtonLeft, render.ScreenPoint{X: p.X, Y: p.Y}, 0, now)
		d.SimulateClick(f, core.MouseButtonLeft, render.ScreenPoint{X: p.X, Y: p.Y}, 0, now.Add(50*time.Millisecond))
	}

	dblClick(pa)
	if got := f.editorsTabs.Stack().Count(); got != 1 {
		t.Fatalf("after double-clicking a.md: tabs=%d, want 1 (alert=%q)", got, f.alert.BodyText())
	}

	// Live frame loop re-lays-out the page after the first tab mounts (and
	// the prompt label is detached). Recompute b.md's point against the
	// post-open layout, the way the user clicks where the row is drawn.
	fe.Update()
	mw.MeasureAndLayout(800, 600)
	pb, ok = rowPointFor(fe, bPath)
	if !ok {
		t.Fatalf("b.md row not visible after re-layout")
	}

	dblClick(pb)
	if got := f.editorsTabs.Stack().Count(); got != 2 {
		t.Fatalf("after double-clicking b.md: tabs=%d, want 2 (alert=%q) — REPRODUCED the bug", got, f.alert.BodyText())
	}
}
