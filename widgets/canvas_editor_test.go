package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// dropEditor drops an Editor on a fresh test canvas and returns the
// canvas, node, and CanvasNode. Fresh drops seed the Plain variant, so
// the picker reads what the canvas renders.
func dropEditor(t *testing.T) (*Canvas, *models.NodeJSON, *CanvasNode) {
	t.Helper()
	doc := models.New()
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 800})
	if !c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "Editor"}) {
		t.Fatal("Editor drop rejected")
	}
	node := &doc.Root.Children[0]
	cn := c.FindCanvasNode(node.ID)
	if cn == nil {
		t.Fatal("no canvas node for dropped Editor")
	}
	return c, node, cn
}

func liveEditor(t *testing.T, cn *CanvasNode) *editors.Editor {
	t.Helper()
	ed, ok := cn.Widget.(*editors.Editor)
	if !ok {
		t.Fatalf("expected *editors.Editor, got %T", cn.Widget)
	}
	return ed
}

// TestCanvas_EditorDropSeedsPlainVariant pins the drop contract: a fresh
// Editor renders Plain and reads as Plain in the variant picker (the
// Alert/Info precedent) instead of rendering defaults while reading
// variant-less.
func TestCanvas_EditorDropSeedsPlainVariant(t *testing.T) {
	_, node, cn := dropEditor(t)
	if got, _ := node.Props["VariantName"].(string); got != "Plain" {
		t.Errorf("VariantName = %q, want Plain", got)
	}
	ed := liveEditor(t, cn)
	if ed.FlavorKind() != editors.FlavorKindPlain {
		t.Errorf("FlavorKind = %d, want Plain", int(ed.FlavorKind()))
	}
	if !ed.Base().Inert {
		t.Error("canvas Editor must be inert so the node stays selectable/draggable")
	}
	if cn.onDoubleClick == nil {
		t.Error("editor double-click edit hook not installed")
	}
}

// TestCanvas_EditorDoubleClickBeginsSession covers the WYSIWYG entry:
// double-click selects the node and opens an edit session with an undo
// baseline. Keyboard focus itself needs a dispatcher, so the test pins
// the session state, not the focus.
func TestCanvas_EditorDoubleClickBeginsSession(t *testing.T) {
	c, node, cn := dropEditor(t)
	cn.onDoubleClick(node.ID)
	if c.editorEditNode != node.ID {
		t.Fatalf("editorEditNode = %q, want %q", c.editorEditNode, node.ID)
	}
	if c.editorEditBaseline == nil {
		t.Error("edit session opened without an undo baseline")
	}
	if c.selected != node.ID {
		t.Errorf("selected = %q, want %q", c.selected, node.ID)
	}
	if liveEditor(t, cn).Base().Inert {
		t.Error("editor must go live for the session so gestures reach it first")
	}
}

// TestCanvas_EditorDoubleClickSelectsWord covers the entry gesture the
// inert editor can't receive itself: the node routes it into a focused
// word selection (the dispatcher's native double-click only fires on
// the live widget).
func TestCanvas_EditorDoubleClickSelectsWord(t *testing.T) {
	c, node, cn := dropEditor(t)
	node.Props["Source"] = "hello world"
	c.refreshNodeWidget(node.ID)
	cn = c.FindCanvasNode(node.ID)
	cn.onDoubleClick(node.ID)
	ed := liveEditor(t, cn)
	sel := ed.Selection
	if sel.IsCollapsed() {
		t.Fatal("entry double-click left a collapsed caret, want the word")
	}
	if sel.Anchor.NodeID != sel.Focus.NodeID {
		t.Fatalf("word selection spans leaves: %+v", sel)
	}
	leaf := editors.FindNode(ed.Doc, sel.Anchor.NodeID)
	if leaf == nil {
		t.Fatal("selection anchor resolves to nothing")
	}
	runes := []rune(leaf.Text())
	if got := string(runes[sel.Anchor.Offset:sel.Focus.Offset]); got != "hello" {
		t.Errorf("word selection = %q, want hello", got)
	}
}

// TestCanvas_EditorClickPlacesCaret covers single-click entry: the caret
// collapses onto the clicked position instead of staying stale.
func TestCanvas_EditorClickPlacesCaret(t *testing.T) {
	c, node, cn := dropEditor(t)
	node.Props["Source"] = "hello world"
	c.refreshNodeWidget(node.ID)
	cn = c.FindCanvasNode(node.ID)
	c.SelectNode(node.ID)
	ed := liveEditor(t, cn)
	b := ed.Bounds()
	cn.OnMouseDown(&core.MouseEvent{
		Button: core.MouseButtonLeft,
		Pos:    render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2},
	})
	if c.editorEditNode != node.ID {
		t.Fatal("single click on selected editor text did not open a session")
	}
	if !ed.Selection.IsCollapsed() {
		t.Errorf("entry click left %+v, want a collapsed caret", ed.Selection)
	}
}

// TestCanvas_EditorSessionDisarmsMove covers the drag conflict: a text
// drag mid-session must select text, never move the widget. The move
// press armed by the entry click is cleared on begin.
func TestCanvas_EditorSessionDisarmsMove(t *testing.T) {
	c, node, cn := dropEditor(t)
	c.movePressID = "sentinel"
	cn.onDoubleClick(node.ID)
	if c.movePressID != "" {
		t.Errorf("movePressID = %q during a session, want disarmed", c.movePressID)
	}
}

