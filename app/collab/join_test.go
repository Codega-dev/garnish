package collab

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"

	"github.com/ricochet2200/glimmer/editors"
)

// newcomer opens src on the relay's channel as who.
func newcomer(t *testing.T, relay Relay, src, who string) (*editors.Editor, *Session) {
	t.Helper()
	ed := editors.NewEditorFromSource(who, src, editors.MarkdownFlavor{})
	log := editors.NewMergeOpLog(ed.Doc)
	ed.OpLog = log
	fl := editors.MarkdownFlavor{}
	s := New(Config{DocID: "n.md", Editor: ed, Log: log, Relay: relay, PeerID: who, Flavor: fl, ResolveEmbed: fl.EmbedFactory,
		AllowUnstampedPeers: true, ReadSaved: func(done func([]byte, error)) { done([]byte(src), nil) }})
	s.Start(context.Background())
	t.Cleanup(func() { s.Close(); ed.Close() })
	return ed, s
}

func shape(ed *editors.Editor) string {
	var b strings.Builder
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		kind, _ := l.Attr(editors.SuggestAttr).(string)
		b.WriteString(l.NodeID() + kind + ":" + l.Text() + "|")
	}
	return b.String()
}

// Somebody opens a page on which another person has split a paragraph and made a
// suggestion. They see each once, and what either types lands where they typed.
func TestLateJoinerTakesTheTree(t *testing.T) {
	const src = "one two\n\nthree four"
	for _, who := range []struct{ first, second string }{{"uA", "uB"}, {"uB", "uA"}} {
		relay := newFakeRelay("")
		a, _ := newcomer(t, relay, src, who.first)
		a.Suggesting = true
		two := editors.LeavesInOrder(a.Doc)[1]
		a.InsertText(editors.Position{NodeID: two.NodeID(), Offset: 1}, "new ")
		a.Suggesting = false
		leaves := editors.LeavesInOrder(a.Doc)
		a.SplitNode(editors.Position{NodeID: leaves[len(leaves)-1].NodeID(), Offset: 1})

		b, _ := newcomer(t, relay, src, who.second)
		until(t, "the newcomer to have the same tree", func() bool { return shape(a) == shape(b) }, a, b)
		if got := suggestionMarks(b); len(got) != 1 || got[0].text != "new " {
			t.Fatalf("the newcomer sees %+v", got)
		}
		leaves = editors.LeavesInOrder(b.Doc)
		b.InsertText(editors.Position{NodeID: leaves[len(leaves)-1].NodeID()}, "and ")
		until(t, "the newcomer's text to arrive", func() bool { return strings.Contains(serialize(a), "and four") }, a, b)
		insertAt(t, a, 0, "zero ")
		if got := settle(t, a, b); got != "zero one two\n\nthree \n\nand four" {
			t.Fatalf("both hold %q", got)
		}
		if shape(a) != shape(b) {
			t.Fatalf("the trees differ:\n%s\n%s", shape(a), shape(b))
		}
	}
}

// Somebody who opened another saved text is not given this one's.
func TestLateJoinerOnAnotherTextKeepsIt(t *testing.T) {
	relay := newFakeRelay("")
	a, _ := newcomer(t, relay, "old text", "uA")
	insertAt(t, a, 0, "my ")
	b, sb := newcomer(t, relay, "new text", "uB")
	until(t, "the newcomer to have heard of the other", func() bool { return len(sb.Peers()) == 1 }, a, b)
	testwait.StaysDo(t, 1200*time.Millisecond, "", func() { a.Update(); b.Update() }, func() bool { return true })
	if got := serialize(b); !strings.Contains(got, "new text") {
		t.Errorf("the newcomer holds %q", got)
	}
}
