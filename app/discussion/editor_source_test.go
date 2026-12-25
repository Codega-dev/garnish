package discussion

import (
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
	src.SetReadOnly(true)
	src.Reply(id, "two")
	src.SetOpen(id, false)
	if got := src.Add(true, "three"); got != "" {
		t.Errorf("Add returned %q while read-only", got)
	}
	th := ed.Comments.Threads()
	if len(th) != 1 || len(th[0].Replies) != 0 || !th[0].Open {
		t.Errorf("threads = %+v, want the first one untouched", th[0])
	}
	src.SetReadOnly(false)
	src.Reply(id, "two")
	if len(th[0].Replies) != 1 {
		t.Error("commenting did not come back")
	}
}
