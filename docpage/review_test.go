package docpage

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

// reviewFS is a backend that keeps reviews and answers when the test says so.
type reviewFS struct {
	files.FS
	loads  []func(ReviewState, error)
	saves  []reviewCall
	writes []writeCall
}

type reviewCall struct {
	path   string
	change ReviewChange
	done   func(ReviewState, error)
}

type writeCall struct {
	ops     []files.BatchOp
	reviews map[string]ReviewChange
	done    func(files.BatchResult, map[string]ReviewState, error)
}

func (f *reviewFS) HasReviews() bool { return true }
func (f *reviewFS) LoadReview(_ string, done func(ReviewState, error)) {
	f.loads = append(f.loads, done)
}
func (f *reviewFS) SaveReview(path string, c ReviewChange, done func(ReviewState, error)) {
	f.saves = append(f.saves, reviewCall{path, c, done})
}
func (f *reviewFS) WriteReviewed(ops []files.BatchOp, reviews map[string]ReviewChange, done func(files.BatchResult, map[string]ReviewState, error)) {
	f.writes = append(f.writes, writeCall{ops, reviews, done})
}

// bench is a page with one markdown tab over a reviewFS, and a clock that moves
// when it is told to.
type bench struct {
	*testing.T
	p     *Page
	fs    *reviewFS
	at    time.Time
	notes *[]notify.Note
}

func newBench(t *testing.T, text string, stored ReviewState) *bench {
	t.Helper()
	mem := files.NewMemFS()
	if err := mem.Seed(map[string]string{"/a.md": text, "/b.txt": "x"}); err != nil {
		t.Fatal(err)
	}
	b := &bench{T: t, fs: &reviewFS{FS: mem}, at: time.Unix(1_800_000_000, 0)}
	b.p, b.notes = pageOver(t, b.fs, Options{Author: func() string { return "ana" }})
	b.p.now = func() time.Time { return b.at }
	b.p.OpenPath("/a.md")
	if len(b.fs.loads) != 1 || b.p.EditorAt("/a.md") != nil {
		t.Fatalf("%d loads; the tab waits for the review", len(b.fs.loads))
	}
	b.fs.loads[0](stored, nil)
	b.frame()
	return b
}

func (b *bench) frame() {
	b.p.Update()
	for _, ed := range b.p.editorByPath {
		ed.Update()
	}
	if v := b.p.paneOf("/a.md"); v != nil {
		v.Update()
	}
}

// wait lets d pass.
func (b *bench) wait(d time.Duration) { b.at = b.at.Add(d); b.frame() }

func (b *bench) ed() *editors.Editor { b.Helper(); return b.p.EditorAt("/a.md") }

func (b *bench) margin(part string) core.Widget {
	return core.FindByID(b.p.paneOf("/a.md").Comments(), "editor-/a.md-comments."+part)
}

// comment writes one through the composer.
func (b *bench) comment(text string) {
	b.Helper()
	core.FindByID(b.p, "editor-/a.md-comments.composer-text").(*inputs.TextInput).SetText(text)
	core.FindByID(b.p, "editor-/a.md-comments.composer-submit").(*inputs.Button).TriggerClick()
}

// lastSave is the newest SaveReview, whose number is n.
func (b *bench) lastSave(n int) reviewCall {
	b.Helper()
	if len(b.fs.saves) != n {
		b.Fatalf("%d saves of the review, want %d", len(b.fs.saves), n)
	}
	return b.fs.saves[n-1]
}

func threads(ed *editors.Editor) string {
	var out []string
	for _, th := range ed.Comments.Threads() {
		s := th.Text
		for _, r := range th.Replies {
			s += "+" + r.Text
		}
		if !th.Open {
			s += "(closed)"
		}
		out = append(out, s)
	}
	return strings.Join(out, ",")
}

func thread(id, author, text string) editors.ReviewThread {
	return editors.ReviewThread{ID: id, Author: author, Text: text, Open: true, At: 1, Updated: 1, Anchor: editors.ReviewAnchor{Block: "doc"}}
}

func state(version string, list ...editors.ReviewThread) ReviewState {
	return ReviewState{Version: version, Review: editors.Review{Comments: list}}
}

// with is st after change: what a store that takes it answers.
func with(st ReviewState, c ReviewChange, version string) ReviewState {
	return ReviewState{Version: version, Review: editors.MergeReview(st.Review, c.Review)}
}

