package discussion

import (
	"slices"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func editorFixture(t *testing.T) (*editors.Editor, *EditorSource, *inputs.Discussion) {
	t.Helper()
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	ed := editors.NewEditorFromSource("ed", "hello brave new world", editors.MarkdownFlavor{})
	t.Cleanup(ed.Close)
	src := NewEditorSource(nil, ed)
	src.SetAuthor("ada")
	d := inputs.NewDiscussion("doc-comments")
	src.Bind(d)
	return ed, src, d
}

func selectRange(ed *editors.Editor, from, to int) {
	leaf := editors.LeavesInOrder(ed.Doc)[0]
	ed.Selection = editors.Range{
		Anchor: editors.Position{NodeID: leaf.NodeID(), Offset: from},
		Focus:  editors.Position{NodeID: leaf.NodeID(), Offset: to},
	}
}

func rowsOf(src *EditorSource) []inputs.Comment {
	var got []inputs.Comment
	src.Page("", 0, 100, func(p data.Page[inputs.Comment], _ error) { got = p.Items })
	return got
}

// submit types text into the composer and clicks its submit button.
func submit(t *testing.T, d *inputs.Discussion, text string) {
	t.Helper()
	core.FindByID(d, "doc-comments.composer-text").(*inputs.TextInput).SetText(text)
	core.FindByID(d, "doc-comments.composer-submit").(*inputs.Button).TriggerClick()
}

func TestEditorSource_ModesAreSelectionAndDocument(t *testing.T) {
	m := Modes()
	if len(m) != 2 || m[0].Key != ModeSelection || m[1].Key != ModeDocument {
		t.Errorf("modes = %+v, want Selection then Document", m)
	}
}

// A comment on the selection anchors to it and signs as the author.
func TestEditorSource_SelectionCommentAnchorsToRange(t *testing.T) {
	ed, src, d := editorFixture(t)
	selectRange(ed, 6, 11)
	submit(t, d, "nice word")
	threads := ed.Comments.Threads()
	if len(threads) != 1 || threads[0].Text != "nice word" || threads[0].Author != "ada" || threads[0].Anchor.Target != "brave" {
		t.Fatalf("threads = %+v, want one on \"brave\" by ada", threads)
	}
	rows := rowsOf(src)
	if len(rows) != 1 || rows[0].Anchor.Kind != inputs.AnchorQuote || rows[0].Anchor.Target != "brave" ||
		rows[0].Anchor.Status != inputs.AnchorAttached || !rows[0].Mine {
		t.Errorf("rows = %+v, want one attached quote, mine", rows)
	}
	if core.FindByID(d, "doc-comments.composer-text").(*inputs.TextInput).Text() != "" {
		t.Error("composer should clear after submit")
	}
}

// Somebody picked after an "@" is in a comment and in a reply with their id, so that a
// server can tell them. A name that is only typed is text.
func TestEditorSource_MentionsCarryTheID(t *testing.T) {
	ed, _, _ := editorFixture(t)
	src, d := NewEditorSource(nil, ed), inputs.NewDiscussion("doc-comments")
	src.Mentions = func(query string, deliver func([]inputs.MentionCandidate)) {
		if query == "al" {
			deliver([]inputs.MentionCandidate{{ID: "u-1", Name: "Alex Chen"}})
		}
	}
	src.Bind(d)
	pick := func() {
		in := core.FindByID(d, "doc-comments.composer-text").(*inputs.TextInput)
		in.SetText("Ask @al")
		in.OnKeyDown(&core.KeyEvent{Key: core.KeyEnter})
		if in.Text() != "Ask @Alex Chen " {
			t.Fatalf("composer %q", in.Text())
		}
		core.FindByID(d, "doc-comments.composer-submit").(*inputs.Button).TriggerClick()
	}
	selectRange(ed, 6, 11)
	pick()
	if got := ed.Comments.Threads(); len(got) != 1 || got[0].Text != "Ask [@Alex Chen](user:u-1)" {
		t.Fatalf("threads = %+v", got)
	}
	submit(t, d, "Not @Alex Chen")
	var said []string
	for _, th := range ed.Comments.Threads() {
		said = append(said, th.Text)
	}
	if want := []string{"Ask [@Alex Chen](user:u-1)", "Not @Alex Chen"}; !slices.Equal(said, want) {
		t.Errorf("said %q, want %q", said, want)
	}
}

// Replies are children of their thread's root; Resolve and Reopen flip the
// thread and leave the highlight layer.
func TestEditorSource_ReplyAndResolve(t *testing.T) {
	ed, src, _ := editorFixture(t)
	selectRange(ed, 0, 5)
	id := src.Add(false, "first")
	src.Reply(id, "agreed")
	th := ed.Comments.Get(id)
	if len(th.Replies) != 1 || th.Replies[0].Text != "agreed" || th.Replies[0].Author != "ada" {
		t.Fatalf("replies = %+v", th.Replies)
	}
	rows := rowsOf(src)
	if len(rows) != 2 || rows[1].ParentID != id || rows[0].ReplyCount != 1 {
		t.Fatalf("rows = %+v, want root then its reply", rows)
	}
	src.Reply(rows[1].ID, "and again") // replying to a reply lands on the thread
	if len(th.Replies) != 2 {
		t.Errorf("reply to a reply left %d replies, want 2", len(th.Replies))
	}

	src.SetOpen(id, false)
	if th.Open || rowsOf(src)[0].Resolution.State != inputs.Resolved {
		t.Error("thread should be resolved")
	}
	if len(ed.Comments.Highlights(ed.Doc)) != 0 {
		t.Error("a resolved thread leaves the highlight layer")
	}
	src.SetOpen(id, true)
	if !th.Open {
		t.Error("thread should reopen")
	}
}

// Jump moves the caret to the thread's range.
func TestEditorSource_JumpMovesCaretToRange(t *testing.T) {
	ed, src, _ := editorFixture(t)
	selectRange(ed, 6, 11)
	id := src.Add(false, "jump target")
	ed.Selection = editors.Range{}
	src.Jump(id)
	if ed.Selection.Anchor.Offset != 6 || ed.Selection.Focus.Offset != 11 {
		t.Errorf("selection = %+v, want the thread range", ed.Selection)
	}
}

// A document thread has no range; an anchor that no longer resolves shows
// orphaned and cannot jump.
func TestEditorSource_DocumentAndOrphanedThreads(t *testing.T) {
	ed, src, _ := editorFixture(t)
	ed.Comments.Add(editors.AnchorForBlock("missing"), "bob", "lost")
	doc := src.Add(true, "whole doc note")
	byID := map[string]inputs.Comment{}
	for _, c := range rowsOf(src) {
		byID[c.Body] = c
	}
	if c := byID["whole doc note"]; c.ID != doc || c.Anchor.Kind != inputs.AnchorDocument || c.Anchor.Status != inputs.AnchorAttached {
		t.Errorf("document thread = %+v", c)
	}
	if c := byID["lost"]; c.Anchor.Status != inputs.AnchorOrphaned || c.Mine {
		t.Errorf("orphaned thread = %+v, want orphaned and not mine", c)
	}
}

// An editor change republishes so statuses stay honest.
func TestEditorSource_EditorChangeReloads(t *testing.T) {
	ed, src, _ := editorFixture(t)
	n := 0
	src.Changes().Subscribe(func(data.Change[inputs.Comment]) { n++ })
	ed.InsertText(editors.Position{NodeID: editors.LeavesInOrder(ed.Doc)[0].NodeID(), Offset: 0}, "x")
	if n == 0 {
		t.Error("editor change published no reload")
	}
}

// OnThreadsChanged runs for what is done to the threads, and for nothing else.
func TestEditorSource_OnThreadsChanged(t *testing.T) {
	ed, src, _ := editorFixture(t)
	n := 0
	src.OnThreadsChanged = func() { n++ }
	ed.InsertText(editors.FirstPosition(ed.Doc), "typed ")
	src.SetStore(editors.NewCommentStore())
	src.Reload()
	if n != 0 {
		t.Fatalf("ran %d times with no thread touched", n)
	}
	id := src.Add(true, "one")
	src.Reply(id, "two")
	src.SetOpen(id, false)
	src.Reply(id, " ") // nothing to say, nothing changed
	if n != 3 {
		t.Errorf("ran %d times for an add, a reply and a resolve; want 3", n)
	}
}

func TestEditorSource_ReadOnly(t *testing.T) {
	ed, src, _ := editorFixture(t)
	id := src.Add(true, "one")
	src.SetRole(RoleRead)
	src.Reply(id, "two")
	src.SetOpen(id, false)
	if got := src.Add(true, "three"); got != "" {
		t.Errorf("Add returned %q while read-only", got)
	}
	th := ed.Comments.Threads()
	if len(th) != 1 || len(th[0].Replies) != 0 || !th[0].Open {
		t.Errorf("threads = %+v, want the first one untouched", th[0])
	}
	src.SetRole(RoleEdit)
	src.Reply(id, "two")
	if len(th[0].Replies) != 1 {
		t.Error("commenting did not come back")
	}
}

// Somebody who may comment changes and removes their own posts, and nobody
// else's.
func TestEditorSource_CommentRole(t *testing.T) {
	ed, src, _ := editorFixture(t)
	theirs := ed.Comments.Add(editors.AnchorForDoc(ed.Doc), "bob", "bob's").ID
	src.SetRole(RoleComment)
	mine := src.Add(true, "ada's")
	src.Reply(theirs, "an answer")
	src.SetOpen(theirs, false)
	src.Edit(theirs, "changed")
	src.Remove(theirs)
	if th := ed.Comments.Get(theirs); th == nil || !th.Open || th.Text != "bob's" || len(th.Replies) != 1 {
		t.Errorf("bob's thread = %+v", th)
	}
	reply := rowsOf(src)[1]
	src.Edit(reply.ID, "another answer")
	src.Edit(mine, "ada's own")
	if ed.Comments.Get(mine).Text != "ada's own" || ed.Comments.Get(theirs).Replies[0].Text != "another answer" {
		t.Error("their own posts did not change")
	}
	src.Remove(reply.ID)
	src.Remove(mine)
	if ed.Comments.Get(mine) != nil || len(ed.Comments.Get(theirs).Replies) != 0 {
		t.Error("their own posts are still there")
	}
}

// Suggestions are rows that can be settled, listed before the threads, and the
// filter tells the two apart.
func TestEditorSource_Suggestions(t *testing.T) {
	ed, src, d := editorFixture(t)
	src.Add(true, "a comment")
	ed.Author, ed.Suggesting = "bob", true
	selectRange(ed, 6, 11)
	ed.ReplaceRange(ed.Selection, "bold")
	rows := rowsOf(src)
	if len(rows) != 2 || rows[0].Proposal == nil || rows[0].Proposal.Summary != "Replace “brave” with “bold”" || rows[0].Author.Name != "bob" || rows[0].At.IsZero() {
		t.Fatalf("rows = %+v", rows)
	}
	if !d.HasFilters() {
		t.Error("no filter to tell them apart")
	}
	src.SetFilter(FilterComments)
	if got := rowsOf(src); len(got) != 1 || got[0].Proposal != nil {
		t.Errorf("filtered = %+v", got)
	}
	src.SetFilter("")
	src.SetRole(RoleComment)
	src.Settle(rows[0].ID, true)
	if !rowsOf(src)[0].Proposal.Undecidable || len(ed.Suggestions()) != 1 {
		t.Error("somebody who may only comment settles suggestions")
	}
	src.SetRole(RoleEdit)
	core.FindByID(d, "doc-comments."+rows[0].ID+".row-proposal-accept").(*inputs.Button).TriggerClick()
	if ed.Source() != "hello bold new world" || len(rowsOf(src)) != 1 {
		t.Errorf("text %q, rows %+v", ed.Source(), rowsOf(src))
	}
}

// Text that cannot be taken is back in the box.
func TestEditorSource_RefusedTextComesBack(t *testing.T) {
	_, src, d := editorFixture(t)
	why := ""
	src.OnRefused = func(s string) { why = s }
	src.SetRole(RoleRead)
	submit(t, d, "precious")
	if got := core.FindByID(d, "doc-comments.composer-text").(*inputs.TextInput).Text(); got != "precious" || why == "" {
		t.Errorf("composer = %q, reason %q", got, why)
	}
}