// TestCanvas_EditorEscapeCommits covers the keyboard exit: an Escape the
// editor didn't consume commits the session and blurs.
func TestCanvas_EditorEscapeCommits(t *testing.T) {
	c, node, cn := dropEditor(t)
	cn.onDoubleClick(node.ID)
	ed := liveEditor(t, cn)
	ed.InsertText(ed.Selection.Focus, "hi")
	ed.OnKeyDown(&core.KeyEvent{Key: core.KeyEscape})
	if c.editorEditNode != "" {
		t.Error("session still open after Escape")
	}
	if got, _ := node.Props["Source"].(string); got != "hi" {
		t.Errorf("Source = %q, want committed text", got)
	}
}

// TestCanvas_EditorCommitWritesSource covers the commit half: typing into
// the live canvas editor lands in node.Props["Source"] on blur (driven
// here by invoking the focus wrapper directly), ending the session.
func TestCanvas_EditorCommitWritesSource(t *testing.T) {
	c, node, cn := dropEditor(t)
	ed := liveEditor(t, cn)
	cn.onDoubleClick(node.ID)
	ed.InsertText(ed.Selection.Focus, "hello")
	ed.OnFocus(&core.FocusEvent{Gained: false})
	if c.editorEditNode != "" {
		t.Error("session still open after blur")
	}
	if !ed.Base().Inert {
		t.Error("editor still live after commit; clicks would bypass the node")
	}
	if got, _ := node.Props["Source"].(string); got != "hello" {
		t.Errorf("Source = %q, want typed text", got)
	}
}

// TestCanvas_EditorToolbarFollowsSelection pins the shared-toolbar
// mounting: selecting an editable Editor node raises the same
// editors.EditorToolbar files and wiki use, bound to the live widget;
// moving selection away drops it.
func TestCanvas_EditorToolbarFollowsSelection(t *testing.T) {
	c, node, cn := dropEditor(t)
	c.SelectNode(node.ID)
	if c.editorToolbar == nil {
		t.Fatal("no toolbar for the selected editable Editor")
	}
	if c.editorToolbarNode != node.ID {
		t.Errorf("toolbar bound to %q, want %q", c.editorToolbarNode, node.ID)
	}
	if c.editorToolbar.Editor != liveEditor(t, cn) {
		t.Error("toolbar not bound to the live canvas editor")
	}
	// Docked flush to the node — same X and width, touching an edge —
	// the way the files and wiki panes stack toolbar over editor. Above
	// normally, below when the node sits at the canvas top.
	tb, nb := c.editorToolbar.Bounds(), cn.Bounds()
	above := tb.X == nb.X && tb.W == nb.W && tb.Y+tb.H == nb.Y
	below := tb.X == nb.X && tb.W == nb.W && tb.Y == nb.Y+nb.H
	if !above && !below {
		t.Errorf("toolbar at %+v docks neither above nor below node %+v", tb, nb)
	}
	c.SelectNode("")
	if c.editorToolbar != nil {
		t.Error("toolbar still up after deselect")
	}
}

// TestCanvas_EditorRebuildDeferredDuringSession guards the keystroke
// eater: an inspector-driven rebuild mid-session must not swap the live
// editor (caret + uncommitted text would vaporize). The refresh replays
// on commit instead, with the props applied.
func TestCanvas_EditorRebuildDeferredDuringSession(t *testing.T) {
	c, node, cn := dropEditor(t)
	before := liveEditor(t, cn)
	cn.onDoubleClick(node.ID)
	node.Props["MinRows"] = 8
	c.refreshNodeWidget(node.ID)
	if liveEditor(t, c.FindCanvasNode(node.ID)) != before {
		t.Fatal("live editor swapped mid-session")
	}
	ed := liveEditor(t, c.FindCanvasNode(node.ID))
	ed.OnFocus(&core.FocusEvent{Gained: false})
	after := liveEditor(t, c.FindCanvasNode(node.ID))
	if after == before {
		t.Error("deferred refresh did not replay on commit")
	}
	if after.MinRows != 8 {
		t.Errorf("MinRows = %d after replayed refresh, want 8", after.MinRows)
	}
}

// TestCanvas_ReadonlyEditorHasNoSession covers the showcase half: a
// view-only editor renders and selects but double-click never opens a
// session (and raises no baseline or snapshot churn).
func TestCanvas_ReadonlyEditorHasNoSession(t *testing.T) {
	c, node, cn := dropEditor(t)
	node.Props["Editable"] = false
	c.refreshNodeWidget(node.ID)
	ed := liveEditor(t, c.FindCanvasNode(node.ID))
	if ed.Editable() {
		t.Fatal("expected view-only live editor")
	}
	cn = c.FindCanvasNode(node.ID)
	cn.onDoubleClick(node.ID)
	if c.editorEditNode != "" {
		t.Error("edit session opened on a view-only editor")
	}
	if c.editorToolbar != nil {
		t.Error("toolbar raised for a view-only editor")
	}
}