// Without a store a comment lives in its tab.
func TestReviewsDefaultIsTheTab(t *testing.T) {
	p, _, _ := memPage(t, map[string]string{"/a.md": "hello"}, Options{})
	p.OpenPath("/a.md")
	p.commentSrcs["editor-/a.md-comments"].Add(true, "one")
	if got := threads(p.EditorAt("/a.md")); got != "one" || len(p.reviews) != 0 || p.HasUnsavedChanges() {
		t.Errorf("threads = %q, reviews = %v", got, p.reviews)
	}
	if p.paneOf("/a.md").offered {
		t.Error("suggesting is offered where suggestions would be lost")
	}
	p.CloseAllEditors()
	p.OpenPath("/a.md")
	if got := threads(p.EditorAt("/a.md")); got != "" {
		t.Errorf("threads after reopening = %q, want none", got)
	}
}

// A comment is stored soon after it is written, by itself: the text is not
// unsaved for it, but the page is until the store has it.
func TestReviewCommentIsStored(t *testing.T) {
	b := newBench(t, "hello", state("v1", thread("c1", "ben", "stored")))
	if threads(b.ed()) != "stored" || b.margin("c1.comment-row") == nil {
		t.Fatalf("threads = %q", threads(b.ed()))
	}
	b.comment("mine")
	if len(b.fs.saves) != 0 || !b.p.HasUnsavedChanges() || b.ed().IsDirty() || len(b.p.DirtyEditorPaths()) != 0 {
		t.Fatalf("saves %d, unsaved %v, text dirty %v", len(b.fs.saves), b.p.HasUnsavedChanges(), b.ed().IsDirty())
	}
	b.wait(reviewPause)
	s := b.lastSave(1)
	if s.change.Base != "v1" || len(s.change.Review.Comments) != 1 || s.change.Review.Comments[0].Text != "mine" || len(s.change.Review.Removed) != 0 {
		t.Fatalf("sent %+v", s.change)
	}
	// Somebody else's thread comes with the answer.
	st := with(state("", thread("c1", "ben", "stored"), thread("c2", "cat", "theirs")), s.change, "v2")
	s.done(st, nil)
	b.frame()
	if got := threads(b.ed()); !strings.Contains(got, "theirs") || !strings.Contains(got, "mine") || b.p.HasUnsavedChanges() {
		t.Errorf("threads = %q, unsaved %v", got, b.p.HasUnsavedChanges())
	}
	// The echo of it asks for nothing more.
	b.p.RefreshReview("/a.md")
	b.frame()
	b.fs.loads[len(b.fs.loads)-1](st, nil)
	b.wait(time.Minute)
	if len(b.fs.saves) != 1 || len(b.fs.loads) != 2 {
		t.Errorf("%d saves and %d loads after the echo", len(b.fs.saves), len(b.fs.loads))
	}
}

// Typing the text alone stores no review.
func TestReviewNotStoredForTyping(t *testing.T) {
	b := newBench(t, "hello", state("v1", thread("c1", "ben", "stored")))
	typeInto(t, b.ed(), "new ")
	b.wait(time.Minute)
	if len(b.fs.saves) != 0 {
		t.Errorf("typing sent %+v", b.fs.saves[0].change)
	}
}

// What is changed while a call is out is neither lost nor sent twice, and a
// removal is listed.
func TestReviewChangesDuringASave(t *testing.T) {
	b := newBench(t, "hello", state("v1", thread("c1", "ana", "old")))
	b.comment("one")
	b.wait(reviewPause)
	first := b.lastSave(1)
	b.comment("two")
	b.p.commentSrcs["editor-/a.md-comments"].Remove("c1")
	b.wait(time.Minute)
	b.lastSave(1) // one at a time
	st := with(state("", thread("c1", "ana", "old"), thread("c9", "ben", "theirs")), first.change, "v2")
	first.done(st, nil)
	b.frame()
	if got := threads(b.ed()); strings.Contains(got, "old") || !strings.Contains(got, "theirs") || !strings.Contains(got, "one") || !strings.Contains(got, "two") {
		t.Fatalf("threads = %q", got)
	}
	b.wait(reviewPause)
	second := b.lastSave(2).change
	if _, gone := second.Review.Removed["c1"]; !gone || second.Base != "v2" || len(second.Review.Comments) != 1 || second.Review.Comments[0].Text != "two" {
		t.Errorf("then sent %+v", second)
	}
}

