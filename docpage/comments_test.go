package docpage

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// The comment margin is an inputs.Discussion over the editor's own comment
// store, offering Selection and Document modes; posting opens a thread and
// Jump (through the source) moves the caret and highlights.
func TestFiles_CommentMarginIsDiscussionOverTheStore(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	ed := editors.NewEditorFromSource("ed", "hello brave new world", editors.MarkdownFlavor{})
	defer ed.Close()
	f := &Page{}

	p := NewProseTabPane("editor-a.md")
	f.bindComments(p.Comments(), ed)
	w := core.Widget(p.Comments())
	d, ok := w.(*inputs.Discussion)
	if !ok {
		t.Fatalf("margin is %T, want *inputs.Discussion", w)
	}
	for _, mode := range []string{"selection", "document"} {
		if core.FindByID(d, "editor-a.md-comments.composer-mode-"+mode) == nil {
			t.Errorf("no %s mode in the composer", mode)
		}
	}

	leaf := editors.LeavesInOrder(ed.Doc)[0]
	ed.Selection = editors.Range{
		Anchor: editors.Position{NodeID: leaf.NodeID(), Offset: 6},
		Focus:  editors.Position{NodeID: leaf.NodeID(), Offset: 11},
	}
	core.FindByID(d, "editor-a.md-comments.composer-text").(*inputs.TextInput).SetText("nice word")
	core.FindByID(d, "editor-a.md-comments.composer-submit").(*inputs.Button).TriggerClick()
	threads := ed.Comments.Threads()
	if len(threads) != 1 || threads[0].Text != "nice word" || threads[0].Anchor.Target != "brave" {
		t.Fatalf("threads = %+v, want one on \"brave\"", threads)
	}

	src := f.commentSrcs["editor-a.md-comments"]
	if src == nil {
		t.Fatal("source not remembered for collab re-signing")
	}
	ed.Selection = editors.Range{}
	src.Jump(threads[0].ID)
	if ed.Selection.Anchor.Offset != 6 || ed.Selection.Focus.Offset != 11 {
		t.Errorf("Jump left selection %+v, want the thread range", ed.Selection)
	}
}
