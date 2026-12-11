package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// dialogPageCanvas builds a laid-out canvas whose document root is a Dialog —
// the "author a modal" surface models.NewDialog creates. Its body is the drop
// target for everything the user drags in.
func dialogPageCanvas(t *testing.T) *Canvas {
	t.Helper()
	c := newTestCanvas(t)
	c.doc = models.NewDialog()
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	return c
}

// countGhosts reports how many drag ghosts are anywhere under w. A dialog keeps
// the body's children in an internal host, so a stranded ghost hides one level
// below the widget the canvas thinks it removed it from.
func countGhosts(w core.Widget) int {
	n := 0
	for _, k := range w.Children() {
		if _, isGhost := k.(*dragGhostWidget); isGhost {
			n++
			continue
		}
		n += countGhosts(k)
	}
	return n
}

// TestCanvas_DialogDropShowsInlinePreview covers the drag preview inside a
// Dialog page. A Dialog routes AddChild into an internal body host, so the
// preview lands as a *grandchild* — the "is the ghost actually rendered?" check
// only looked at direct children and rejected it, dropping the drag back to a
// bare outline. The preview must go live in the dialog body like it does in a
// plain Container.
func TestCanvas_DialogDropShowsInlinePreview(t *testing.T) {
	c := dialogPageCanvas(t)
	rootID := c.doc.Root.ID
	b := c.FindCanvasNode(rootID).Bounds()
	pos := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}

	c.OnDragEnter(&core.DragEvent{Pos: pos, Payload: "Stepper"})
	ev := &core.DragEvent{Pos: pos, Payload: "Stepper"}
	c.OnDragOver(ev)

	if c.dragGhostParentID != rootID {
		t.Fatalf("inline preview host = %q, want the dialog %q", c.dragGhostParentID, rootID)
	}
	if gb := c.dragGhost.Bounds(); gb.W <= 0 || gb.H <= 0 {
		t.Errorf("preview bounds %+v inside the dialog body — nothing is drawn at the drop site", gb)
	}
}

// TestCanvas_DialogDropLeavesNoStrandedGhost is the regression for a permanent
// empty gap in a dialog body. The canvas detaches its drag preview by calling
// RemoveChild on the drop target; a Dialog's RemoveChild used to be the promoted
// BaseWidget one, which searched the dialog's own (unused) child list and found
// nothing — so every drag over a dialog left its preview behind in the body.
func TestCanvas_DialogDropLeavesNoStrandedGhost(t *testing.T) {
	c := dialogPageCanvas(t)
	rootID := c.doc.Root.ID
	dialog := c.FindCanvasNode(rootID).Widget
	b := c.FindCanvasNode(rootID).Bounds()
	pos := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}

	c.OnDragEnter(&core.DragEvent{Pos: pos, Payload: "Button"})
	c.OnDragOver(&core.DragEvent{Pos: pos, Payload: "Button"})
	if !c.OnDrop(&core.DropEvent{Payload: "Button", Pos: pos}) {
		t.Fatal("OnDrop into the dialog body refused the drop")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	if got := countGhosts(dialog); got != 0 {
		t.Errorf("%d drag ghost(s) stranded in the dialog body after the drop — each is a permanent empty gap", got)
	}
	if n := len(c.doc.Root.Children); n != 1 {
		t.Errorf("dialog body holds %d nodes, want 1", n)
	}
}

// TestCanvas_DialogDropHonorsIndex covers dropping *above* an existing widget in
// a dialog body. The Dialog is a layout host, so its live child order has to
// track the document order the drop wrote — otherwise the widget jumps to the
// bottom the next time the page is rebuilt.
func TestCanvas_DialogDropHonorsIndex(t *testing.T) {
	c := dialogPageCanvas(t)
	rootID := c.doc.Root.ID
	c.Instantiate("Label", map[string]interface{}{}, rootID, 0)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	sitting := c.doc.Root.Children[0].ID

	c.dropTarget = rootID
	c.dropIndex = 0
	if !c.OnDrop(&core.DropEvent{Payload: "Button"}) {
		t.Fatal("OnDrop refused the drop")
	}
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})

	kids := c.doc.Root.Children
	if len(kids) != 2 {
		t.Fatalf("dialog body holds %d nodes, want 2", len(kids))
	}
	if kids[0].Type != "Button" || kids[1].ID != sitting {
		t.Fatalf("document order = [%s %s], want the dropped Button first", kids[0].Type, kids[1].Type)
	}
	// The live body must agree, or the next rebuild reshuffles the page.
	var live []string
	for _, cn := range c.DocOrderSiblings(rootID) {
		live = append(live, cn.NodeID)
	}
	dropped := kids[0].ID
	if len(live) != 2 || live[0] != dropped {
		t.Errorf("live body order = %v, want the dropped node %q first", live, dropped)
	}
	if b := c.FindCanvasNode(dropped).Bounds(); b.Y >= c.FindCanvasNode(sitting).Bounds().Y {
		t.Errorf("dropped node laid out at Y=%d, not above the sitting node at Y=%d",
			b.Y, c.FindCanvasNode(sitting).Bounds().Y)
	}
}