// Undo brings a rejected suggestion back even while the rejection is on its way
// to the store, and the store has it again after it.
func TestReviewUndoOfARejectionBeingStored(t *testing.T) {
	st := state("v1")
	st.Review.Suggestions = []editors.ReviewSuggestion{{ID: "s1", Kind: editors.ReviewInsert, Text: "really ", By: "ben", At: 1, Updated: 1, Anchor: editors.ReviewAnchor{Block: "hello", After: "hello"}}}
	b := newBench(t, "hello", st)
	shown := b.ed().Suggestions()
	if len(shown) != 1 {
		t.Fatalf("%d suggestions", len(shown))
	}
	b.ed().RejectSuggestion(shown[0].IDs...)
	b.wait(reviewPause)
	reject := b.lastSave(1)
	b.ed().Undo()
	st = with(st, reject.change, "v2")
	reject.done(st, nil)
	b.frame()
	if len(b.ed().Suggestions()) != 1 {
		t.Fatal("the answer took back the undo")
	}
	b.wait(reviewPause)
	if st = with(st, b.lastSave(2).change, "v3"); len(st.Review.Suggestions) != 1 {
		t.Fatalf("the store has %+v", st.Review)
	}
	b.fs.saves[1].done(st, nil)
	b.frame()
	if len(b.ed().Suggestions()) != 1 || b.p.HasUnsavedChanges() {
		t.Errorf("%d suggestions, unsaved %v", len(b.ed().Suggestions()), b.p.HasUnsavedChanges())
	}
}

// A call that fails is made again, later each time, and the person is told until
// it is done.
func TestReviewRetries(t *testing.T) {
	b := newBench(t, "hello", state("v1"))
	b.comment("one")
	b.wait(reviewPause)
	b.lastSave(1).done(ReviewState{}, errors.New("offline"))
	b.frame()
	if n, _ := noteOn(*b.notes, "review:/a.md"); n.Kind != notify.Error || !strings.Contains(n.Text, "offline") || !strings.Contains(n.Text, "still here") {
		t.Errorf("note = %+v", n)
	}
	if s := b.p.ReviewStatus(); s.Failed == nil || !slices.Equal(s.Paths, []string{"/a.md"}) {
		t.Errorf("status = %+v", s)
	}
	b.wait(reviewRetry)
	b.lastSave(2).done(ReviewState{}, errors.New("offline"))
	b.frame()
	b.wait(reviewRetry)
	b.lastSave(2)
	b.wait(reviewRetry)
	s := b.lastSave(3)
	if threads(b.ed()) != "one" {
		t.Fatal("the comment is gone")
	}
	s.done(with(state(""), s.change, "v2"), nil)
	b.frame()
	if n, _ := noteOn(*b.notes, "review:/a.md"); n.Text != "" || b.p.HasUnsavedChanges() {
		t.Errorf("note = %+v, unsaved %v", n, b.p.HasUnsavedChanges())
	}
}

// Refused: read again and try once more; refused again: what was written stays,
// the rest is undone and explained.
func TestReviewRefused(t *testing.T) {
	no := &fs.PathError{Op: "review", Path: "/a.md", Err: fs.ErrPermission}
	b := newBench(t, "hello", state("v1", thread("c1", "ben", "theirs")))
	b.p.commentSrcs["editor-/a.md-comments"].SetOpen("c1", false)
	b.comment("mine")
	b.wait(reviewPause)
	b.lastSave(1).done(ReviewState{}, no)
	b.frame()
	b.frame()
	b.fs.loads[1](state("v2", thread("c1", "ben", "theirs")), nil)
	b.frame()
	b.wait(reviewPause)
	b.lastSave(2).done(ReviewState{}, no)
	b.frame()
	b.frame()
	s := b.lastSave(3)
	if len(s.change.Review.Comments) != 1 || s.change.Review.Comments[0].Text != "mine" {
		t.Fatalf("sent %+v, want only what was written", s.change)
	}
	if got := threads(b.ed()); got != "theirs,mine" {
		t.Errorf("threads = %q, want theirs open again", got)
	}
	s.done(with(state("", thread("c1", "ben", "theirs")), s.change, "v3"), nil)
	b.frame()
	if n, _ := noteOn(*b.notes, "review-refused:/a.md"); !strings.Contains(n.Text, "refused") {
		t.Errorf("note = %+v, want the explanation to stay", n)
	}
}

