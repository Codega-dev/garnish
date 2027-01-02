package wikipage

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/collab"
	"example.com/garnish/app/discussion"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// peer is a second person's page over the same fake, driven without a window.
type peer struct {
	*testing.T
	p *Page
}

// join opens the wiki as another person of r's server.
func join(r *rig, id, name string, relay collab.Relay) *peer {
	r.Helper()
	r.srv.With(func() { r.srv.Users["tok-"+id] = id })
	q := &peer{r.T, New(Options{})}
	q.p.Wire(Binding{Endpoint: r.srv.Endpoint(), Token: "tok-" + id, Viewer: Viewer{ID: id, Name: name}, Relay: relay})
	r.Cleanup(func() { q.p.docs.CloseAllEditors(); core.FireUnmount(q.p) })
	return q
}

func (q *peer) frame() {
	q.p.Measure(render.Constraints{MaxW: 1280, MaxH: 820})
	q.p.Layout(render.Rect{W: 1280, H: 820})
	var update func(core.Widget)
	update = func(w core.Widget) {
		w.Update()
		for _, c := range slices.Clone(w.Children()) {
			if c.Base().IsVisible() {
				update(c)
			}
		}
	}
	update(q.p)
}

func (r *rig) both(q *peer, what string, cond func() bool) {
	r.Helper()
	r.until(what, func() bool { q.frame(); return cond() })
}

// on brings both people to a page of the draft.
func (r *rig) on(q *peer, page string) {
	r.Helper()
	r.draft("d1")
	r.page(page)
	r.both(q, "the second person's rights", func() bool { return q.p.accessIn && q.p.draftsIn })
	q.p.OpenDraft("d1")
	r.both(q, "their draft", func() bool { return q.p.ref == "d1" && q.p.active != "" })
	q.p.openPath(page, "")
	r.both(q, "their page", func() bool { return q.p.active == page })
}

func edOf(p *Page) *editors.Editor { return p.docs.EditorAt(p.active) }

func margin(p *Page, part string) core.Widget {
	return core.FindByID(p, "editor-"+p.active+"-comments."+part)
}

// write submits text in the composer, about the selection.
func write(p *Page, text string) {
	margin(p, "composer-text").(*inputs.TextInput).SetText(text)
	margin(p, "composer-submit").(*inputs.Button).TriggerClick()
}

// follow clicks a link.
func follow(w core.Widget) {
	b := w.Bounds()
	ev := &core.MouseEvent{Pos: render.Point{X: b.X + 1, Y: b.Y + 1}, Button: core.MouseButtonLeft}
	w.Base().OnClick(ev)
}

// at is the place off runes into text, which may run over several leaves of a
// block.
func at(t *testing.T, ed *editors.Editor, text string, off int) editors.Position {
	t.Helper()
	for _, b := range ed.Doc.Children() {
		all := ""
		leaves := editors.LeavesInOrder(b)
		for _, l := range leaves {
			all += l.Text()
		}
		i := strings.Index(all, text)
		if i < 0 {
			continue
		}
		left := len([]rune(all[:i])) + off
		for n, l := range leaves {
			if left < l.RuneCount() || left == l.RuneCount() && (off > 0 || n == len(leaves)-1) {
				return editors.Position{NodeID: l.NodeID(), Offset: left}
			}
			left -= l.RuneCount()
		}
	}
	t.Fatalf("no %q on the page, which says %q", text, ed.Source())
	return editors.Position{}
}

func over(t *testing.T, ed *editors.Editor, text string) editors.Range {
	t.Helper()
	return editors.Range{Anchor: at(t, ed, text, 0), Focus: at(t, ed, text, len([]rune(text)))}
}

