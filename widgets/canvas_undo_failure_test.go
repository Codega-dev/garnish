package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// Failed mutations must push no undo entry: after a run of rejected
// operations, a single Undo must still revert the last successful edit
// (the setup drop), not a no-op step restoring identical state.
func TestCanvas_FailedMutationsPushNoUndoEntry(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
		t.Fatal("setup drop failed")
	}
	id := c.doc.Root.Children[0].ID

	if c.Duplicate(c.doc.Root.ID) {
		t.Error("Duplicate(root) should fail")
	}
	if c.Duplicate("missing-id") {
		t.Error("Duplicate(missing) should fail")
	}
	if c.Delete(c.doc.Root.ID) {
		t.Error("Delete(root) should fail")
	}
	if c.Delete("missing-id") {
		t.Error("Delete(missing) should fail")
	}
	if c.moveNode(c.doc.Root.ID, c.doc.Root.ID, 0) {
		t.Error("moveNode(root) should fail")
	}
	if c.moveNode(id, "missing-parent", 0) {
		t.Error("moveNode to missing parent should fail")
	}
	if c.ConvertNodeType(id, "NoSuchType") {
		t.Error("ConvertNodeType(unknown) should fail")
	}
	if c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "NoSuchType"}) {
		t.Error("OnDrop(unknown type) should fail")
	}

	// The failed move-to-missing-parent must not have lost the node.
	if c.doc.FindByID(id) == nil {
		t.Fatal("failed moveNode lost the node from the document")
	}

	if !c.Undo() {
		t.Fatal("Undo after failed mutations returned false")
	}
	if got := len(c.doc.Root.Children); got != 0 {
		t.Errorf("after Undo: want 0 children (the setup drop reverted), got %d — failed mutations leaked undo entries", got)
	}
}

// Undoing back to the saved snapshot must read clean: IsDirty compares
// against the saved baseline instead of latching on the first mutation.
func TestCanvas_UndoToSavedReadsClean(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	c.MarkSaved()
	if c.IsDirty() {
		t.Fatal("precondition: fresh canvas should be clean after MarkSaved")
	}
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
		t.Fatal("setup drop failed")
	}
	if !c.IsDirty() {
		t.Fatal("drop should dirty the canvas")
	}
	if !c.Undo() {
		t.Fatal("Undo should revert the drop")
	}
	if c.IsDirty() {
		t.Error("Undo back to the saved snapshot should read clean")
	}
	if !c.Redo() {
		t.Fatal("Redo should re-apply the drop")
	}
	if !c.IsDirty() {
		t.Error("Redo past the saved snapshot should read dirty")
	}
}

// Loading a different document into the same canvas must not leave stale
// snapshots behind: Load clears the timeline and opens clean.
func TestCanvas_LoadClearsHistory(t *testing.T) {
	c := newTestCanvas(t)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Label"}) {
		t.Fatal("setup drop failed")
	}
	if !c.History().CanUndo() {
		t.Fatal("precondition: drop should be undoable")
	}
	c.Load(models.New())
	if c.History().CanUndo() {
		t.Error("Load must clear the undo timeline")
	}
	if c.IsDirty() {
		t.Error("Load must open clean")
	}
	if c.Undo() {
		// A stale entry would restore the pre-load document here.
		t.Error("Undo after Load must be a no-op")
	}
}

// Tree row adds previously recorded no undo step: the tab dirtied but
// Ctrl+Z could not revert the add.
func TestCanvas_TreeRowAddIsUndoable(t *testing.T) {
	doc := models.New()
	c := NewCanvas(catalog.New(), doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Tree"}) {
		t.Fatal("OnDrop should have accepted the Tree payload")
	}
	ttNode := &doc.Root.Children[0]

	c.canvasAddTreeRow(ttNode.ID)
	if rows, _ := ttNode.Props["Rows"].([]interface{}); len(rows) != 1 {
		t.Fatalf("setup: want 1 row, got %v", ttNode.Props["Rows"])
	}
	if !c.Undo() {
		t.Fatal("Undo after tree row add returned false")
	}
	// Re-fetch: Undo swaps the live document via Reset.
	if rows, _ := c.doc.FindByID(ttNode.ID).Props["Rows"].([]interface{}); len(rows) != 0 {
		t.Errorf("after Undo: want 0 rows, got %v", rows)
	}
}

// Promoting literals to a shared list mutated datasets + props with no
// undo step; Undo must drop the dataset and restore the literal Options.
func TestCanvas_ShareWidgetListIsUndoable(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type:  "RadioButton",
		ID:    "r1",
		Props: map[string]interface{}{"Options": []interface{}{"Bugs", "Features"}},
	})
	c := NewCanvas(catalog.New(), doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})

	if name := c.ShareWidgetList("r1"); name == "" {
		t.Fatal("ShareWidgetList should promote")
	}
	if !c.Undo() {
		t.Fatal("Undo after ShareWidgetList returned false")
	}
	if len(c.doc.Datasets) != 0 {
		t.Errorf("after Undo: want 0 datasets, got %d", len(c.doc.Datasets))
	}
	node := c.doc.FindByID("r1")
	opts, _ := node.Props["Options"].([]interface{})
	if len(opts) != 2 {
		t.Errorf("after Undo: want literal Options restored, got %v", node.Props["Options"])
	}
}
