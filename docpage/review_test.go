package docpage

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
)

// textCodec stands in for glimmer's review API: the state is the thread texts.
type textCodec struct{ applied int }

func (c *textCodec) extract(ed *editors.Editor) ([]byte, error) {
	texts := []string{}
	for _, th := range ed.Comments.Threads() {
		texts = append(texts, th.Text)
	}
	return json.Marshal(texts)
}

func (c *textCodec) apply(ed *editors.Editor, state []byte) error {
	var texts []string
	if err := json.Unmarshal(state, &texts); err != nil {
		return err
	}
	c.applied++
	ed.Comments = editors.NewCommentStore()
	for _, s := range texts {
		ed.Comments.Add(editors.AnchorForDoc(ed.Doc), "x", s)
	}
	return nil
}

type reviewSave struct {
	path, base, state string
	done              func([]byte, string, error)
}

// fakeReviews records the calls and answers when the test says so.
type fakeReviews struct {
	loads []func([]byte, string, error)
	saves []reviewSave
}

func (f *fakeReviews) Load(_ string, done func([]byte, string, error)) {
	f.loads = append(f.loads, done)
}
func (f *fakeReviews) Save(path, base string, state []byte, done func([]byte, string, error)) {
	f.saves = append(f.saves, reviewSave{path, base, string(state), done})
}

// reviewPage is a page with one markdown tab open over a fake store.
func reviewPage(t *testing.T) (*Page, *fakeReviews, *editors.Editor, *[]notify.Note) {
	t.Helper()
	store := &fakeReviews{}
	mem := files.NewMemFS()
	if err := mem.Seed(map[string]string{"/a.md": "hello", "/b.txt": "x"}); err != nil {
		t.Fatal(err)
	}
	p, notes := pageOver(t, mem, Options{Reviews: store})
	p.codec = &textCodec{}
	p.OpenPath("/a.md")
	return p, store, p.EditorAt("/a.md"), notes
}

func threadTexts(ed *editors.Editor) string {
	var out []string
	for _, th := range ed.Comments.Threads() {
		out = append(out, th.Text)
	}
	return strings.Join(out, ",")
}

func comment(p *Page, text string) { p.commentSrcs["editor-/a.md-comments"].Add(true, text) }

// Default: no store, and a comment lives in its tab.
func TestReviewsDefaultIsTheTab(t *testing.T) {
	p, _, notes := memPage(t, map[string]string{"/a.md": "hello"}, Options{})
	p.OpenPath("/a.md")
	comment(p, "one")
	if got := threadTexts(p.EditorAt("/a.md")); got != "one" || len(p.reviews) != 0 {
		t.Errorf("threads = %q, reviews = %v", got, p.reviews)
	}
	p.CloseAllEditors()
	p.OpenPath("/a.md")
	if got := threadTexts(p.EditorAt("/a.md")); got != "" {
		t.Errorf("threads after reopening = %q, want none", got)
	}
	if n, ok := noteOn(*notes, "review:/a.md"); ok {
		t.Errorf("note = %+v", n)
	}
}

func TestReviewsLoadThenSave(t *testing.T) {
	p, store, ed, _ := reviewPage(t)
	p.OpenPath("/b.txt") // no margin, no call
	if len(store.loads) != 1 || len(store.saves) != 0 {
		t.Fatalf("%d loads, %d saves after opening; want 1 and 0", len(store.loads), len(store.saves))
	}
	store.loads[0]([]byte(`["stored"]`), "v1", nil)
	if threadTexts(ed) != "" {
		t.Error("the answer was used off the UI goroutine")
	}
	ed.Update()
	if threadTexts(ed) != "stored" {
		t.Fatalf("threads = %q, want the stored one", threadTexts(ed))
	}
	// The margin shows them.
	if id := ed.Comments.Threads()[0].ID; core.FindByID(p, "editor-/a.md-comments."+id+".comment-row") == nil {
		p.OpenPath("/a.md")
		p.Update()
		if core.FindByID(p, "editor-/a.md-comments."+id+".comment-row") == nil {
			t.Error("the margin does not show the loaded thread")
		}
	}

	comment(p, "mine")
	if len(store.saves) != 1 {
		t.Fatalf("%d saves after a new thread, want 1", len(store.saves))
	}
	s := store.saves[0]
	if s.path != "/a.md" || s.base != "v1" || s.state != `["stored","mine"]` {
		t.Errorf("save = %+v", s)
	}
	// The store merged in another person's thread.
	s.done([]byte(`["stored","theirs","mine"]`), "v2", nil)
	ed.Update()
	if threadTexts(ed) != "stored,theirs,mine" {
		t.Errorf("threads = %q, want the merge", threadTexts(ed))
	}

	// Saving the file saves the review state as well, from the new version.
	typeInto(t, ed, "new ")
	ed.OnSave(ed.Path, ed.Source())
	if len(store.saves) != 2 || store.saves[1].base != "v2" {
		t.Errorf("saves = %+v, want a second one based on v2", store.saves)
	}
}

// Editing the text alone is no reason to save comments.
func TestReviewsNotSavedForTyping(t *testing.T) {
	p, store, ed, _ := reviewPage(t)
	store.loads[0](nil, "", nil)
	ed.Update()
	typeInto(t, ed, "new ")
	p.Update()
	if len(store.saves) != 0 {
		t.Errorf("typing sent %d saves", len(store.saves))
	}
}

