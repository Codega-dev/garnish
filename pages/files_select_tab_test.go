package pages

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.com/garnish/app/localfs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestFiles_DoubleClickAlreadyOpenSelectsItsTab reproduces the reported bug:
// double-clicking a file that is already open in a background tab should switch
// to that tab, not no-op.
func TestFiles_DoubleClickAlreadyOpenSelectsItsTab(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.go", "b.go"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prev, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })

	f := NewFiles()
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	f.Wire(func(string) {})
	fe := core.FindByID(f, "files-page-explorer").(*files.FileExplorer)
	tabs := core.FindByID(f, "files-editors-tabs").(*inputs.TabView)
	f.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	dblClick := func(label string) {
		rowIdx := -1
		for i, n := range fe.VisibleNodes() {
			if n.Label == label {
				rowIdx = i
				break
			}
		}
		if rowIdx < 0 {
			t.Fatalf("%s not in visible rows", label)
		}
		pos := render.Point{
			X: fe.Bounds().X + 100,
			Y: fe.Bounds().Y + fe.RowOffset + rowIdx*fe.RowHeightPx() + 5,
		}
		fe.OnDoubleClick(&core.MouseEvent{Pos: pos, Button: core.MouseButtonLeft})
		f.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	}

	dblClick("a.go") // tab 0
	dblClick("b.go") // tab 1
	if got := tabs.Stack().Count(); got != 2 {
		t.Fatalf("want 2 tabs, got %d", got)
	}

	// Switch to a.go's tab, then re-open b.go from the explorer.
	tabs.Select(0)
	if tabs.Active() != 0 {
		t.Fatalf("setup: want tab 0 active, got %d", tabs.Active())
	}
	dblClick("b.go")

	if got := tabs.Stack().Count(); got != 2 {
		t.Fatalf("re-opening b.go must not add a tab; got %d tabs", got)
	}
	if tabs.Active() != 1 {
		t.Fatalf("double-clicking already-open b.go should select its tab (1); active=%d", tabs.Active())
	}
}

// TestFiles_DoubleClickAlreadyOpen_ThroughDispatcher drives the same scenario
// through the real dispatcher (two synthesized clicks), the path the live app
// takes, rather than calling OnDoubleClick directly.
func TestFiles_DoubleClickAlreadyOpen_ThroughDispatcher(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.go", "b.go"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prev, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })

	f := NewFiles()
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	f.Wire(func(string) {})
	fe := core.FindByID(f, "files-page-explorer").(*files.FileExplorer)
	tabs := core.FindByID(f, "files-editors-tabs").(*inputs.TabView)
	f.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	d := dispatch.NewDispatcher()
	prevD := dispatch.SetActiveDispatcher(d)
	t.Cleanup(func() { dispatch.SetActiveDispatcher(prevD) })
	d.AttachDragLayer(dnd.NewController())

	rowPos := func(label string) render.ScreenPoint {
		for i, n := range fe.VisibleNodes() {
			if n.Label == label {
				return render.ScreenPoint{
					X: fe.Bounds().X + 100,
					Y: fe.Bounds().Y + fe.RowOffset + i*fe.RowHeightPx() + fe.RowHeightPx()/2,
				}
			}
		}
		t.Fatalf("%s not in visible rows", label)
		return render.ScreenPoint{}
	}
	// refreshBetween, when true, fires an FS refresh between the two clicks —
	// recreating the row cell widgets, the real-world condition (the file
	// watcher firing) that used to break the double-click.
	dblClick := func(label string, at time.Time, refreshBetween bool) {
		p := rowPos(label)
		d.SimulateMouseDown(f, core.MouseButtonLeft, p, 0, at)
		d.SimulateMouseUp(f, core.MouseButtonLeft, p, 0, at)
		if refreshBetween {
			fe.Refresh()
			f.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
		}
		at = at.Add(120 * time.Millisecond)
		d.SimulateMouseDown(f, core.MouseButtonLeft, p, 0, at)
		d.SimulateMouseUp(f, core.MouseButtonLeft, p, 0, at)
		f.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	}

	now := time.Now()
	dblClick("a.go", now, false)
	now = now.Add(time.Second)
	dblClick("b.go", now, false)
	if got := tabs.Stack().Count(); got != 2 {
		t.Fatalf("want 2 tabs, got %d", got)
	}

	tabs.Select(0)
	now = now.Add(time.Second)
	dblClick("b.go", now, true) // FS refresh recreates the row mid-double-click

	if got := tabs.Stack().Count(); got != 2 {
		t.Fatalf("re-opening b.go must not add a tab; got %d tabs", got)
	}
	if tabs.Active() != 1 {
		t.Fatalf("double-clicking already-open b.go should select its tab (1); active=%d", tabs.Active())
	}
}
