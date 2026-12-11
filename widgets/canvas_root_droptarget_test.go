package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// pageRootCanvas stages the shape a real page has: the document root is a
// hand-written page type whose catalog entry is an OPAQUE ATOM
// (AcceptsChildren=false), because the same type doubles as an embeddable
// project widget elsewhere in the project. Two stretch children cover it
// completely — the bugs.glimmer.go layout.
func pageRootCanvas(t *testing.T, rootType string, accepts bool) *Canvas {
	t.Helper()
	reg := catalog.New()
	doc := models.New()
	if rootType != "" {
		// RegisterRootType is what goread calls for a hand-written page
		// receiver; flipping AcceptsChildren afterwards reproduces the clash
		// with projectwidgets.RegisterAll, which registers the same type as an
		// opaque atom and wins the race for the entry.
		e := reg.RegisterRootType(rootType, "example.com/proj/pages", "")
		e.AcceptsChildren = accepts
		doc.Root.Type = rootType
	}
	doc.Root.Props["layout"] = "Horizontal"
	stretch := map[string]interface{}{"hints": map[string]interface{}{"stretchH": 1, "stretchV": 1}}
	doc.Root.Children = []models.NodeJSON{
		{Type: "Tree", ID: "Tree1", Props: stretch},
		{Type: "Container", ID: "Container1",
			Props:    map[string]interface{}{"layout": "Vertical", "hints": stretch["hints"]},
			Children: []models.NodeJSON{{Type: "Label", ID: "detail"}}},
	}
	c := NewCanvas(reg, doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: 900})
	return c
}

// TestCanvas_PageRootIsAlwaysADropTarget is the regression for "I can't drop a
// third widget onto my page." A page type is registered twice over: once as the
// document root, and once — by projectwidgets.RegisterAll — as an embeddable
// project widget, where it is an opaque atom with AcceptsChildren=false.
// RegisterRootType keeps whichever entry landed first, so the open page
// inherited the atom's answer and stopped being a drop target.
//
// isDropTarget then skipped it in applyDragFrames, so the page got NO drag
// frame: with children covering it there was no region left meaning "drop at
// page level", and the only landing spot was the canvas gutter outside the page.
func TestCanvas_PageRootIsAlwaysADropTarget(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rootType string
		accepts  bool
	}{
		{"page type registered as an opaque project widget", "Bugs", false},
		{"page type with a container-ish entry", "Bugs", true},
		{"the plain document root", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := pageRootCanvas(t, tc.rootType, tc.accepts)
			if !c.isDropTarget(c.doc.Root.ID) {
				t.Fatalf("the open page's root is not a drop target — it can never receive a drop frame")
			}
		})
	}
}

// TestCanvas_PageRootGetsADragFrame is the visible consequence: mid-drag the
// root must inset its children so the band around them belongs to the page.
// Without it, two stretch children leave nowhere to aim.
func TestCanvas_PageRootGetsADragFrame(t *testing.T) {
	c := pageRootCanvas(t, "Bugs", false)
	rb := c.FindCanvasNode(c.doc.Root.ID).Bounds()
	before := c.FindCanvasNode("Tree1").Bounds()
	if before.X != rb.X {
		t.Fatalf("precondition: Tree1 starts at %d, want flush with the root at %d", before.X, rb.X)
	}

	c.OnDragEnter(nil)
	after := c.FindCanvasNode("Tree1").Bounds()
	last := c.FindCanvasNode("Container1").Bounds()
	if after.X <= rb.X {
		t.Errorf("mid-drag Tree1 starts at %d, still flush with the root at %d — the page has no drop frame", after.X, rb.X)
	}
	if last.Right() >= rb.Right() {
		t.Errorf("mid-drag Container1 ends at %d, still flush with the root's %d — no trailing frame to aim at",
			last.Right(), rb.Right())
	}
}

