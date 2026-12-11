package pages

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/render"
)

// TestDesigner_ExplorerRenameUpdatesTab guards the explorer → tab link: when
// a file open in a canvas tab is renamed in the file explorer, the
// FileRenamed signal handler must re-point the tab's Canvas and re-label
// the tab. Without it the tab keeps the stale path (saves go to the old
// name) under the stale label.
func TestDesigner_ExplorerRenameUpdatesTab(t *testing.T) {
	dir := t.TempDir()
	a := seedCanvasFile(t, dir, "a")

	d := newTestDesigner(t)
	d.OpenCanvasTab(a)
	idx := d.canvasTabs.Active()

	newPath := filepath.Join(dir, "renamed.garnish")
	if err := os.Rename(a, newPath); err != nil {
		t.Fatalf("setup rename: %v", err)
	}
	d.handleExplorerFileRenamed(files.FileRenamedEvent{OldPath: a, NewPath: newPath})

	c, _ := d.canvasTabs.Stack().PageAt(idx).(*widgets.Canvas)
	if c == nil || c.Path != newPath {
		t.Fatalf("tab canvas Path = %q, want %q", canvasPathOrEmpty(c), newPath)
	}
	if got := d.canvasTabs.HeaderButton(idx).Text; got != "renamed.garnish" {
		t.Errorf("tab label = %q, want %q", got, "renamed.garnish")
	}
}

// TestDesigner_ExplorerRenameIgnoresUnrelatedTabs covers the handler's
// scoping: a rename must not touch tabs open on other files (or untitled
// tabs with no path at all).
func TestDesigner_ExplorerRenameIgnoresUnrelatedTabs(t *testing.T) {
	dir := t.TempDir()
	a := seedCanvasFile(t, dir, "a")
	b := seedCanvasFile(t, dir, "b")

	d := newTestDesigner(t)
	d.OpenCanvasTab(a)
	d.OpenCanvasTab(b)
	bIdx := d.canvasTabs.Active()

	newA := filepath.Join(dir, "a-renamed.garnish")
	if err := os.Rename(a, newA); err != nil {
		t.Fatalf("setup rename: %v", err)
	}
	d.handleExplorerFileRenamed(files.FileRenamedEvent{OldPath: a, NewPath: newA})

	c, _ := d.canvasTabs.Stack().PageAt(bIdx).(*widgets.Canvas)
	if c == nil || c.Path != b {
		t.Fatalf("unrelated tab moved: Path = %q, want %q", canvasPathOrEmpty(c), b)
	}
	if got := d.canvasTabs.HeaderButton(bIdx).Text; got != "b.garnish" {
		t.Errorf("unrelated tab relabelled: got %q", got)
	}
	// The boot untitled tab (index 0) must keep its empty path.
	if u, _ := d.canvasTabs.Stack().PageAt(0).(*widgets.Canvas); u != nil && u.Path != "" {
		t.Errorf("untitled tab gained a path: %q", u.Path)
	}
}

// TestDesigner_ExplorerDirRenameUpdatesNestedTabs covers folder renames: a
// tab open on a file beneath the renamed folder must follow it via prefix
// rewrite, not just exact path matches.
func TestDesigner_ExplorerDirRenameUpdatesNestedTabs(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	a := seedCanvasFile(t, sub, "a")

	d := newTestDesigner(t)
	d.OpenCanvasTab(a)
	idx := d.canvasTabs.Active()

	newSub := filepath.Join(dir, "sub-renamed")
	if err := os.Rename(sub, newSub); err != nil {
		t.Fatalf("setup rename: %v", err)
	}
	d.handleExplorerFileRenamed(files.FileRenamedEvent{OldPath: sub, NewPath: newSub, IsDir: true})

	want := filepath.Join(newSub, "a.garnish")
	c, _ := d.canvasTabs.Stack().PageAt(idx).(*widgets.Canvas)
	if c == nil || c.Path != want {
		t.Fatalf("nested tab Path = %q, want %q", canvasPathOrEmpty(c), want)
	}
}

// TestDesigner_RenameCanvasFileMovesFileAndTab covers the reverse link:
// renaming from the tab header must move the file on disk and re-point +
// re-label the tab.
func TestDesigner_RenameCanvasFileMovesFileAndTab(t *testing.T) {
	dir := t.TempDir()
	a := seedCanvasFile(t, dir, "a")

	d := newTestDesigner(t)
	d.OpenCanvasTab(a)
	idx := d.canvasTabs.Active()

	d.renameCanvasFile(idx, "renamed.garnish")

	want := filepath.Join(dir, "renamed.garnish")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("renamed file missing on disk: %v", err)
	}
	if _, err := os.Stat(a); !os.IsNotExist(err) {
		t.Fatalf("old path still on disk: %q", a)
	}
	c, _ := d.canvasTabs.Stack().PageAt(idx).(*widgets.Canvas)
	if c == nil || c.Path != want {
		t.Fatalf("tab canvas Path = %q, want %q", canvasPathOrEmpty(c), want)
	}
	if got := d.canvasTabs.HeaderButton(idx).Text; got != "renamed.garnish" {
		t.Errorf("tab label = %q, want %q", got, "renamed.garnish")
	}
}

// TestDesigner_RenameCanvasFileRejectsCollision guards against clobbering:
// renaming onto an existing name must leave disk and tab untouched.
func TestDesigner_RenameCanvasFileRejectsCollision(t *testing.T) {
	dir := t.TempDir()
	a := seedCanvasFile(t, dir, "a")
	seedCanvasFile(t, dir, "taken")

	d := newTestDesigner(t)
	d.OpenCanvasTab(a)
	idx := d.canvasTabs.Active()

	d.renameCanvasFile(idx, "taken.garnish")

	c, _ := d.canvasTabs.Stack().PageAt(idx).(*widgets.Canvas)
	if c == nil || c.Path != a {
		t.Fatalf("colliding rename moved the tab: Path = %q, want %q", canvasPathOrEmpty(c), a)
	}
	if _, err := os.Stat(a); err != nil {
		t.Fatalf("original file disturbed: %v", err)
	}
}

// TestDesigner_UntitledTabHasNoRenameMenu covers the tab-menu guard:
// untitled tabs have no file on disk, so right-clicking them must not arm
// a rename menu.
func TestDesigner_UntitledTabHasNoRenameMenu(t *testing.T) {
	d := newTestDesigner(t)
	// Boot opens a single untitled tab at index 0.
	d.showCanvasTabMenu(0, render.Point{})
	if d.canvasTabMenu != nil {
		t.Errorf("untitled tab must not arm a rename menu")
	}
}