func said(ed *editors.Editor) string {
	var out []string
	for _, th := range ed.Comments.Threads() {
		s := th.Author + ":" + th.Text
		for _, rp := range th.Replies {
			s += "+" + rp.Author + ":" + rp.Text
		}
		if !th.Open {
			s += " closed"
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

func suggestedOn(ed *editors.Editor) string {
	var out []string
	for _, s := range ed.Suggestions() {
		out = append(out, s.By+" +"+s.Insert+" -"+s.Delete)
	}
	return strings.Join(out, "; ")
}

// The comments of a page offer the wiki's people for an "@", as those of a draft do.
func TestACommentOnThePageMentionsSomebody(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.People = []map[string]string{{"id": "u2", "name": "Ann Lee"}, {"id": "u3", "name": "Anton Berg"}}
	}})
	r.draft("d1")
	r.page("/guides/setup.md")
	in := margin(r.p, "composer-text").(*inputs.TextInput)
	r.ed().Selection = over(t, r.ed(), "this")
	write(r.p, "First.") // which opens the margin
	r.quiet(100 * time.Millisecond)
	r.ed().Selection = over(t, r.ed(), "this")
	r.tap(in.ID())
	r.keys("@an")
	r.until("both people", func() bool { return len(r.dropped()) == 2 })
	r.keys("n")
	r.until("only Ann", func() bool { who := r.dropped(); return len(who) == 1 && who[0] == "Ann Lee" })
	r.key(core.KeyEnter)
	r.keys("is it?")
	if in.Text() != "@Ann Lee is it?" {
		t.Fatalf("the composer has %q", in.Text())
	}
	margin(r.p, "composer-submit").(*inputs.Button).TriggerClick()
	if got := said(r.ed()); !strings.Contains(got, ":[@Ann Lee](user:u2) is it?") {
		t.Errorf("comments %q", got)
	}
}

// Two people on one page without co-editing: a comment, an answer and a
// suggestion reach the other's open editor while they are typing in it, and cost
// them nothing.
func TestCommentsReachAnOpenPage(t *testing.T) {
	r := open(t, setup{})
	ben := join(r, "u2", "Ben", nil)
	r.on(ben, "/about.md")
	theirs := edOf(ben.p)

	r.ed().Selection = over(t, r.ed(), "Who")
	write(r.p, "Who is this?")
	r.both(ben, "the comment on the other page", func() bool { return said(theirs) == "u1:Who is this?" })
	id := theirs.Comments.Threads()[0].ID
	if rng, st := theirs.Comments.Resolve(theirs.Comments.Get(id), theirs.Doc); st != editors.AnchorAttached || rng.Focus.Offset-rng.Anchor.Offset != 3 {
		t.Errorf("it is not on the word: %v %v", rng, st)
	}

	// Ben opens a reply, and types in the text.
	follow(margin(ben.p, id+".row-reply"))
	box := margin(ben.p, id+".inline-text").(*inputs.TextInput)
	box.SetText("half an ans")
	theirs.Selection = editors.Range{Anchor: at(t, theirs, "are", 3), Focus: at(t, theirs, "are", 3)}
	theirs.InsertText(theirs.Selection.Focus, " today")

	mine := r.ed()
	mine.SetSuggesting(true)
	mine.InsertText(at(t, mine, "we", 0), "it is ")
	r.both(ben, "the suggestion on the other page", func() bool { return suggestedOn(theirs) == "u1 +it is  -" })
	if !strings.Contains(theirs.Source(), "Who we are today.") || !theirs.IsDirty() {
		t.Errorf("Ben's text is %q", theirs.Source())
	}
	if p := theirs.Selection.Focus; editors.FindNode(theirs.Doc, p.NodeID) == nil || p.Offset == 0 {
		t.Errorf("Ben's caret is at %v", p)
	}
	if got := margin(ben.p, id+".inline-text"); got != core.Widget(box) || box.Text() != "half an ans" {
		t.Error("Ben's reply box is gone")
	}
	theirs.Undo()
	if theirs.IsDirty() || suggestedOn(theirs) != "u1 +it is  -" {
		t.Errorf("undo left %q with %q", theirs.Source(), suggestedOn(theirs))
	}

	box.SetText("an answer")
	margin(ben.p, id+".inline-submit").(*inputs.Button).TriggerClick()
	r.both(ben, "the answer", func() bool { return said(mine) == "u1:Who is this?+u2:an answer" })
	r.both(ben, "everything stored", func() bool { return !r.p.HasUnsavedChanges() && !ben.p.HasUnsavedChanges() })

	// Nobody saved a page for it, and nobody goes on sending.
	if n := len(r.srv.Requests("save_many")); n != 0 {
		t.Errorf("%d page saves for comments", n)
	}
	r.quietBoth(ben, 1200*time.Millisecond)
	writes := len(r.srv.Requests("review.write"))
	reads := len(r.srv.Requests("review.read"))
	r.quietBoth(ben, 1500*time.Millisecond)
	if w, rd := len(r.srv.Requests("review.write")), len(r.srv.Requests("review.read")); w != writes || rd != reads || writes != 3 {
		t.Errorf("%d writes, then %d; %d reads, then %d", writes, w, reads, rd)
	}
}

