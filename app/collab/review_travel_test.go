package collab

import (
	"strings"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/editors"
)

// suggestionMark is one marked run, as a peer sees it.
type suggestionMark struct {
	text, kind, by string
	at             any
}

// suggestionMarks lists the marked runs that hold text: accepting a deletion
// leaves its emptied run behind.
func suggestionMarks(ed *editors.Editor) []suggestionMark {
	var out []suggestionMark
	for _, leaf := range editors.LeavesInOrder(ed.Doc) {
		kind, _ := leaf.Attr(editors.SuggestAttr).(string)
		if kind == "" || leaf.Text() == "" {
			continue
		}
		by, _ := leaf.Attr(editors.SuggestByAttr).(string)
		out = append(out, suggestionMark{leaf.Text(), kind, by, leaf.Attr(editors.SuggestAtAttr)})
	}
	return out
}

func until(t *testing.T, what string, cond func() bool, eds ...*editors.Editor) {
	t.Helper()
	testwait.UntilDo(t, 10*time.Second, what, func() {
		for _, ed := range eds {
			ed.Update()
		}
	}, cond)
}

// Suggestion marks travel between peers as they are made: the mark is an
// attribute of the text run, and a run travels whole. A peer sees who suggested
// what without reloading, and sees it settled when it is accepted.
func TestSuggestionMarksTravelBetweenPeers(t *testing.T) {
	edA, _, edB, _ := pair(t, newFakeRelay(""), "hello world")
	edA.Suggesting = true
	insertAt(t, edA, 5, " brave")
	// The text comes first, then the mark, part by part.
	reach := func(n int) func() bool {
		return func() bool {
			marks := suggestionMarks(edB)
			return len(marks) == n && marks[n-1].by != "" && marks[n-1].at != nil
		}
	}
	until(t, "the suggested insertion to reach B", reach(1), edA, edB)
	got := suggestionMarks(edB)[0]
	if got.text != " brave" || got.kind != editors.SuggestIns || got.by != "uA" {
		t.Errorf("B sees %+v, want uA's insertion of \" brave\"", got)
	}
	if got.at == nil {
		t.Error("B does not know when it was suggested")
	}

	// A suggested deletion keeps the text on both sides, marked.
	leaves := editors.LeavesInOrder(edA.Doc)
	last := leaves[len(leaves)-1]
	edA.DeleteRange(editors.Range{
		Anchor: editors.Position{NodeID: last.NodeID(), Offset: 1},
		Focus:  editors.Position{NodeID: last.NodeID(), Offset: last.RuneCount()},
	})
	until(t, "the suggested deletion to reach B", reach(2), edA, edB)
	if got := suggestionMarks(edB)[1]; got.text != "world" || got.kind != editors.SuggestDel || got.by != "uA" {
		t.Errorf("B sees %+v, want uA's deletion of \"world\"", got)
	}

	// B settles both, and A sees that.
	leaves = editors.LeavesInOrder(edB.Doc)
	last = leaves[len(leaves)-1]
	edB.AcceptSuggestions(editors.Range{
		Anchor: editors.Position{NodeID: leaves[0].NodeID()},
		Focus:  editors.Position{NodeID: last.NodeID(), Offset: last.RuneCount()},
	})
	until(t, "the accepted suggestions to settle on A", func() bool { return len(suggestionMarks(edA)) == 0 }, edA, edB)
	if a := settle(t, edA, edB); strings.TrimSpace(a) != "hello brave" {
		t.Errorf("both hold %q after accepting, want \"hello brave\"", a)
	}
}

// Marks are not in the markdown text, so a peer who opens the saved file does
// not get them, and one who reloads it loses them.
func TestSuggestionMarksAreNotInTheSavedText(t *testing.T) {
	ed := editors.NewEditorFromSource("a", "hello", editors.MarkdownFlavor{})
	defer ed.Close()
	ed.Suggesting = true
	insertAt(t, ed, 5, " brave")
	if len(suggestionMarks(ed)) != 1 {
		t.Fatal("nothing was suggested; the check would prove nothing")
	}
	ed.Reload(ed.Source())
	if got := suggestionMarks(ed); len(got) != 0 {
		t.Errorf("marks after a reload = %+v", got)
	}
}

// Comments do not travel: a thread changes the comment store, not the
// document, and only document operations are published.
func TestCommentsDoNotTravelBetweenPeers(t *testing.T) {
	relay := newFakeRelay("")
	edA, _, edB, _ := pair(t, relay, "hello world")
	settle(t, edA, edB)
	edA.Comments = editors.NewCommentStore()
	edB.Comments = editors.NewCommentStore()
	th := edA.Comments.Add(editors.AnchorForDoc(edA.Doc), "uA", "a remark")
	edA.Comments.Reply(th.ID, "uA", "more", 0)
	edA.Comments.SetOpen(th.ID, false)
	// An edit made afterwards does arrive, so B has had everything A sent.
	insertAt(t, edA, 0, "X")
	until(t, "the edit after the comment to reach B", func() bool { return serialize(edB) == "Xhello world" }, edA, edB)
	if got := edB.Comments.Threads(); len(got) != 0 {
		t.Errorf("B has %d threads; comments travel now, so correct docs/kb/pages/docpage.md", len(got))
	}
}

// The channel is the document id's own unless the host names one.
func TestSessionChannel(t *testing.T) {
	if got := New(Config{DocID: "a.md"}).Channel(); got != ChannelName("doc.a.md") {
		t.Errorf("default channel = %q", got)
	}
	s := New(Config{DocID: "a.md", Channel: "draft7.a.md"})
	if s.Channel() != ChannelName("draft7.a.md") || s.DocID() != "a.md" {
		t.Errorf("channel = %q, doc = %q", s.Channel(), s.DocID())
	}
}
