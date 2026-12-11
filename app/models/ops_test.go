package models

import (
	"testing"

	"github.com/ricochet2200/glimmer/undo"
)

func TestOpReplaceTreeRoundTrips(t *testing.T) {
	doc := New()
	doc.AddChild("root", NodeJSON{Type: "Button", ID: "btn1", Props: map[string]interface{}{"label": "OK"}})

	h := undo.New(doc)
	beginMutation := func() {
		h.Push(&OpReplaceTree{
			Source: doc,
			Snap:   doc.Clone(),
			Restore: func(snap *Document) {
				dup := snap.Clone()
				doc.Root = dup.Root
				doc.Wires = dup.Wires
				doc.Tables = dup.Tables
				doc.Blobs = dup.Blobs
				doc.Files = dup.Files
				doc.Series = dup.Series
				doc.Tenants = dup.Tenants
				doc.References = dup.References
				doc.ThemeIconOverrides = dup.ThemeIconOverrides
			},
		})
	}

	// Snapshot, then mutate.
	beginMutation()
	doc.AddChild("root", NodeJSON{Type: "Label", ID: "lbl1", Props: map[string]interface{}{"text": "hi"}})
	if len(doc.Root.Children) != 2 {
		t.Fatalf("setup: got %d children, want 2", len(doc.Root.Children))
	}

	// Undo restores the pre-mutation state (only one child).
	if !h.Undo() {
		t.Fatal("Undo returned false")
	}
	if len(doc.Root.Children) != 1 {
		t.Errorf("after Undo: got %d children, want 1", len(doc.Root.Children))
	}
	if doc.Root.Children[0].ID != "btn1" {
		t.Errorf("after Undo: got first child ID %q, want %q", doc.Root.Children[0].ID, "btn1")
	}

	// Redo replays.
	if !h.Redo() {
		t.Fatal("Redo returned false")
	}
	if len(doc.Root.Children) != 2 {
		t.Errorf("after Redo: got %d children, want 2", len(doc.Root.Children))
	}
}

func TestOpReplaceTreeIsolatesSnapshotFromLiveMutation(t *testing.T) {
	doc := New()
	op := &OpReplaceTree{Source: doc, Snap: doc.Clone()}
	// Mutate the live doc; the snap should be unaffected.
	doc.AddChild("root", NodeJSON{Type: "Button", ID: "btn", Props: map[string]interface{}{}})
	if len(op.Snap.Root.Children) != 0 {
		t.Errorf("snap leaked live mutation: got %d children, want 0", len(op.Snap.Root.Children))
	}
}

// OpMoveNode.Apply used to RemoveByID before resolving the node, so it
// always errored and dropped the subtree. It must move, keep the node on
// unknown parents, and round-trip through undo/redo.
func TestOpMoveNodeApplyUndoRedo(t *testing.T) {
	doc := New()
	doc.AddChild("root", NodeJSON{Type: "Container", ID: "a"})
	doc.AddChild("root", NodeJSON{Type: "Container", ID: "b"})
	doc.AddChild("a", NodeJSON{Type: "Button", ID: "btn"})

	h := undo.New(doc)
	if err := h.Apply(&OpMoveNode{NodeID: "btn", NewParentID: "b", Index: -1}); err != nil {
		t.Fatalf("Apply move failed: %v", err)
	}
	if doc.FindByID("btn") == nil || findParentByID(doc.Root, "btn").ID != "b" {
		t.Fatal("move did not reparent btn under b")
	}
	if !h.Undo() {
		t.Fatal("Undo failed")
	}
	if findParentByID(doc.Root, "btn").ID != "a" {
		t.Error("Undo did not restore btn under a")
	}
	if !h.Redo() {
		t.Fatal("Redo failed")
	}
	if findParentByID(doc.Root, "btn").ID != "b" {
		t.Error("Redo did not re-apply the move under b")
	}
	// Unknown parent: no mutation, no loss.
	if err := h.Apply(&OpMoveNode{NodeID: "btn", NewParentID: "missing", Index: 0}); err == nil {
		t.Error("move to a missing parent should fail")
	}
	if doc.FindByID("btn") == nil {
		t.Error("failed move lost the node")
	}
}

// Inserting or renaming onto an id another widget owns would emit two Go
// locals with one name — a page that saves clean and never builds again
// (training.glimmer.go's two "dataset-type" widgets). Both ops refuse.
func TestOpInsertNodeRejectsDuplicateID(t *testing.T) {
	doc := New()
	doc.AddChild("root", NodeJSON{Type: "Label", ID: "a"})
	if err := (&OpInsertNode{ParentID: "root", Index: -1, Node: NodeJSON{Type: "Label", ID: "a"}}).Apply(doc); err == nil {
		t.Error("inserting a duplicate id should fail")
	}
	if len(doc.Root.Children) != 1 {
		t.Errorf("failed insert mutated the doc: %d children", len(doc.Root.Children))
	}
}

func TestOpRenameNodeRejectsDuplicateID(t *testing.T) {
	doc := New()
	doc.AddChild("root", NodeJSON{Type: "Label", ID: "a"})
	doc.AddChild("root", NodeJSON{Type: "Label", ID: "b"})
	if err := (&OpRenameNode{OldID: "a", NewID: "b"}).Apply(doc); err == nil {
		t.Error("renaming onto an existing id should fail")
	}
	if doc.FindByID("a") == nil || doc.FindByID("b") == nil {
		t.Error("failed rename mutated the doc")
	}
}

// A delete built without constructor priors (as produced by redo cycling)
// must still capture the live subtree on Inverse so undo → redo → undo
// restores the node instead of inserting an empty shell under "".
func TestOpDeleteNodeInverseCapturesLive(t *testing.T) {
	doc := New()
	doc.AddChild("root", NodeJSON{Type: "Button", ID: "btn", Props: map[string]interface{}{"text": "x"}})

	h := undo.New(doc)
	if err := h.Apply(&OpDeleteNode{NodeID: "btn"}); err != nil {
		t.Fatalf("Apply delete failed: %v", err)
	}
	if !h.Undo() {
		t.Fatal("Undo failed")
	}
	if doc.FindByID("btn") == nil {
		t.Fatal("Undo did not restore btn")
	}
	if !h.Redo() {
		t.Fatal("Redo failed")
	}
	if doc.FindByID("btn") != nil {
		t.Fatal("Redo did not re-delete btn")
	}
	if !h.Undo() {
		t.Fatal("second Undo failed")
	}
	n := doc.FindByID("btn")
	if n == nil {
		t.Fatal("second Undo did not restore btn")
	}
	if text, _ := n.Props["text"].(string); text != "x" {
		t.Errorf("restored props = %v, want text x", n.Props)
	}
}