func (r *rig) quietBoth(q *peer, d time.Duration) {
	end := time.Now().Add(d)
	r.both(q, "a while", func() bool { return time.Now().After(end) })
}

// Two people who edit together: a suggestion is there once on both sides however
// it arrives, also for one who comes later, and accepting it saves the text and
// the review as one.
func TestSuggestionsWhileCoEditing(t *testing.T) {
	relay := memRelay{mu: &sync.Mutex{}, subs: map[string][]func(collab.Event){}, who: "u1"}
	r := open(t, setup{bind: func(b *Binding) { b.Relay = relay }})
	r.draft("d1")
	r.page("/about.md")
	mine := r.ed()
	mine.SetSuggesting(true)
	mine.InsertText(at(t, mine, "we", 0), "it is ")
	r.until("the suggestion to be stored", func() bool { return len(r.srv.Review("d1", "about.md").Suggestions) == 1 && !r.p.HasUnsavedChanges() })

	other := relay
	other.who = "u2"
	ben := join(r, "u2", "Ben", other)
	r.on(ben, "/about.md")
	theirs := edOf(ben.p)
	r.quietBoth(ben, 500*time.Millisecond)
	for who, ed := range map[string]*editors.Editor{"Ada": r.ed(), "Ben": theirs} {
		if got := suggestedOn(ed); got != "u1 +it is  -" {
			t.Fatalf("%s sees %q", who, got)
		}
	}
	mine = r.ed()
	mine.SetSuggesting(true)
	mine.DeleteRange(over(t, mine, "are"))
	r.both(ben, "the second to travel", func() bool { return suggestedOn(theirs) == "u1 +it is  -; u1 + -are" })
	r.both(ben, "it to be stored", func() bool { return len(r.srv.Review("d1", "about.md").Suggestions) == 2 })
	r.quietBoth(ben, time.Second)
	if a, b := suggestedOn(r.ed()), suggestedOn(theirs); a != b || a != "u1 +it is  -; u1 + -are" {
		t.Fatalf("after storing Ada sees %q and Ben %q", a, b)
	}

	// Ben accepts the first and saves.
	theirs.AcceptSuggestion(theirs.Suggestions()[0].IDs...)
	r.both(ben, "the text to travel", func() bool { return strings.Contains(r.ed().Source(), "Who it is we are.") })
	r.quietBoth(ben, time.Second)
	if got := r.srv.Review("d1", "about.md"); len(got.Suggestions) != 2 {
		t.Fatal("the accepted suggestion is gone from the store before the text is saved")
	}
	ben.p.SaveAll()
	r.both(ben, "the save", func() bool { return !ben.p.HasUnsavedChanges() && !r.p.HasUnsavedChanges() })
	saves := r.srv.Requests("save_many")
	if len(saves) != 1 {
		t.Fatalf("%d saves", len(saves))
	}
	f := saves[0].Body["files"].([]any)[0].(map[string]any)
	removed, _ := f["review"].(map[string]any)["removed"].(map[string]any)
	if !strings.Contains(f["source"].(string), "Who it is we are.") || len(removed) != 1 || f["review_version"] == "" {
		t.Errorf("sent %v", f)
	}
	stored := r.srv.Review("d1", "about.md")
	if len(stored.Suggestions) != 1 || stored.Suggestions[0].Kind != editors.ReviewDelete || len(stored.Removed) != 1 {
		t.Errorf("stored %+v", stored)
	}
	r.quietBoth(ben, 1200*time.Millisecond)
	if a, b := suggestedOn(r.ed()), suggestedOn(theirs); a != "u1 + -are" || b != a {
		t.Errorf("left are %q and %q", a, b)
	}
	if n := r.notice(); n != "" {
		t.Errorf("Ada hears %q", n)
	}
}

