package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

// TestWikiDialogRoot_SideBySide pins the dialog-root template: the list
// tree beside its viewer, in order under the stable dialog id.
func TestWikiDialogRoot_SideBySide(t *testing.T) {
	root := NewWikiDialogRoot("wiki-drafts-root")
	if root.ID() != "wiki-drafts-root" {
		t.Errorf("root id = %q, want the stable dialog id", root.ID())
	}
	kids := root.Children()
	if len(kids) != 2 {
		t.Fatalf("dialog children = %d, want list + viewer", len(kids))
	}
	if kids[0] != core.Widget(root.Tree) || kids[1] != core.Widget(root.View) {
		t.Error("dialog children out of order")
	}
	if root.Tree == nil || root.Tree.ID() != "wiki-drafts-root-tree" {
		t.Errorf("list id = %q, want wiki-drafts-root-tree", idOf(root.Tree))
	}
	if root.View == nil || root.View.ID() != "wiki-drafts-root-view" {
		t.Errorf("viewer id = %q, want wiki-drafts-root-view", idOf(root.View))
	}
	if root.Tree != nil && (!root.Tree.SuppressHeader || !root.Tree.HideRoot) {
		t.Error("list must suppress the header and hide the root")
	}
}

// TestWikiDialogRoot_HistoryIDs pins the second dialog's ids: each root
// derives its slots from its own id, so the two dialogs never share one.
func TestWikiDialogRoot_HistoryIDs(t *testing.T) {
	root := NewWikiDialogRoot("wiki-history-root")
	if root.Tree == nil || root.Tree.ID() != "wiki-history-root-tree" {
		t.Errorf("list id = %q, want wiki-history-root-tree", idOf(root.Tree))
	}
	if root.View == nil || root.View.ID() != "wiki-history-root-view" {
		t.Errorf("viewer id = %q, want wiki-history-root-view", idOf(root.View))
	}
}

func idOf(w core.Widget) string {
	if w == nil {
		return "<nil>"
	}
	return w.ID()
}
