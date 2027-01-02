package docpage

import (
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

func sourcePane(t *testing.T, src string) (*ProseTabPane, *editors.Editor, *editors.Editor) {
	t.Helper()
	p := unmountAtEnd(t, NewProseTabPane("p"))
	ed := p.Editor()
	ed.Author = "ann"
	ed.SetFlavor(editors.MarkdownFlavor{})
	ed.Reload(src)
	p.Toolbar().SetEditor(ed)
	p.offerSource(true)
	return p, ed, p.SourceEditor()
}

// typeAfter types s behind the first text that holds mark.
func typeAfter(t *testing.T, ed *editors.Editor, mark, s string) {
	t.Helper()
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		if i := strings.Index(l.Text(), mark); i >= 0 {
			ed.InsertText(editors.Position{NodeID: l.NodeID(), Offset: len([]rune(l.Text()[:i+len(mark)]))}, s)
			return
		}
	}
	t.Fatalf("no %q in %q", mark, ed.Source())
}

const sourceDoc = "# Title\n\nFirst paragraph.\n\n- one\n- two\n\nLast paragraph.\n"

// TestSourceView_LooksAndBack changes nothing by looking.
func TestSourceView_LooksAndBack(t *testing.T) {
	p, ed, box := sourcePane(t, sourceDoc)
	for _, b := range ed.Doc.Children() {
		if len(editors.LeavesInOrder(b)) > 0 && strings.HasPrefix(editors.LeavesInOrder(b)[0].Text(), "Last") {
			ed.Selection = caretAt(b)
		}
	}
	at, first := ed.Selection.Focus.NodeID, ed.Doc.Children()[0]
	p.ShowSource(true)
	if box.Source() != ed.Source() || !box.IsVisible() || ed.IsVisible() || p.Toolbar().Editor != box {
		t.Fatalf("the source does not show: %q", box.Source())
	}
	if l := editors.FindNode(box.Doc, box.Selection.Focus.NodeID); l == nil || l.Text() != "Last paragraph." {
		t.Errorf("the caret is in %v, want in the paragraph it was in", l)
	}
	p.ShowSource(false)
	if ed.IsDirty() || ed.Doc.Children()[0] != first || p.Toolbar().Editor != ed || !ed.IsVisible() || box.IsVisible() {
		t.Error("looking at the source changed the document")
	}
	if ed.Selection.Focus.NodeID != at {
		t.Error("the caret is in another place")
	}
}

func TestSourceView_EditIsOneStep(t *testing.T) {
	p, ed, box := sourcePane(t, sourceDoc)
	p.ShowSource(true)
	typeAfter(t, box, "First", " **bold**")
	typeAfter(t, box, "- two", "\n- three")
	p.ShowSource(false)
	if got := ed.Source(); !strings.Contains(got, "First **bold** paragraph.") || !strings.Contains(got, "- three") {
		t.Fatalf("source\n%s", got)
	}
	ed.Undo()
	if got := ed.Source(); strings.TrimSpace(got) != strings.TrimSpace(sourceDoc) {
		t.Errorf("after one undo\n%s", got)
	}
}

// TestSourceView_KeepsWhatOthersWrite has somebody write in the page while its source
// is open: before anything is typed there, meanwhile, and at the end.
func TestSourceView_KeepsWhatOthersWrite(t *testing.T) {
	p, ed, box := sourcePane(t, sourceDoc)
	p.ShowSource(true)
	typeAfter(t, ed, "Title", " by ben")
	p.syncSource()
	if !strings.Contains(box.Source(), "# Title by ben") {
		t.Errorf("the source does not show what was written:\n%s", box.Source())
	}
	typeAfter(t, box, "First", " my")
	typeAfter(t, ed, "Last", " ben's")
	p.source.due = time.Now().Add(-time.Second)
	p.syncSource()
	typeAfter(t, box, "- one", " mine")
	typeAfter(t, ed, "ben's", " long")
	p.ShowSource(false)
	want := "# Title by ben\n\nFirst my paragraph.\n\n- one mine\n- two\n\nLast ben's long paragraph."
	if got := strings.TrimSpace(ed.Source()); got != want {
		t.Errorf("source\n%s\nwant\n%s", got, want)
	}
}

// TestSourceView_SameLines has two people write in lines beside each other: what one of
// them wrote is a suggestion then, and nothing is lost.
func TestSourceView_SameLines(t *testing.T) {
	p, ed, box := sourcePane(t, sourceDoc)
	p.ShowSource(true)
	typeAfter(t, box, "- one", " mine")
	typeAfter(t, ed, "two", " ben's")
	p.ShowSource(false)
	var all strings.Builder
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		all.WriteString(l.Text() + "\n")
	}
	if got := all.String(); !strings.Contains(got, "mine") || !strings.Contains(got, "ben's") {
		t.Errorf("text\n%s", got)
	}
}