// Accepting a suggestion goes with the text and never before it; when the text
// is stored and the review is not, the same change is sent until it is.
func TestReviewAcceptGoesWithTheText(t *testing.T) {
	stored := ReviewState{Version: "v1", Review: editors.Review{Suggestions: []editors.ReviewSuggestion{
		{ID: "s1", Kind: editors.ReviewInsert, Text: "brave ", By: "ben", At: 1, Updated: 1, Anchor: editors.ReviewAnchor{Before: "hello ", After: "world"}}}}}
	b := newBench(t, "hello world", stored)
	if len(b.ed().Suggestions()) != 1 {
		t.Fatal("the suggestion does not show")
	}
	b.p.commentSrcs["editor-/a.md-comments"].Settle("suggestion:s1", true)
	b.comment("done")
	b.wait(reviewPause)
	s := b.lastSave(1)
	if len(s.change.Review.Removed) != 0 || len(s.change.Review.Comments) != 1 {
		t.Fatalf("sent %+v before the text is saved", s.change)
	}
	st := with(stored, s.change, "v2")
	s.done(st, nil)
	b.frame()
	b.p.SaveAll()
	if len(b.fs.writes) != 1 {
		t.Fatalf("%d writes", len(b.fs.writes))
	}
	w := b.fs.writes[0]
	if _, gone := w.reviews["/a.md"].Review.Removed["s1"]; !gone || string(w.ops[0].Data) != "hello brave world" || w.reviews["/a.md"].Base != "v2" {
		t.Fatalf("saved %q with %+v", w.ops[0].Data, w.reviews)
	}
	w.done(files.BatchResult{}, nil, errors.New("details branch busy"))
	b.frame()
	if b.ed().IsDirty() || !b.p.HasUnsavedChanges() {
		t.Error("the text is saved and the review is not")
	}
	typeInto(t, b.ed(), "typed since ")
	b.wait(reviewRetry)
	s = b.lastSave(2)
	if _, gone := s.change.Review.Removed["s1"]; !gone {
		t.Fatalf("sent again %+v", s.change)
	}
	s.done(ReviewState{Version: "v3", Review: editors.Review{Comments: st.Review.Comments, Removed: map[string]int64{"s1": 5}}}, nil)
	b.frame()
	if len(b.p.unstored()) != 0 || !strings.HasPrefix(b.ed().Source(), "typed since hello brave") {
		t.Errorf("left %+v, text %q", b.p.ReviewStatus(), b.ed().Source())
	}
}

// Closing the tab sends what waits, and keeps trying after it is gone.
func TestReviewClose(t *testing.T) {
	b := newBench(t, "hello", state("v1"))
	b.comment("one")
	b.p.CloseAllEditors()
	b.lastSave(1).done(ReviewState{}, errors.New("offline"))
	b.frame()
	if !b.p.HasUnsavedChanges() {
		t.Fatal("a comment of a closed tab does not count")
	}
	b.wait(reviewRetry)
	s := b.lastSave(2)
	if s.path != "/a.md" || len(s.change.Review.Comments) != 1 {
		t.Fatalf("sent %+v", s)
	}
	s.done(with(state(""), s.change, "v2"), nil)
	b.frame()
	if b.p.HasUnsavedChanges() || len(b.p.finishing) != 0 {
		t.Error("it is still waiting")
	}
}

// A review that cannot be read does not keep the document closed, and is read
// again.
func TestReviewLoadFails(t *testing.T) {
	mem := files.NewMemFS()
	_ = mem.Seed(map[string]string{"/a.md": "hello"})
	b := &bench{T: t, fs: &reviewFS{FS: mem}, at: time.Unix(1_800_000_000, 0)}
	b.p, b.notes = pageOver(t, b.fs, Options{Author: func() string { return "ana" }})
	b.p.now = func() time.Time { return b.at }
	b.p.OpenPath("/a.md")
	b.fs.loads[0](ReviewState{}, errors.New("offline"))
	b.frame()
	if n, _ := noteOn(*b.notes, "review:/a.md"); b.ed() == nil || !strings.Contains(n.Text, "could not be read") {
		t.Fatalf("editor %v, note %+v", b.ed(), n)
	}
	b.comment("early")
	b.wait(reviewRetry)
	b.fs.loads[1](state("v1", thread("c1", "ben", "stored")), nil)
	b.frame()
	b.wait(reviewPause)
	if got := threads(b.ed()); got != "stored,early" {
		t.Errorf("threads = %q", got)
	}
	if s := b.lastSave(1); s.change.Base != "v1" || len(s.change.Review.Comments) != 1 {
		t.Errorf("sent %+v", s.change)
	}
}