// TestCanvas_PageRootFrameTakesASiblingDrop closes the loop on the user's
// scenario: with the frame in place there is a region inside the page, past the
// last child, that means "append at page level" — which is how a third widget
// (a Splitter) gets onto a page whose children already cover it.
func TestCanvas_PageRootFrameTakesASiblingDrop(t *testing.T) {
	c := pageRootCanvas(t, "Bugs", false)
	c.OnDragEnter(nil)

	rb := c.FindCanvasNode(c.doc.Root.ID).Bounds()
	last := c.FindCanvasNode("Container1").Bounds()
	// The trailing frame: inside the page, past the last child.
	aim := render.Point{X: (last.Right() + rb.Right()) / 2, Y: rb.Y + rb.H/2}

	parent, idx, _ := c.ProbeDrop(aim, "Splitter")
	if parent != c.doc.Root.ID {
		t.Fatalf("the trailing frame at %v resolves to %q, want the page root — a third widget can't be dropped beside the existing two", aim, parent)
	}
	if idx != 2 {
		t.Errorf("trailing frame slot = %d, want 2 (append after both children)", idx)
	}

	paletteDrop(c, "Splitter", aim)
	if got := childTypesOf(c, c.doc.Root.ID); len(got) != 3 || got[2] != "Splitter" {
		t.Errorf("page children = %v, want the Splitter appended as the third", got)
	}
}

// TestCanvas_PageRootLeadingFrameInsertsFirst covers the other end: the band
// before the first child inserts at slot 0 rather than falling into the child.
func TestCanvas_PageRootLeadingFrameInsertsFirst(t *testing.T) {
	c := pageRootCanvas(t, "Bugs", false)
	c.OnDragEnter(nil)

	rb := c.FindCanvasNode(c.doc.Root.ID).Bounds()
	first := c.FindCanvasNode("Tree1").Bounds()
	aim := render.Point{X: (rb.X + first.X) / 2, Y: rb.Y + rb.H/2}

	parent, idx, _ := c.ProbeDrop(aim, "Splitter")
	if parent != c.doc.Root.ID || idx != 0 {
		t.Errorf("leading frame at %v resolves to %q slot %d, want the page root slot 0", aim, parent, idx)
	}
}

// TestCanvas_ThirdWidgetOntoAFullPageThenIntoItsPanes is the whole user
// scenario on the bugs.glimmer.go shape: a page whose two stretch children
// cover it edge to edge, a Splitter dropped in beside them as a third widget,
// then both existing widgets dragged into the splitter's panes.
//
// Every step here was blocked before: the page had no drag frame, so there was
// no region meaning "drop beside these two" at all.
func TestCanvas_ThirdWidgetOntoAFullPageThenIntoItsPanes(t *testing.T) {
	c := pageRootCanvas(t, "Bugs", false)
	rootID := c.doc.Root.ID

	// Step 1 — the Splitter lands as a third page-level child.
	c.OnDragEnter(nil)
	rb := c.FindCanvasNode(rootID).Bounds()
	last := c.FindCanvasNode("Container1").Bounds()
	paletteDrop(c, "Splitter", render.Point{X: (last.Right() + rb.Right()) / 2, Y: rb.Y + rb.H/2})

	kids := childTypesOf(c, rootID)
	if len(kids) != 3 || kids[2] != "Splitter" {
		t.Fatalf("step 1: page children = %v, want a third Splitter", kids)
	}
	splitID := c.doc.Root.Children[2].ID

	// Steps 2 and 3 — each existing widget into the pane the cursor picks.
	for i, nodeID := range []string{"Tree1", "Container1"} {
		sp, ok := c.FindCanvasNode(splitID).Widget.(*inputs.Splitter)
		if !ok {
			t.Fatalf("step %d: splitter node is %T", i+2, c.FindCanvasNode(splitID).Widget)
		}
		first, second := sp.PaneRects()
		pane := first
		if i == 1 {
			pane = second
		}
		if pane.W <= 0 || pane.H <= 0 {
			t.Fatalf("step %d: pane %d is %v — nothing to aim at", i+2, i, pane)
		}
		aim := render.Point{X: pane.X + pane.W/2, Y: pane.Y + pane.H/2}

		c.movePressID, c.moveActive = nodeID, true
		c.activateMoveDrag(nodeID)
		c.moveDragOver(nodeID, aim)
		if c.dropTarget != splitID {
			t.Fatalf("step %d: dragging %s to %v resolves to %q, want the splitter", i+2, nodeID, aim, c.dropTarget)
		}
		if c.dropIndex != i {
			t.Errorf("step %d: %s resolves to slot %d, want %d", i+2, nodeID, c.dropIndex, i)
		}
		if c.cue().blank() {
			t.Errorf("step %d: no drag cue while %s hovers the pane", i+2, nodeID)
		}
		c.commitMoveDrag(aim)
	}

	// The page is left holding just the splitter, panes filled in aim order.
	if got := childTypesOf(c, rootID); len(got) != 1 || got[0] != "Splitter" {
		t.Errorf("page children = %v, want only the Splitter", got)
	}
	panes := c.doc.FindByID(splitID).Children
	if len(panes) != 2 {
		t.Fatalf("splitter has %d panes, want 2", len(panes))
	}
	if panes[0].ID != "Tree1" || panes[1].ID != "Container1" {
		t.Errorf("panes = [%s %s], want [Tree1 Container1] — each widget must land in the pane it was aimed at",
			panes[0].ID, panes[1].ID)
	}
}