// TestSourceView_WhileSuggesting keeps the suggestions there are, and takes no typing
// that it would have to put in without suggesting it.
func TestSourceView_WhileSuggesting(t *testing.T) {
	p, ed, box := sourcePane(t, sourceDoc)
	ed.SetSuggesting(true)
	typeAfter(t, ed, "First", " maybe")
	p.ShowSource(true)
	note := core.FindByID(p, "p-source-note").(*inputs.Notice)
	if box.Editable() || !note.OwnVisible() || strings.Contains(box.Source(), "maybe") {
		t.Errorf("editable %v, note %q, source %q", box.Editable(), note.BodyText(), box.Source())
	}
	ed.SetSuggesting(false)
	p.syncSource()
	if !box.Editable() || note.OwnVisible() {
		t.Error("the source cannot be changed after suggesting")
	}
	typeAfter(t, box, "Last", " sure")
	p.ShowSource(false)
	if n := len(ed.Suggestions()); n != 1 || !strings.Contains(ed.Source(), "Last sure") {
		t.Errorf("%d suggestions, source %q", n, ed.Source())
	}
}

func TestSourceView_Saves(t *testing.T) {
	p, ed, box := sourcePane(t, sourceDoc)
	var saved string
	ed.OnSave = func(_, src string) { saved = src }
	p.ShowSource(true)
	typeAfter(t, box, "First", " new")
	box.OnSave("", "")
	if !strings.Contains(saved, "First new") {
		t.Errorf("saved %q", saved)
	}
}

// sourceTab opens a page with its source showing, in which " more" is typed and not in the
// document yet.
func sourceTab(t *testing.T) (*Page, *files.MemFS, *ProseTabPane) {
	t.Helper()
	p, mem, _ := memPage(t, map[string]string{"/a.md": sourceDoc, "/b.md": "b\n"}, Options{})
	p.OpenPath("/a.md")
	v := p.paneOf("/a.md")
	v.ShowSource(true)
	typeAfter(t, v.SourceEditor(), "First", " more")
	return p, mem, v
}

func TestSourceView_EditingGoesOff(t *testing.T) {
	p, _, v := sourceTab(t)
	p.SetEditable(false)
	if v.ShowsSource() || !strings.Contains(v.Editor().Source(), "First more") {
		t.Errorf("the source shows: %v, and the document is %q", v.ShowsSource(), v.Editor().Source())
	}
}

func TestSourceView_SuggestingKeepsWhatWasTyped(t *testing.T) {
	p, ed, box := sourcePane(t, sourceDoc)
	p.ShowSource(true)
	typeAfter(t, box, "First", " more")
	ed.SetSuggesting(true)
	p.syncSource()
	if box.Editable() || !strings.Contains(ed.Source(), "First more") {
		t.Errorf("editable %v, source %q", box.Editable(), ed.Source())
	}
}

func TestSourceView_WhatIsTypedIsUnsaved(t *testing.T) {
	t.Run("closing asks", func(t *testing.T) {
		p, mem, _ := sourceTab(t)
		if !p.HasUnsavedChanges() || len(p.DirtyEditorPaths()) != 1 {
			t.Error("nothing is unsaved")
		}
		p.closeEditorTab(p.openEditors["/a.md"])
		if len(p.OpenPaths()) != 1 {
			t.Fatal("the tab closed without asking")
		}
		p.editorCloseSave()
		if got := read(t, mem, "/a.md"); !strings.Contains(got, "First more") || len(p.OpenPaths()) != 0 {
			t.Errorf("saved %q, open %v", got, p.OpenPaths())
		}
	})
	t.Run("another document opens", func(t *testing.T) {
		p, _, _ := sourceTab(t)
		p.SetTabs(false)
		p.OpenPath("/b.md")
		if len(p.OpenPaths()) != 2 {
			t.Errorf("open: %v", p.OpenPaths())
		}
	})
	for name, save := range map[string]func(*Page){
		"save all": func(p *Page) { p.SaveAll() },
		"save one": func(p *Page) { p.SavePath("/a.md") },
	} {
		t.Run(name, func(t *testing.T) {
			p, mem, _ := sourceTab(t)
			save(p)
			if got := read(t, mem, "/a.md"); !strings.Contains(got, "First more") || p.HasUnsavedChanges() {
				t.Errorf("saved %q, unsaved %v", got, p.DirtyEditorPaths())
			}
		})
	}
	t.Run("kept for later", func(t *testing.T) {
		p, _, v := sourceTab(t)
		v.Editor().SetEditable(false) // so that it cannot go into the document
		if u := p.UnsavedTexts(); len(u) != 1 || !strings.Contains(u[0].Mine, "First more") {
			t.Errorf("unsaved %+v", u)
		}
	})
}

func TestSourceView_FileReadAgain(t *testing.T) {
	p, mem, _ := memPage(t, map[string]string{"/a.md": sourceDoc}, Options{})
	p.OpenPath("/a.md")
	v := p.paneOf("/a.md")
	v.ShowSource(true)
	mem.WriteFile("/a.md", []byte("Another text.\n"), func(error) {})
	p.Reload("/a.md")
	v.syncSource()
	if got := v.SourceEditor().Source(); !strings.Contains(got, "Another text.") {
		t.Errorf("the source shows %q", got)
	}
}