// Rejecting changes no text, so it is stored by itself.
func TestRejectingNeedsNoSave(t *testing.T) {
	r := open(t, setup{srv: suggestOnAbout})
	r.draft("d1")
	r.page("/about.md")
	row := "suggestion:s1.row-proposal-reject"
	margin(r.p, row).(*inputs.Button).TriggerClick()
	r.until("the store to know", func() bool { return len(r.srv.Review("d1", "about.md").Suggestions) == 0 })
	if len(r.srv.Requests("save_many")) != 0 || r.ed().IsDirty() {
		t.Error("the page was saved for it")
	}
	if got := r.srv.Review("d1", "about.md"); len(got.Removed) != 1 {
		t.Errorf("stored %+v", got)
	}
	r.ed().Undo()
	r.until("the one that undo brought back", func() bool { return len(r.srv.Review("d1", "about.md").Suggestions) == 1 })
	if got := suggestedOn(r.ed()); got != "u2 +really  -" {
		t.Errorf("the page shows %q", got)
	}
}

// suggestOnAbout gives the draft's About page a suggestion and a comment by
// somebody else.
func suggestOnAbout(s *wikifake.Server) {
	s.Quiet = true
	s.With(func() {}) // the lock is free while a test sets up
	s.PutReview("d1", "about.md", "u2", editors.Review{
		Suggestions: []editors.ReviewSuggestion{{ID: "s1", Kind: editors.ReviewInsert, Text: "really ", By: "u2", Anchor: editors.ReviewAnchor{Before: "Who we ", After: "are."}}},
		Comments:    []editors.ReviewThread{{ID: "c1", Text: "Say more", Open: true, Anchor: editors.ReviewAnchor{Before: "Who ", Quote: "we", After: " are."}}}})
	s.Quiet = false
}

// The page is saved and its review is not: it is kept, said, and sent until it is
// stored.
func TestReviewErrorThenRecovery(t *testing.T) {
	r := open(t, setup{srv: suggestOnAbout})
	r.draft("d1")
	r.page("/about.md")
	r.srv.With(func() { r.srv.ReviewDown = "details branch is busy" })
	margin(r.p, "suggestion:s1.row-proposal-accept").(*inputs.Button).TriggerClick()
	write(r.p, "Typed meanwhile")
	r.p.SaveAll()
	r.until("the page to be saved", func() bool { s, _ := r.srv.Page("d1", "about.md"); return strings.Contains(s, "Who we really are.") })
	r.until("the word about it", func() bool {
		return strings.Contains(r.text("wiki-status"), "Comments not stored yet") && strings.Contains(r.note("review:/about.md").Text, "details branch is busy")
	})
	if r.ed().IsDirty() || !r.p.HasUnsavedChanges() || !strings.Contains(said(r.ed()), "Typed meanwhile") {
		t.Errorf("text unsaved %v, page unsaved %v, comments %q", r.ed().IsDirty(), r.p.HasUnsavedChanges(), said(r.ed()))
	}
	r.srv.With(func() { r.srv.ReviewDown = "" })
	r.until("the review to follow", func() bool { return !r.p.HasUnsavedChanges() })
	got := r.srv.Review("d1", "about.md")
	if len(got.Suggestions) != 0 || len(got.Comments) != 2 {
		t.Errorf("stored %+v", got)
	}
	if strings.Contains(r.text("wiki-status"), "Comments") {
		t.Errorf("the bar still says %q", r.text("wiki-status"))
	}
}