// A reply typed to a thread that somebody removes meanwhile comes back to the
// composer.
func TestReviewLostReplyComesBack(t *testing.T) {
	b := newBench(t, "hello", state("v1", thread("c1", "ben", "theirs")))
	b.p.commentSrcs["editor-/a.md-comments"].Reply("c1", "my answer")
	b.p.RefreshReview("/a.md")
	b.frame()
	b.fs.loads[1](ReviewState{Version: "v2", Review: editors.Review{Removed: map[string]int64{"c1": 9}}}, nil)
	b.frame()
	if got := b.margin("composer-text").(*inputs.TextInput).Text(); got != "my answer" || threads(b.ed()) != "" {
		t.Errorf("composer = %q, threads = %q", got, threads(b.ed()))
	}
}

// Somebody who may only comment: the text is read only, the composer is there,
// and their suggestions bar is not.
func TestCommentingWithoutEditing(t *testing.T) {
	b := newBench(t, "hello", state("v1", thread("c1", "ben", "theirs"), thread("c2", "ana", "own")))
	b.p.SetEditable(false)
	b.frame()
	if b.margin("comment-composer").Base().OwnVisible() {
		t.Error("the composer shows to a reader")
	}
	b.p.SetCommenting(true)
	b.frame()
	if !b.margin("comment-composer").Base().OwnVisible() || b.ed().Editable() || b.p.paneOf("/a.md").offered {
		t.Error("commenting is not on by itself")
	}
	if b.margin("c1.row-reply") == nil || b.margin("c1.row-resolve") != nil || b.margin("c2.row-resolve") == nil {
		t.Error("they may answer everybody and close only their own")
	}
	b.comment("a reader's")
	b.wait(reviewPause)
	if s := b.lastSave(1); len(s.change.Review.Comments) != 1 || len(s.change.Review.Suggestions) != 0 {
		t.Errorf("sent %+v", s.change)
	}
}

// The bar steps through suggestions, settles them, and asks before all.
func TestSuggestionBar(t *testing.T) {
	b := newBench(t, "one two three", state("v1"))
	pane := b.p.paneOf("/a.md")
	part := func(id string) core.Widget { return core.FindByID(pane, "editor-/a.md-suggest"+id) }
	press := func(id string) { b.Helper(); part(id).(*inputs.Button).TriggerClick(); b.frame() }
	if !pane.offered || part("").Base().OwnVisible() || part("-note").Base().OwnVisible() {
		t.Fatal("nothing is suggested yet")
	}
	ed := b.ed()
	ed.SetSuggesting(true)
	leaf := editors.LeavesInOrder(ed.Doc)[0]
	ed.InsertText(editors.Position{NodeID: leaf.NodeID()}, "zero ")
	ed.InsertText(editors.LastPosition(ed.Doc), " four")
	b.frame()
	if !part("").Base().OwnVisible() || !part("-note").Base().OwnVisible() || part("-count").(*inputs.Label).Text != "2 suggestions" {
		t.Fatal("the bar does not show them")
	}
	if ed.IsDirty() || !b.p.HasUnsavedChanges() {
		t.Error("suggestions are unsaved, and the text is not")
	}
	press("-next")
	if !part("-accept").(*inputs.Button).IsEnabled() {
		t.Error("nothing to accept at the caret")
	}
	press("-accept")
	if ed.Source() != "zero one two three" || len(ed.Suggestions()) != 1 {
		t.Fatalf("text %q", ed.Source())
	}
	ed.Undo()
	b.frame()
	if len(ed.Suggestions()) != 2 || ed.IsDirty() {
		t.Error("one undo does not take the acceptance back")
	}
}
