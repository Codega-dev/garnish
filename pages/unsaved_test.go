package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/render"
)

// TestDesigner_HasUnsavedChangesTracksTabs guards the close-guard input:
// a fresh designer is clean, a canvas mutation dirties it, and MarkSaved
// clears it again.
func TestDesigner_HasUnsavedChangesTracksTabs(t *testing.T) {
	d := newTestDesigner(t)
	if d.HasUnsavedChanges() {
		t.Fatalf("fresh designer should be clean")
	}
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
		t.Fatalf("drop should succeed")
	}
	if !d.HasUnsavedChanges() {
		t.Errorf("designer should report unsaved changes after a canvas mutate")
	}
	d.canvas.MarkSaved()
	if d.HasUnsavedChanges() {
		t.Errorf("designer should be clean after MarkSaved")
	}
}

// TestDesigner_DirtyCanvasLabelsListsOnlyDirtyTabs guards the prompt's
// item list: only dirty tabs are named, in tab order, so the user knows
// exactly what closing would discard.
func TestDesigner_DirtyCanvasLabelsListsOnlyDirtyTabs(t *testing.T) {
	dir := t.TempDir()
	a := seedCanvasFile(t, dir, "a")
	b := seedCanvasFile(t, dir, "b")

	d := newTestDesigner(t)
	d.OpenCanvasTab(a)
	d.OpenCanvasTab(b)
	if got := d.DirtyCanvasLabels(); len(got) != 0 {
		t.Fatalf("fresh tabs should list no dirty labels, got %v", got)
	}
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
		t.Fatalf("drop should succeed")
	}
	got := d.DirtyCanvasLabels()
	if len(got) != 1 || got[0] != "b.garnish" {
		t.Fatalf("want only [b.garnish] dirty, got %v", got)
	}
}

// TestDesigner_CloseCleanTabRemovesWithoutPrompt guards the tab-close
// fast path: a clean tab closes immediately. (A dirty tab would show the
// modal prompt; asserting the removal here proves the guard let the clean
// tab through without touching dialog code.)
func TestDesigner_CloseCleanTabRemovesWithoutPrompt(t *testing.T) {
	d := newTestDesigner(t)
	before := d.canvasTabs.Stack().Count()
	if before == 0 {
		t.Fatalf("boot should open an untitled tab")
	}
	if d.HasUnsavedChanges() {
		t.Fatalf("boot tab should be clean")
	}
	d.closeCanvasTab(d.canvasTabs.Active())
	if got := d.canvasTabs.Stack().Count(); got != before-1 {
		t.Fatalf("clean tab should close at once: want %d tabs, got %d", before-1, got)
	}
}

// TestFiles_HasUnsavedChangesTracksEditors guards the editor half of the
// close aggregate: an edit dirties the page, MarkSaved clears it, and the
// dirty path list names the file.
func TestFiles_HasUnsavedChangesTracksEditors(t *testing.T) {
	f := NewFiles()
	if f.HasUnsavedChanges() {
		t.Fatalf("files page with no editors should be clean")
	}
	const path = "notes.txt"
	_, ed, err := f.buildEditorTab(path, "hello")
	if err != nil {
		t.Fatalf("buildEditorTab: %v", err)
	}
	f.openEditors[path] = 0
	f.editorByPath[path] = ed

	ed.InsertText(editors.FirstPosition(ed.Doc), " world")
	if !f.HasUnsavedChanges() {
		t.Errorf("files page should report unsaved changes after an edit")
	}
	if got := f.DirtyEditorPaths(); len(got) != 1 || got[0] != path {
		t.Errorf("want dirty paths [%s], got %v", path, got)
	}
	ed.MarkSaved()
	if f.HasUnsavedChanges() {
		t.Errorf("files page should be clean after MarkSaved")
	}
}

// TestMainPage_HasUnsavedChangesAggregatesDesigner is the cross-component
// regression guard: the window-close predicate must see canvas dirt even
// though MainPage never touches canvas state directly — a mutation that
// crosses the Designer boundary has to flip the shell-level answer.
func TestMainPage_HasUnsavedChangesAggregatesDesigner(t *testing.T) {
	s := newTestShell(t)
	d := designerOf(t, s)
	if s.HasUnsavedChanges() {
		t.Fatalf("fresh shell should be clean")
	}
	d.canvas.Layout(render.Rect{X: 0, Y: 0, W: 200, H: 100})
	if !d.canvas.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
		t.Fatalf("drop should succeed")
	}
	if !s.HasUnsavedChanges() {
		t.Errorf("shell should report unsaved changes after a canvas mutate")
	}
	if got := s.UnsavedSummary(); len(got) != 1 || got[0] != "Untitled" {
		t.Errorf("want summary [Untitled], got %v", got)
	}
	d.canvas.MarkSaved()
	if s.HasUnsavedChanges() {
		t.Errorf("shell should be clean after MarkSaved")
	}
}