// A reader in a draft comments and closes their own, on a text they cannot
// change; on the published pages there is no margin.
func TestReaderComments(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Access = map[string]any{"read": true, "edit": false, "publish": false}
		suggestOnAbout(s)
	}})
	r.until("the rights and drafts", func() bool { return r.p.accessIn && r.p.draftsIn })
	r.page("/about.md")
	r.frame()
	if m := margin(r.p, "comment-composer"); m != nil && r.visible(m.ID()) {
		t.Error("published pages offer comments")
	}
	contains(t, "status", r.text("wiki-status"), "Open a draft to comment")
	r.draft("d1")
	r.page("/about.md")
	r.frame()
	contains(t, "status", r.text("wiki-status"), "You can comment")
	if r.ed().Editable() || !r.visible(margin(r.p, "comment-composer").ID()) {
		t.Fatal("a reader edits, or cannot comment")
	}
	// Without a toolbar the button for the margin is in the bar.
	r.press("wiki-show-comments")
	r.frame()
	if r.visible(margin(r.p, "comment-composer").ID()) {
		t.Error("a reader cannot put the comments away")
	}
	r.press("wiki-show-comments")
	r.frame()
	if margin(r.p, "suggestion:s1.row-proposal") == nil || margin(r.p, "suggestion:s1.row-proposal-accept") != nil || margin(r.p, "c1.row-resolve") != nil {
		t.Error("a reader sees suggestions and settles none, and closes nobody else's comment")
	}
	r.ed().Selection = over(t, r.ed(), "Who")
	write(r.p, "A question")
	r.until("the comment to be stored", func() bool { return len(r.srv.Review("d1", "about.md").Comments) == 2 && !r.p.HasUnsavedChanges() })
	id := ""
	for _, th := range r.ed().Comments.Threads() {
		if th.Author == "u1" {
			id = th.ID
		}
	}
	follow(margin(r.p, id+".row-resolve"))
	r.until("it to be closed", func() bool {
		return slices.ContainsFunc(r.srv.Review("d1", "about.md").Comments, func(c editors.ReviewThread) bool { return c.ID == id && !c.Open })
	})
	if n := len(r.srv.Requests("review.write")) + len(r.srv.Requests("save_many")); n != 0 {
		t.Errorf("a reader called an editor's handler %d times", n)
	}
	if len(r.srv.Requests("review.comment")) < 2 {
		t.Error("nothing went through wiki.review.comment")
	}
}

// A comment whose text is gone shows its quote and why, and can be closed or
// removed; a suggestion whose text is gone can only be rejected.
func TestOrphans(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		suggestOnAbout(s)
		s.With(func() { s.Pages["d1"]["about.md"] = doc("About us", "Entirely rewritten.") })
	}})
	r.draft("d1")
	r.page("/about.md")
	quote, _ := margin(r.p, "c1.row-quote").(*inputs.Label)
	why, _ := margin(r.p, "c1.row-orphaned").(*inputs.Label)
	if quote == nil || why == nil || !strings.Contains(quote.Text, "we") || margin(r.p, "c1.row-jump") != nil || margin(r.p, "c1.row-resolve") == nil {
		t.Fatal("the comment does not say what became of it")
	}
	if margin(r.p, "suggestion:s1.row-proposal-unplaced") == nil || margin(r.p, "suggestion:s1.row-proposal-accept") != nil {
		t.Error("the suggestion does not say what became of it")
	}
	margin(r.p, "suggestion:s1.row-proposal-reject").(*inputs.Button).TriggerClick()
	r.p.docs.EditorAt("/about.md")
	r.source().Remove("c1")
	r.until("both to be gone", func() bool {
		got := r.srv.Review("d1", "about.md")
		return len(got.Comments)+len(got.Suggestions) == 0 && len(got.Removed) == 2
	})
}

