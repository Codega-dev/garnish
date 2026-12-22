package pages

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/localfs"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/render"
)

// keyboard stages a real dispatcher over root with a scripted input source, and
// returns a func that delivers one chord. Shortcut routing is decided by which
// widget has focus and whether it consumes the key, so these tests go through
// the dispatcher rather than calling root.OnKeyDown — that shortcut would test
// the handler and skip the routing, which is where the bugs live.
func keyboard(t *testing.T, root core.Widget) (func(w core.Widget), func(mods core.Modifiers, k core.Key)) {
	t.Helper()
	script := dispatch.NewScriptInput()
	prevInput := dispatch.SetInputSource(script)
	t.Cleanup(func() { dispatch.SetInputSource(prevInput) })
	d := dispatch.NewDispatcher()
	prevDispatcher := dispatch.SetActiveDispatcher(d)
	t.Cleanup(func() { dispatch.SetActiveDispatcher(prevDispatcher) })

	focus := func(w core.Widget) { d.SetFocus(w) }
	press := func(mods core.Modifiers, k core.Key) {
		if mods.Has(core.ModCtrl) {
			script.SetKey(core.KeyControl, true)
		}
		if mods.Has(core.ModShift) {
			script.SetKey(core.KeyShift, true)
		}
		script.SetKey(k, true)
		d.DispatchFrame(root)
		script.NextFrame()
		script.SetKey(k, false)
		script.SetKey(core.KeyControl, false)
		script.SetKey(core.KeyShift, false)
		d.DispatchFrame(root)
		script.NextFrame()
	}
	return focus, press
}

// openMountedEditor opens filePath (which must exist) through the explorer's
// open-file handler and returns its editor. Unlike building an editor with
// openEditorForPath and discarding the view, this leaves the editor attached
// to the shell's tree, which the dispatcher requires before it keeps focus on
// a widget.
func openMountedEditor(t *testing.T, s *MainPage, f *Files, filePath string) *editors.Editor {
	t.Helper()
	s.Layout(render.Rect{X: 0, Y: 0, W: 1200, H: 800})
	f.openFileEntry(files.FileEntry{Path: filePath, Name: filepath.Base(filePath)})
	ed := f.editorByPath[filePath]
	if ed == nil {
		t.Fatalf("opening %q did not register an editor", filePath)
	}
	return ed
}

