package docpage

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/editors"
)

// TestFiles_HasUnsavedChangesTracksEditors guards the editor half of the
// close aggregate: an edit dirties the page, MarkSaved clears it, and the
// dirty path list names the file.
func TestFiles_HasUnsavedChangesTracksEditors(t *testing.T) {
	f := New()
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

// Text that is not saved goes to another page over the same files, as when its person is
// back, with what was written there in between. Undo leads to the file.
func TestUnsavedTextComesBack(t *testing.T) {
	const list = "one\n\nold\n\nthree"
	for name, c := range map[string]struct {
		path, was, now string
		has            []string // the new tab's text
		warns          bool
	}{
		"nothing happened": {"/a.md", list, list, []string{"one", "new", "three"}, false},
		"another place":    {"/a.md", list, "one\n\nold\n\n3", []string{"one", "new", "3"}, false},
		"the same place":   {"/a.md", list, "one\n\ntheirs\n\nthree", []string{"one", "theirs", "three"}, false}, // new is a suggestion
		"a code block":     {"/a.md", "```\nan old line\n```", "```\ntheir line\n```", []string{"new"}, true},
		"plain":            {"/a.txt", "a\nold\nb\n", "a\nold\nc\n", []string{"a", "new", "c"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			first, mem, _ := memPage(t, map[string]string{c.path: c.was, "/clean.md": "x"}, Options{})
			first.OpenPath("/clean.md")
			first.OpenPath(c.path)
			replaceWord(t, first.EditorAt(c.path), "old", "new")
			held := first.UnsavedTexts()
			if len(held) != 1 {
				t.Fatalf("held %+v", held)
			}
			if err := mem.Seed(map[string]string{c.path: c.now}); err != nil {
				t.Fatal(err)
			}
			p, notes := pageOver(t, mem, Options{})
			err := errors.New("not called")
			p.BringBack(held[0], func(e error) { err = e })
			if err != nil {
				t.Fatal(err)
			}
			ed := p.EditorAt(c.path)
			for _, want := range c.has {
				if !strings.Contains(ed.Source(), want) {
					t.Errorf("%q has no %q", ed.Source(), want)
				}
			}
			if !p.HasUnsavedChanges() || read(t, mem, c.path) != c.now {
				t.Errorf("unsaved %v, the file has %q", p.HasUnsavedChanges(), read(t, mem, c.path))
			}
			if name == "the same place" && !strings.Contains(fmt.Sprintf("%+v", ed.SavePoint().Review.Suggestions), "new") {
				t.Errorf("no suggestion: %+v", ed.SavePoint().Review)
			}
			if got := strings.Contains(fmt.Sprint(*notes), "compare the two"); got != c.warns {
				t.Errorf("notes %v", *notes)
			}
		})
	}

	p, _, _ := memPage(t, nil, Options{})
	var err error
	p.BringBack(UnsavedText{Path: "/gone.md", Mine: "text"}, func(e error) { err = e })
	if err == nil || len(p.OpenPaths()) > 0 {
		t.Errorf("a file that is gone: %v, open %v", err, p.OpenPaths())
	}
}
