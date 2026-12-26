package docpage

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"example.com/garnish/app/collab"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
)

// wholeBatch is a backend that takes several files as one change.
type wholeBatch struct{ *files.MemFS }

func (b wholeBatch) WriteBatch(ops []files.BatchOp, done func(files.BatchResult)) {
	var r files.BatchResult
	for _, op := range ops {
		b.WriteFile(op.Path, op.Data, func(err error) { r.Err = err })
	}
	done(r)
}

func withFrontMatter(m MarkdownSetup) { m.Flavor.FrontMatter = true }

// replaceWord changes the first old in the document to word.
func replaceWord(t *testing.T, ed *editors.Editor, old, word string) {
	t.Helper()
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		if i := strings.Index(l.Text(), old); i >= 0 {
			at := len([]rune(l.Text()[:i]))
			ed.DeleteRange(editors.Range{Anchor: editors.Position{NodeID: l.NodeID(), Offset: at}, Focus: editors.Position{NodeID: l.NodeID(), Offset: at + len([]rune(old))}})
			ed.InsertText(editors.Position{NodeID: l.NodeID(), Offset: at}, word)
			return
		}
	}
	t.Fatalf("no %q in %q", old, ed.Source())
}

// A save changes what was edited and nothing else: the end of the file is what
// it was, by either way of saving.
func TestASaveKeepsTheEndOfTheFile(t *testing.T) {
	const fm = "---\ntitle: X\n---\n\n"
	for name, c := range map[string]struct{ path, was, want string }{
		"newline":            {"/a.md", "# T\n\nold text\n", "# T\n\nnew text\n"},
		"no newline":         {"/a.md", "# T\n\nold text", "# T\n\nnew text"},
		"several":            {"/a.md", "old text\n\n\n", "new text\n\n\n"},
		"front matter":       {"/a.md", fm + "old text\n", fm + "new text\n"},
		"front matter, none": {"/a.md", fm + "old text", fm + "new text"},
		"code block":         {"/a.md", "old\n\n```\nx\n```\n", "new\n\n```\nx\n```\n"},
		// glimmer writes a body with LF, and so is its end.
		"crlf":          {"/a.md", "old text\r\n", "new text\n"},
		"plain":         {"/a.txt", "old text\n", "new text\n"},
		"plain, none":   {"/a.txt", "old text", "new text"},
		"plain, crlf":   {"/a.txt", "old\r\ntext\r\n", "new\r\ntext\r\n"},
		"plain several": {"/a.txt", "old\n\n\n", "new\n\n\n"},
	} {
		for _, batch := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/batch=%v", name, batch), func(t *testing.T) {
				var backend files.FS
				mem := files.NewMemFS()
				backend = mem
				if batch {
					backend = wholeBatch{mem}
				}
				if err := mem.Seed(map[string]string{c.path: c.was}); err != nil {
					t.Fatal(err)
				}
				p, _ := pageOver(t, backend, Options{ConfigureMarkdown: withFrontMatter})
				p.OpenPath(c.path)
				if p.HasUnsavedChanges() {
					t.Error("unsaved as it opens")
				}
				replaceWord(t, p.EditorAt(c.path), "old", "new")
				p.SaveAll()
				if got := read(t, mem, c.path); got != c.want {
					t.Errorf("saved %q, want %q", got, c.want)
				}
				if p.HasUnsavedChanges() {
					t.Error("still unsaved")
				}
			})
		}
	}
}

// A page that had no text yet ends in one newline once it has.
func TestANewPageEndsInOneNewline(t *testing.T) {
	const fm = "---\ntitle: X\n---\n\n"
	for was, want := range map[string]string{"": "new ", "\n": "new ", fm: fm + "new "} {
		p, mem, _ := memPage(t, map[string]string{"/a.md": was}, Options{ConfigureMarkdown: withFrontMatter})
		openAndEdit(t, p, "/a.md")
		p.SaveAll()
		if got := read(t, mem, "/a.md"); strings.TrimRight(got, " \n") != strings.TrimRight(want, " ") || !strings.HasSuffix(got, "\n") || strings.HasSuffix(got, "\n\n") {
			t.Errorf("%q: saved %q", was, got)
		}
	}
	// A text file is typed as it is, newline and all, and an emptied page is empty.
	p, mem, _ := memPage(t, map[string]string{"/a.txt": "", "/b.md": "gone\n"}, Options{})
	openAndEdit(t, p, "/a.txt")
	p.OpenPath("/b.md")
	replaceWord(t, p.EditorAt("/b.md"), "gone", "")
	p.SaveAll()
	if a, b := read(t, mem, "/a.txt"), read(t, mem, "/b.md"); a != "new " || b != "" {
		t.Errorf("saved %q and %q", a, b)
	}
}

// An empty paragraph left at the end is no reason for more newlines.
func TestAnEmptyParagraphAtTheEndIsNotSaved(t *testing.T) {
	p, mem, _ := memPage(t, map[string]string{"/a.md": "text\n"}, Options{})
	p.OpenPath("/a.md")
	ed := p.EditorAt("/a.md")
	ed.SplitNode(editors.Position{NodeID: editors.FirstPosition(ed.Doc).NodeID, Offset: 4})
	p.SaveAll()
	if got := read(t, mem, "/a.md"); got != "text\n" || p.HasUnsavedChanges() {
		t.Errorf("saved %q, unsaved %v", got, p.HasUnsavedChanges())
	}
}

