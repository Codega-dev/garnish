package docpage

import (
	"testing"

	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// visible reports whether the widget with id is in the page and showing.
func visible(p *Page, id string) bool {
	w := core.FindByID(p, id)
	return w != nil && w.Base().IsVisible()
}

func TestEditableByDefault(t *testing.T) {
	p, _, _ := memPage(t, map[string]string{"/a.md": "hello"}, Options{})
	p.OpenPath("/a.md")
	fe := p.explorer()
	if !p.Editable() || !p.EditorAt("/a.md").Editable() || !visible(p, "editor-/a.md-toolbar") ||
		!visible(p, "editor-/a.md-comments.comment-composer") {
		t.Error("the page does not start editable")
	}
	if fe.OnNewFile == nil || fe.OnNewFolder == nil || fe.OnRename == nil || fe.OnDelete == nil || fe.OnMove == nil {
		t.Error("the explorer does not start with its editing commands")
	}
}

func TestSetEditableFlipsAtRuntime(t *testing.T) {
	p, mem, notes := memPage(t, map[string]string{"/a.md": "hello", "/b.md": "x"}, Options{})
	p.OpenPath("/a.md")
	ed := p.EditorAt("/a.md")
	src := p.commentSrcs["editor-/a.md-comments"]
	thread := src.Add(true, "a remark")
	typeInto(t, ed, "new ")
	dirty := ed.Source()
	replyRow := "editor-/a.md-comments." + thread + ".row-actions"
	frame := func() {
		p.Layout(render.Rect{X: 0, Y: 0, W: 1000, H: 700})
		p.Update()
	}
	frame()
	if !visible(p, replyRow) {
		t.Fatalf("no %s to hide; the check would prove nothing", replyRow)
	}

	p.SetEditable(false)
	frame()
	fe := p.explorer()
	for _, id := range []string{"editor-/a.md-toolbar", "editor-/a.md-comments.comment-composer", replyRow} {
		if visible(p, id) {
			t.Errorf("%s still shows with editing off", id)
		}
	}
	if fe.OnNewFile != nil || fe.OnNewFolder != nil || fe.OnRename != nil || fe.OnDelete != nil || fe.OnMove != nil {
		t.Error("the explorer still edits")
	}
	// The editor refuses text, undo and redo, whichever way they arrive.
	ed.OnTextInput('z')
	ed.OnKeyDown(&core.KeyEvent{Key: core.KeyZ, Modifiers: core.ModCtrl})
	ed.OnKeyDown(&core.KeyEvent{Key: core.KeyZ, Modifiers: core.ModMeta})
	if ed.Source() != dirty {
		t.Errorf("Source() = %q with editing off, want %q", ed.Source(), dirty)
	}
	// Nothing is written, and the edit is kept.
	if ok, failed := p.SaveAll(); ok != 0 || failed != 1 {
		t.Errorf("SaveAll = %d, %d; want the dirty tab counted as failed", ok, failed)
	}
	if n, _ := noteOn(*notes, "save:/a.md"); n.Kind != notify.Warning {
		t.Errorf("note = %+v, want a Warning", n)
	}
	if read(t, mem, "/a.md") != "hello" || !ed.IsDirty() {
		t.Error("a save went through, or the edit was dropped")
	}
	if src.Add(true, "another") != "" || len(ed.Comments.Threads()) != 1 {
		t.Error("a comment was added with editing off")
	}
	// Tabs and backends that come later are read-only too.
	p.OpenPath("/b.md")
	if p.EditorAt("/b.md").Editable() || visible(p, "editor-/b.md-toolbar") {
		t.Error("a tab opened with editing off is editable")
	}
	p.Rebind(mem, "/")
	if fe.OnNewFile != nil {
		t.Error("Rebind brought the explorer's commands back")
	}

	p.SetEditable(true)
	p.OpenPath("/a.md")
	frame()
	for _, id := range []string{"editor-/a.md-toolbar", "editor-/a.md-comments.comment-composer", replyRow} {
		if !visible(p, id) {
			t.Errorf("%s did not come back", id)
		}
	}
	if fe.OnNewFile == nil || fe.OnMove == nil || !p.EditorAt("/b.md").Editable() {
		t.Error("editing did not come back")
	}
	if ok, failed := p.SaveAll(); ok != 1 || failed != 0 || read(t, mem, "/a.md") != dirty {
		t.Errorf("SaveAll = %d, %d after switching on, file %q", ok, failed, read(t, mem, "/a.md"))
	}
}

// Editing can be off before the page is wired, over any backend.
func TestSetEditableBeforeWire(t *testing.T) {
	p := unmountAtEnd(t, New())
	p.SetEditable(false)
	p.UseFS(files.NewMemFS(), "/")
	p.Wire(nil)
	if fe := p.explorer(); fe.OnNewFile != nil || fe.OnDelete != nil {
		t.Error("the explorer edits")
	}
	p.SetEditable(true)
	if p.explorer().OnNewFile == nil {
		t.Error("the explorer's commands did not come back")
	}
}

// New file and New folder are in the row above the files, while there is something to
// make them with.
func TestNewFileIsInTheHeader(t *testing.T) {
	p, _, _ := memPage(t, map[string]string{"/a.md": "hello"}, Options{})
	asked := ""
	fe := p.explorer()
	fe.OnNewFileRequested = func(dir string) bool { asked = dir; return true }
	p.Layout(render.Rect{W: 1200, H: 700})
	if fe.RowOffset != 0 {
		t.Errorf("the explorer keeps a strip of %d", fe.RowOffset)
	}
	for _, id := range []string{"files-explorer-new-file", "files-explorer-new-folder"} {
		if !visible(p, id) {
			t.Errorf("no %s", id)
		}
	}
	if core.FindByID(p, "files-explorer-new-file").(*inputs.Button).TriggerClick(); asked == "" {
		t.Error("the button asks for nothing")
	}
	p.SetEditable(false)
	if visible(p, "files-explorer-new-file") || visible(p, "files-explorer-new-folder") {
		t.Error("a reader can make a file")
	}
	p.SetEditable(true)
	if !visible(p, "files-explorer-new-file") {
		t.Error("the button did not come back")
	}
}