func (r *rig) source() *discussion.EditorSource { return r.p.docs.CommentSource(r.p.active) }

// A page that moves takes its comments along, and when the server could not move
// them with the page they follow.
func TestAMovedPageKeepsItsComments(t *testing.T) {
	for _, down := range []string{"", "details branch is busy"} {
		r := open(t, setup{srv: suggestOnAbout})
		r.draft("d1")
		r.page("/guides/tools.md")
		r.srv.PutReview("d1", "guides/tools.md", "u2", editors.Review{Comments: []editors.ReviewThread{{ID: "c7", Text: "Which tools?", Open: true, Anchor: editors.ReviewAnchor{Block: "doc"}}}})
		r.until("the comment", func() bool { return said(r.ed()) == "u2:Which tools?" })
		r.srv.With(func() { r.srv.ReviewDown = down })
		_ = r.p.renameEntry(files.FileEntry{Path: "/guides/tools.md", Name: "tools.md"}, "kit")
		r.showing("/guides/kit.md")
		if down != "" {
			r.until("the word about it", func() bool { return strings.Contains(r.note("wiki-review:/guides/kit.md").Text, down) })
			if !r.p.HasUnsavedChanges() {
				t.Error("comments on their way do not count as unsaved")
			}
			r.srv.With(func() { r.srv.ReviewDown = "" })
		}
		r.until("the comment on the moved page", func() bool { return said(r.ed()) == "u2:Which tools?" && !r.p.HasUnsavedChanges() })
	}
}

// A publish refused for suggestions leads to the first of them.
func TestUnresolvedPublishLeadsToTheSuggestion(t *testing.T) {
	r := open(t, setup{srv: suggestOnAbout})
	r.draft("d1")
	r.page("/guides/setup.md")
	r.p.sendPublish("d1", wikifs.PublishOptions{}) // suggested after the dialog looked
	r.showing("/about.md")
	r.until("the notice", func() bool { return r.notice() != "" })
	contains(t, "notice", r.notice(), "suggested edits")
	if got := r.rows("wiki-notice-list"); len(got) != 1 || !strings.Contains(got[0], "About us: suggested edits") {
		t.Errorf("rows %q", got)
	}
	if s, ok := r.ed().SuggestionAt(r.ed().Selection.Focus); !ok || s.Insert != "really " {
		t.Error("the caret is not at the suggestion")
	}
}

// Comments that cannot be stored hold the page back until the person decides.
func TestLeavingWithUnstoredComments(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	r.srv.With(func() { r.srv.ReviewDown = "no" })
	write(r.p, "Precious")
	r.p.OpenDraft("")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	contains(t, "question", r.text("wiki-ask-body"), "About us", "no")
	r.srv.With(func() { r.srv.ReviewDown = "" })
	r.press("wiki-ask-ok")
	r.until("the published pages", func() bool { return r.p.ref == "" })
	if got := r.srv.Review("d1", "about.md"); len(got.Comments) != 1 {
		t.Errorf("stored %+v", got)
	}
}

// A comment that is still being written is not lost without a question either, in a draft that
// is gone as in any other.
func TestLeavingAHalfWrittenComment(t *testing.T) {
	r := open(t, setup{srv: twoDrafts})
	r.draft("d1")
	r.page("/about.md")
	box := func() *inputs.TextInput { return margin(r.p, "composer-text").(*inputs.TextInput) }
	box().SetText("Half a")
	r.p.OpenDraft("d2")
	if !r.isOpen("wiki-ask-dialog") || r.p.ref != "d1" {
		t.Fatalf("asked %v, in draft %q", r.isOpen("wiki-ask-dialog"), r.p.ref)
	}
	contains(t, "question", r.text("wiki-ask-body"), "About us")
	r.press("wiki-ask-cancel")
	if r.p.ref != "d1" || box().Text() != "Half a" {
		t.Errorf("stayed in %q with %q", r.p.ref, box().Text())
	}
	r.p.afterSaving(func() {}, nil) // nothing closes
	if r.isOpen("wiki-ask-dialog") {
		t.Error("asked though the page stays")
	}
	r.loses("d1")
	r.action("Go to the published pages")
	r.press("wiki-ask-ok")
	r.until("the published pages", func() bool { return r.p.ref == "" && r.p.active != "" })
}