// TestCanvas_SplitterPanesStayAimableWhenSqueezed is the user's page under
// pressure: a Horizontal page where a Tree and a detail Container both want all
// the width they can get, with a Splitter added beside them. The splitter used
// to be crushed to a sliver — its panes a few pixels wide — so a drag aimed at
// a pane missed and the preview landed beside the splitter at page level
// instead. The widget now carries its own floor (Splitter.MinPaneMult), and the
// canvas wrapper honours it.
func TestCanvas_SplitterPanesStayAimableWhenSqueezed(t *testing.T) {
	c := pageRootCanvas(t, "Bugs", false)
	rootID := c.doc.Root.ID
	c.OnDragEnter(nil)
	rb := c.FindCanvasNode(rootID).Bounds()
	last := c.FindCanvasNode("Container1").Bounds()
	paletteDrop(c, "Splitter", render.Point{X: (last.Right() + rb.Right()) / 2, Y: rb.Y + rb.H/2})
	splitID := c.doc.Root.Children[2].ID

	for _, w := range []int{1400, 700, 400, 240, 160} {
		c.Layout(render.Rect{X: 0, Y: 0, W: w, H: 700})
		cn := c.FindCanvasNode(splitID)
		sp := cn.Widget.(*inputs.Splitter)
		floor := 2*theme.Active().Tokens.Space(sp.MinPaneMult) + theme.Active().Tokens.Space(sp.HandleMult)
		if got := cn.Bounds().W; got < floor {
			t.Errorf("canvas W=%d: splitter squeezed to %dpx, below its own %dpx minimum", w, got, floor)
		}
		first, second := sp.PaneRects()
		min := theme.Active().Tokens.Space(sp.MinPaneMult)
		if first.W < min || second.W < min {
			t.Errorf("canvas W=%d: panes %dpx/%dpx, want both >= %dpx — a pane this thin can't be aimed at",
				w, first.W, second.W, min)
		}
	}
}

// TestCanvas_DropIntoASqueezedSplitterPane closes it: at the narrow width that
// used to collapse the panes, a drag aimed at one still resolves into that
// pane, with a live preview — not into the page beside the splitter.
func TestCanvas_DropIntoASqueezedSplitterPane(t *testing.T) {
	c := pageRootCanvas(t, "Bugs", false)
	rootID := c.doc.Root.ID
	c.OnDragEnter(nil)
	rb := c.FindCanvasNode(rootID).Bounds()
	last := c.FindCanvasNode("Container1").Bounds()
	paletteDrop(c, "Splitter", render.Point{X: (last.Right() + rb.Right()) / 2, Y: rb.Y + rb.H/2})
	splitID := c.doc.Root.Children[2].ID

	c.Layout(render.Rect{X: 0, Y: 0, W: 420, H: 700})
	sp := c.FindCanvasNode(splitID).Widget.(*inputs.Splitter)
	first, _ := sp.PaneRects()
	aim := render.Point{X: first.X + first.W/2, Y: first.Y + first.H/2}

	c.movePressID, c.moveActive = "Tree1", true
	c.activateMoveDrag("Tree1")
	c.moveDragOver("Tree1", aim)

	if c.dropTarget != splitID {
		t.Fatalf("aiming at the leading pane (%v) resolves to %q, want the splitter — the drop lands beside it", aim, c.dropTarget)
	}
	if c.dragGhostParentID != splitID {
		t.Errorf("preview host = %q, want the splitter", c.dragGhostParentID)
	}
	if c.cue().blank() {
		t.Errorf("no drag cue over the squeezed pane")
	}
	c.commitMoveDrag(aim)
	if got := childTypesOf(c, splitID); len(got) != 1 || got[0] != "Tree" {
		t.Errorf("splitter panes = %v, want the Tree in the leading pane", got)
	}
}