// The happy path for a file editor: it owns a document, so Ctrl+S saves THAT
// document and the canvas is left alone. Both halves matter — an editor that
// let the key through would write the canvas behind the user's back, and one
// that ate it without saving is the bug this pairing guards.
//
// Note what this does NOT reach: the editor's own keymap consumes the chord, so
// the root shortcut and the file.save command never run. The command's
// editor-first routing is exercised from the palette / menu, and is covered
// separately below.
func TestShortcuts_CtrlS_FocusedFileEditorSavesItselfNotTheCanvas(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(filePath, []byte("first\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	canvasPath := filepath.Join(root, "page.glimmer.go")

	s := newTestShell(t)
	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	c.Path = canvasPath

	f, _ := core.FindByID(s, "files").(*Files)
	if f == nil {
		t.Fatal("files page not found in the shell")
	}
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	// Open the file through the explorer's own open path, so the editor is
	// mounted in the shell (the dispatcher drops focus on an unattached
	// widget), built with the real OnSave (persistEditor), and registered
	// under its path so FocusedEditor can find it.
	ed := openMountedEditor(t, s, f, filepath.ToSlash(filePath))
	leaf := editors.LeavesInOrder(ed.Doc)[0]
	ed.InsertText(editors.Position{NodeID: leaf.NodeID(), Offset: 0}, "edited ")

	focus, press := keyboard(t, s)
	focus(ed)
	press(core.ModCtrl, core.KeyS)

	got, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("read back the editor's file: %v", err)
	}
	if string(got) == "first\n" {
		t.Errorf("Ctrl+S in a focused editor did not save it; file still %q", got)
	}
	if _, err := os.Stat(canvasPath); err == nil {
		t.Error("Ctrl+S in a focused editor also wrote the canvas — the save was routed twice")
	}
}

// The same precedence, reached the other way: invoking Save from the command
// palette or a menu while an editor has focus must still target the editor's
// file, not the active canvas. Nothing consumes the key on this path, so the
// decision rests entirely on file.save's own focus check.
func TestShortcuts_SaveCommand_PrefersTheFocusedEditorOverTheCanvas(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.ToSlash(filepath.Join(root, "notes.txt"))
	if err := os.WriteFile(filePath, []byte("first\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	canvasPath := filepath.Join(root, "page.glimmer.go")

	s := newTestShell(t)
	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	c.Path = canvasPath

	f, _ := core.FindByID(s, "files").(*Files)
	if f == nil {
		t.Fatal("files page not found in the shell")
	}
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	ed := openMountedEditor(t, s, f, filePath)
	leaf := editors.LeavesInOrder(ed.Doc)[0]
	ed.InsertText(editors.Position{NodeID: leaf.NodeID(), Offset: 0}, "edited ")

	focus, _ := keyboard(t, s)
	focus(ed)
	mustRunAction(t, s, "file.save")

	if got, _ := os.ReadFile(filePath); string(got) == "first\n" {
		t.Errorf("the Save command did not save the focused editor; file still %q", got)
	}
	if _, err := os.Stat(canvasPath); err == nil {
		t.Error("the Save command wrote the canvas while an editor had focus")
	}
}

// The sibling of the Ctrl+S regression: an Editor sitting on the design canvas
// is a design-time node, not a document. It has nothing of its own to undo, so
// Ctrl+Z must reach the canvas — otherwise the user's last canvas edit is
// unreachable while a field is selected.
func TestShortcuts_CtrlZ_CanvasEditorFocusStillUndoesTheCanvas(t *testing.T) {
	s := newTestShell(t)
	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Editor"}) {
		t.Fatal("OnDrop should have accepted the Editor payload")
	}
	if got := len(c.Doc().Root.Children); got != 1 {
		t.Fatalf("expected the drop to add one node, got %d", got)
	}
	nodeID := c.Doc().Root.Children[0].ID
	ed, _ := core.FindByID(c, nodeID).(*editors.Editor)
	if ed == nil {
		t.Fatalf("dropped node %q is not a live Editor", nodeID)
	}

	focus, press := keyboard(t, s)
	focus(ed) // what clicking the field on the canvas does
	press(core.ModCtrl, core.KeyZ)

	if got := len(c.Doc().Root.Children); got != 0 {
		t.Errorf("Ctrl+Z did not undo the canvas edit; %d children remain", got)
	}
}

// Ctrl+Y must redo the canvas when nothing with its own history has focus —
// it is the editor keymap's redo chord, and the root previously ignored it,
// so canvas redo was reachable only via Ctrl+Shift+Z.
func TestShortcuts_CtrlY_RedoesTheCanvas(t *testing.T) {
	s := newTestShell(t)
	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatal("OnDrop should have accepted the Button payload")
	}
	if !c.Undo() {
		t.Fatal("precondition: Undo should have removed the drop")
	}
	if got := len(c.Doc().Root.Children); got != 0 {
		t.Fatalf("precondition: want 0 children after Undo, got %d", got)
	}

	focus, press := keyboard(t, s)
	focus(c)
	press(core.ModCtrl, core.KeyY)

	if got := len(c.Doc().Root.Children); got != 1 {
		t.Errorf("Ctrl+Y did not redo the canvas edit; %d children, want 1", got)
	}
}

// The counterweight, and the reason the editor's undo binding can't simply
// always decline: an editor with its own history must keep Ctrl+Z. If it fell
// through, typing in a file tab and hitting undo would silently roll back the
// canvas instead of the text.
func TestShortcuts_CtrlZ_FileEditorWithHistoryKeepsTheKey(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.ToSlash(filepath.Join(root, "notes.txt"))
	if err := os.WriteFile(filePath, []byte("first\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := newTestShell(t)
	c := designerOf(t, s).ActiveCanvas()
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Button"}) {
		t.Fatal("OnDrop should have accepted the Button payload")
	}
	before := len(c.Doc().Root.Children)

	f, _ := core.FindByID(s, "files").(*Files)
	if f == nil {
		t.Fatal("files page not found in the shell")
	}
	f.UseFS(localfs.New(), filepath.ToSlash(root))
	ed := openMountedEditor(t, s, f, filePath)
	leaf := editors.LeavesInOrder(ed.Doc)[0]
	ed.InsertText(editors.Position{NodeID: leaf.NodeID(), Offset: 0}, "X")
	if ed.Source() == "first\n" {
		t.Fatal("the staged edit did not land in the editor")
	}

	focus, press := keyboard(t, s)
	focus(ed)
	press(core.ModCtrl, core.KeyZ)

	if ed.Source() != "first\n" {
		t.Errorf("editor did not undo its own edit: source = %q", ed.Source())
	}
	if got := len(c.Doc().Root.Children); got != before {
		t.Errorf("Ctrl+Z inside a file editor reached the canvas: %d children, want %d", got, before)
	}
}