// The subscription is refused, or stays silent: the page says that it does not
// hear of changes, and finds them when it opens and saves pages.
func TestWithoutLiveUpdates(t *testing.T) {
	for name, set := range map[string]func(*wikifake.Server){
		"no connection": func(s *wikifake.Server) { s.Subs.Drop(true) },
		"refused":       func(s *wikifake.Server) { s.Subs.Deny("not authorized to subscribe channel:wiki.changed") },
		"silent":        func(s *wikifake.Server) { s.Quiet = true },
	} {
		t.Run(name, func(t *testing.T) {
			r := open(t, setup{srv: set})
			r.draft("d1")
			r.page("/guides/setup.md")
			r.page("/about.md")
			if name == "silent" {
				write(r.p, "Anybody there?") // its own event does not come either
			}
			r.until("the bar to say so", func() bool { return strings.Contains(r.text("wiki-status"), "Live updates are off") })
			change := func(page, text string) {
				r.srv.With(func() { r.srv.Pages["d1"][page] = doc("Page", text) })
				r.srv.PutReview("d1", page, "u2", editors.Review{Comments: []editors.ReviewThread{{ID: "c-" + page, Text: "On " + text, Open: true, Anchor: editors.ReviewAnchor{Block: "doc"}}}})
			}
			change("guides/setup.md", "Changed unseen.")
			r.page("/guides/setup.md")
			r.until("the change, on coming back to the page", func() bool {
				return strings.Contains(r.ed().Source(), "Changed unseen.") && strings.Contains(said(r.ed()), "On Changed unseen.")
			})
			change("about.md", "Changed too.")
			r.typeText("Mine. ")
			r.p.SaveAll()
			r.until("the change, after a save", func() bool {
				return strings.Contains(r.p.docs.EditorAt("/about.md").Source(), "Changed too.")
			})
			if n := r.notice(); n != "" {
				t.Errorf("notice %q", n)
			}
			if name == "refused" && r.srv.Subs.Opened() != 1 {
				t.Errorf("asked %d times after a refusal", r.srv.Subs.Opened())
			}
		})
	}
}

// The bar says how many suggestions are left as the margins count them, a
// replacement once, as soon as every page that has any is open.
func TestTheBarCountsSuggestions(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.PutReview("d1", "about.md", "u2", editors.Review{Suggestions: []editors.ReviewSuggestion{
			{ID: "s1", Kind: editors.ReviewDelete, By: "u2", Anchor: editors.ReviewAnchor{Before: "Who ", Quote: "we", After: " are."}},
			{ID: "s2", Kind: editors.ReviewInsert, Text: "they", By: "u2", Anchor: editors.ReviewAnchor{Before: "Who we", After: " are."}}}})
		s.PutReview("d1", "guides/tools.md", "u2", editors.Review{Suggestions: []editors.ReviewSuggestion{
			{ID: "s3", Kind: editors.ReviewInsert, Text: "First ", By: "u2", Anchor: editors.ReviewAnchor{After: "See the"}}}})
	}})
	r.draft("d1")
	says := func(want string) {
		t.Helper()
		r.until(want, func() bool { return strings.HasSuffix(r.text("wiki-status"), " · "+want) })
	}
	says("Suggestions to settle")
	r.page("/about.md")
	says("Suggestions to settle")
	r.page("/guides/tools.md")
	says("2 suggestions to settle")
	margin(r.p, "suggestion:s3.row-proposal-reject").(*inputs.Button).TriggerClick()
	says("1 suggestion to settle")
	// Accepted, the text has it and the store does not know yet.
	r.page("/about.md")
	margin(r.p, "suggestion:s1.row-proposal-accept").(*inputs.Button).TriggerClick()
	r.p.SaveAll()
	r.until("none to be left", func() bool { return r.text("wiki-status") == "No errors" })
}