// A thread added while a save is out waits for it, and keeps the old base: the
// editor never showed what the store merged in, so a newer base would make
// those threads look deleted.
func TestReviewsChangeDuringASave(t *testing.T) {
	p, store, ed, _ := reviewPage(t)
	store.loads[0](nil, "v1", nil)
	ed.Update()
	comment(p, "one")
	comment(p, "two")
	if len(store.saves) != 1 {
		t.Fatalf("%d saves out at once, want 1", len(store.saves))
	}
	store.saves[0].done([]byte(`["theirs","one"]`), "v2", nil)
	ed.Update()
	if threadTexts(ed) != "one,two" {
		t.Errorf("threads = %q; the answer dropped the newer thread", threadTexts(ed))
	}
	if len(store.saves) != 2 || store.saves[1].base != "v1" || store.saves[1].state != `["one","two"]` {
		t.Fatalf("saves = %+v, want the newer state on the old base", store.saves)
	}
	store.saves[1].done([]byte(`["theirs","one","two"]`), "v3", nil)
	ed.Update()
	if threadTexts(ed) != "theirs,one,two" || p.reviews["/a.md"].version != "v3" {
		t.Errorf("threads = %q at %q", threadTexts(ed), p.reviews["/a.md"].version)
	}
}

// A thread added before the load answers is saved with no base version, and
// the merge brings the stored threads in.
func TestReviewsChangeDuringTheLoad(t *testing.T) {
	p, store, ed, _ := reviewPage(t)
	comment(p, "early")
	if len(store.saves) != 0 {
		t.Fatal("saved before the load came back")
	}
	store.loads[0]([]byte(`["stored"]`), "v1", nil)
	ed.Update()
	if len(store.saves) != 1 || store.saves[0].base != "" || store.saves[0].state != `["early"]` {
		t.Fatalf("saves = %+v, want the early thread with no base", store.saves)
	}
	store.saves[0].done([]byte(`["stored","early"]`), "v2", nil)
	ed.Update()
	if threadTexts(ed) != "stored,early" {
		t.Errorf("threads = %q", threadTexts(ed))
	}
}

func TestReviewsErrorsAreShownAndRetried(t *testing.T) {
	p, store, ed, notes := reviewPage(t)
	store.loads[0](nil, "v1", nil)
	ed.Update()
	comment(p, "one")
	store.saves[0].done(nil, "", errors.New("offline"))
	ed.Update()
	if n, _ := noteOn(*notes, "review:/a.md"); n.Kind != notify.Error || !strings.Contains(n.Text, "offline") {
		t.Errorf("note = %+v, want the failure", n)
	}
	comment(p, "two")
	if len(store.saves) != 2 || store.saves[1].base != "v1" || store.saves[1].state != `["one","two"]` {
		t.Fatalf("saves = %+v, want everything sent again", store.saves)
	}
	store.saves[1].done([]byte(`["one","two"]`), "v2", nil)
	ed.Update()
	if n, _ := noteOn(*notes, "review:/a.md"); n.Text != "" {
		t.Errorf("note = %+v, want it cleared", n)
	}
}

// Closing the tab sends a change that was waiting, and a late answer for the
// closed tab does nothing.
func TestReviewsClose(t *testing.T) {
	p, store, ed, _ := reviewPage(t)
	store.loads[0](nil, "v1", nil)
	ed.Update()
	comment(p, "one")
	comment(p, "two")
	p.CloseAllEditors()
	if len(store.saves) != 2 || store.saves[1].state != `["one","two"]` || store.saves[1].base != "v1" {
		t.Fatalf("saves = %+v, want the waiting change sent on close", store.saves)
	}
	store.saves[0].done([]byte(`["theirs"]`), "v2", nil)
	ed.Update()
	if threadTexts(ed) != "one,two" || len(p.reviews) != 0 {
		t.Error("an answer reached a closed tab")
	}
}

// Images that arrive after the open reload the document; the review state
// survives it.
func TestReviewsSurviveTheImageReload(t *testing.T) {
	store := &fakeReviews{}
	f := &fetchFS{MemFS: files.NewMemFS(), blobs: map[string][]byte{"x.png": tinyPNG(t)}}
	if err := f.Seed(map[string]string{"/a.md": "hi ![x](x.png)"}); err != nil {
		t.Fatal(err)
	}
	p, _ := pageOver(t, f, Options{Reviews: store})
	codec := &textCodec{}
	p.codec = codec
	p.OpenPath("/a.md")
	ed := p.EditorAt("/a.md")
	store.loads[0]([]byte(`["stored"]`), "v1", nil)
	ed.Update()
	before := ed.Doc
	f.deliver()
	ed.Update()
	if ed.Doc == before {
		t.Fatal("the images did not reload the document; the check would prove nothing")
	}
	if codec.applied != 2 || threadTexts(ed) != "stored" || p.reviews["/a.md"].version != "v1" {
		t.Errorf("applied %d times, threads %q at %q", codec.applied, threadTexts(ed), p.reviews["/a.md"].version)
	}
}

// Until glimmer has a review API the page says that comments are not stored,
// and never calls Save, which could overwrite what is there.
func TestReviewsWithoutACodecNeverSave(t *testing.T) {
	store := &fakeReviews{}
	p, _, notes := memPage(t, map[string]string{"/a.md": "hello"}, Options{Reviews: store})
	p.OpenPath("/a.md")
	ed := p.EditorAt("/a.md")
	store.loads[0]([]byte(`{"any":"thing"}`), "v1", nil)
	ed.Update()
	if n, _ := noteOn(*notes, "review:/a.md"); n.Kind != notify.Error || !strings.Contains(n.Text, "not shown") {
		t.Errorf("note = %+v, want that the stored comments are not shown", n)
	}
	comment(p, "one")
	if len(store.saves) != 0 {
		t.Error("saved without being able to read the state")
	}
	if n, _ := noteOn(*notes, "review:/a.md"); n.Kind != notify.Error || !strings.Contains(n.Text, "not saved") {
		t.Errorf("note = %+v, want that the comment is not saved", n)
	}
}