// Reading a file again that has not changed leaves the editor alone, and one
// that changed only in how it ends is saved with the end it has now.
func TestReloadOfTheSameTextDoesNothing(t *testing.T) {
	p, mem, _ := memPage(t, map[string]string{"/a.md": "some text\n"}, Options{})
	p.OpenPath("/a.md")
	ed := p.EditorAt("/a.md")
	doc := ed.Doc
	p.Reload("/a.md")
	if ed.Doc != doc {
		t.Error("the document was built again")
	}
	_ = mem.Seed(map[string]string{"/a.md": "some text"})
	p.Reload("/a.md")
	if ed.Doc != doc || ed.IsDirty() {
		t.Error("another end of the file reads as another text")
	}
	replaceWord(t, ed, "some", "other")
	p.SaveAll()
	if got := read(t, mem, "/a.md"); got != "other text" {
		t.Errorf("saved %q", got)
	}
	_ = mem.Seed(map[string]string{"/a.md": "third text\n"})
	p.Reload("/a.md")
	if ed.Source() != "third text" || ed.IsDirty() {
		t.Errorf("holds %q, unsaved %v", ed.Source(), ed.IsDirty())
	}
	replaceWord(t, ed, "third", "fourth")
	p.SaveAll()
	if got := read(t, mem, "/a.md"); got != "fourth text\n" {
		t.Errorf("saved %q", got)
	}
}

// stamped is one person's end of a fakeCollabRelay.
type stamped struct {
	*fakeCollabRelay
	who string
}

func (s stamped) Publish(_ context.Context, channel string, payload map[string]any) error {
	return s.publishAs(s.who, channel, payload)
}

// Execute says who the person is.
func (s stamped) Execute(context.Context, string, map[string]any) (json.RawMessage, error) {
	return json.Marshal(map[string]any{"viewer": map[string]any{"id": s.who}})
}

// Of people who edit one page together one saves: nobody else has unsaved text
// then, somebody who comes later joins them, and the next save keeps the end of
// the file too. The one who saved may have left by then.
func TestCoEditorsAgreeOnWhatIsSaved(t *testing.T) {
	mem := files.NewMemFS()
	_ = mem.Seed(map[string]string{"/a.md": "some text\n"})
	relay := &fakeCollabRelay{subs: map[string][]func(collab.Event){}}
	enter := func(who string) (*Page, *editors.Editor) {
		p := unmountAtEnd(t, New())
		p.Options.Author = func() string { return who }
		p.UseFS(mem, "/")
		p.UseCollab(stamped{relay, who}, stamped{relay, who})
		p.Wire(nil)
		t.Cleanup(p.CloseAllEditors)
		p.OpenPath("/a.md")
		return p, p.EditorAt("/a.md")
	}
	epoch := func(ed *editors.Editor) uint64 { return ed.OpLog.(*editors.MergeOpLog).Epoch() }
	a, edA := enter("uA")
	b, edB := enter("uB")
	all := []*Page{a, b}
	pumpEditors(t, "both to be there", all, func() bool { return a.CoEditors("/a.md") == 1 && b.CoEditors("/a.md") == 1 })
	typeInto(t, edA, "my ")
	pumpEditors(t, "the text to travel", all, func() bool { return edB.Source() == "my some text" })
	a.SaveAll()
	pumpEditors(t, "the save to be adopted", all, func() bool { return epoch(edB) == 1 })
	if edA.IsDirty() || edB.IsDirty() {
		t.Errorf("unsaved: %v and %v", edA.IsDirty(), edB.IsDirty())
	}

	c, edC := enter("uC")
	all = append(all, c)
	pumpEditors(t, "the third to be at the same save", all, func() bool { return epoch(edC) == 1 })
	if edC.IsDirty() {
		t.Error("unsaved for the one who came later")
	}
	typeInto(t, edC, "all ")
	pumpEditors(t, "the third's text to travel", all, func() bool { return edB.Source() == "all my some text" })
	b.SaveAll()
	pumpEditors(t, "the second save to be adopted", all, func() bool { return epoch(edA) == 2 && epoch(edC) == 2 })
	if got := read(t, mem, "/a.md"); got != "all my some text\n" {
		t.Errorf("saved %q", got)
	}
	for _, p := range all {
		if p.HasUnsavedChanges() {
			t.Error("somebody has unsaved text")
		}
	}
	// What anybody says of a save can be proved by reading the file.
	saved := map[string]bool{"": true}
	for _, src := range []string{"some text\n", "my some text\n", "all my some text\n"} {
		saved[fmt.Sprintf("%x", sha256.Sum256([]byte(src)))] = true
	}
	relay.mu.Lock()
	defer relay.mu.Unlock()
	for _, m := range relay.published {
		if h, ok := m["hash"].(string); ok && !saved[h] {
			t.Errorf("a message of kind %v has the hash of no saved file", m["kind"])
		}
	}
}