// signed are the names beside the comments and suggestions in the margin of the page
// in front, sorted, each once.
func signed(p *Page) []string {
	var out []string
	var walk func(core.Widget)
	walk = func(w core.Widget) {
		if l, ok := w.(*inputs.Label); ok && strings.HasSuffix(l.ID(), ".row-author") {
			out = append(out, l.Text)
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(core.FindByID(p, "editor-"+p.active+"-comments"))
	slices.Sort(out)
	return slices.Compact(out)
}

// The wiki's roles let nobody read accounts: the names of others come with the
// review, and a person's own is theirs to ask for.
func TestNames(t *testing.T) {
	const me, bea, nameless, gone = "6f1c2a34-0000-4000-8000-0000000000aa", "6f1c2a34-0000-4000-8000-0000000000bb",
		"6f1c2a34-0000-4000-8000-0000000000cc", "6f1c2a34-0000-4000-8000-0000000000dd"
	const page = "about.md"
	comment := func(id string) editors.Review {
		return editors.Review{Comments: []editors.ReviewThread{{ID: id, Open: true, Text: "Hm", Anchor: editors.ReviewAnchor{Block: "doc"}}}}
	}
	r := open(t, setup{bind: func(b *Binding) { b.Viewer = Viewer{ID: me} }, srv: func(s *wikifake.Server) {
		s.Users = map[string]string{wikifake.Token: me}
		s.Names = map[string]string{me: "Ada Moss", bea: "Bea Lund", nameless: ""}
	}})
	if got := r.p.personName(me); got != "You" {
		t.Errorf("before the answer: %q", got)
	}
	r.until("my name", func() bool { return r.p.personName(me) == "Ada Moss" })
	r.srv.PutReview("d1", page, bea, comment("c1"))
	r.draft("d1")
	r.page("/" + page)
	names := func(want ...string) {
		t.Helper()
		slices.Sort(want)
		r.until("the names "+strings.Join(want, ", "), func() bool { return slices.Equal(signed(r.p), want) })
	}
	names("Bea Lund")
	// Somebody new comes with an event, and with the answer to one's own comment.
	r.srv.PutReview("d1", page, nameless, comment("c2"))
	names("Bea Lund", noName)
	r.srv.PutReview("d1", page, gone, comment("c3"))
	names("Bea Lund", noName, nobodyKnown)
	r.srv.With(func() { r.srv.Names[bea] = "Bea Lund-Moss" })
	write(r.p, "Mine")
	names("Ada Moss", "Bea Lund-Moss", noName, nobodyKnown)
	if got := r.srv.Requests("query"); len(got) != 1 || !strings.Contains(got[0].Body["query"].(string), "viewer") {
		t.Errorf("asked %v, and only who I am is mine to ask", got)
	}
}

// A plugin from before it named people: everybody else is Somebody.
func TestNamesFromAnOlderPlugin(t *testing.T) {
	const bea = "6f1c2a34-0000-4000-8000-0000000000bb"
	r := open(t, setup{srv: func(s *wikifake.Server) { s.NoNames, s.Names = true, map[string]string{bea: "Bea Lund"} }})
	r.srv.PutReview("d1", "about.md", bea, editors.Review{Comments: []editors.ReviewThread{{ID: "c1", Open: true, Text: "Hm", Anchor: editors.ReviewAnchor{Block: "doc"}}}})
	r.draft("d1")
	r.page("/about.md")
	r.until("the comment", func() bool { return slices.Equal(signed(r.p), []string{nobodyKnown}) })
}
