package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// TestMoveDrag_UsesSharedThreshold locks the one-drag-contract rule: the
// canvas move path promotes a press to a drag through dnd.PastThreshold —
// the same 8 px Chebyshev rule the palette controller uses — not its own
// Euclidean dx²+dy²>64.
func TestMoveDrag_UsesSharedThreshold(t *testing.T) {
	if dnd.PastThreshold(render.Point{}, render.Point{X: 8, Y: 0}) {
		t.Errorf("PastThreshold(0 → 8px on one axis) = true, want false (threshold is *beyond* 8 px)")
	}
	if !dnd.PastThreshold(render.Point{}, render.Point{X: 9, Y: 0}) {
		t.Errorf("PastThreshold(0 → 9px) = false, want true")
	}
	if dnd.PastThreshold(render.Point{}, render.Point{X: 5, Y: 5}) {
		t.Errorf("PastThreshold(0 → 5,5) = true, want false (Chebyshev, not Euclidean: both axes ≤ 8)")
	}
	if !dnd.PastThreshold(render.Point{}, render.Point{X: 6, Y: 9}) {
		t.Errorf("PastThreshold(0 → 6,9) = false, want true (one axis beyond 8)")
	}
}

// moveFeedbackCanvas stages two buttons in a vertical container for
// move-drag feedback tests.
func moveFeedbackCanvas(t *testing.T) *Canvas {
	t.Helper()
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Container", ID: "outer", Props: map[string]interface{}{"layout": "Vertical"},
			Children: []models.NodeJSON{
				{Type: "Button", ID: "a"},
				{Type: "Button", ID: "b"},
			}},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	return c
}

// TestMoveDrag_FeedbackVisibleOnEveryFrame is the move half of the visible
// contract: on every active frame of a canvas move the cue is showing —
// the inline preview live in the layout or the parked preview at the slot.
func TestMoveDrag_FeedbackVisibleOnEveryFrame(t *testing.T) {
	c := moveFeedbackCanvas(t)
	ab := c.FindCanvasNode("a").Bounds()
	aim := render.Point{X: ab.X + ab.W/2, Y: ab.Y + ab.H + 40}
	c.movePressID, c.moveActive = "a", true
	c.activateMoveDrag("a")
	for i := 0; i < 5; i++ {
		c.moveDragOver("a", aim)
		if active, visible := c.DragFeedback(); !active || !visible {
			t.Fatalf("frame %d: DragFeedback = (%v,%v), want (true,true) — every active move frame must show a cue", i, active, visible)
		}
	}
	c.clearMoveDrag()
	if active, visible := c.DragFeedback(); active || visible {
		t.Errorf("after cancel DragFeedback = (%v,%v), want (false,false)", active, visible)
	}
}

// TestMoveDrag_EscRestoresNode proves Esc cancels the move at the canvas
// level (the dispatcher's Esc→Cancel path is controller-only): the hidden
// node comes back, the document is untouched, and the drag is inactive.
func TestMoveDrag_EscRestoresNode(t *testing.T) {
	c := moveFeedbackCanvas(t)
	before := matrixDocIDs(t, c)
	c.movePressID, c.moveActive = "a", true
	c.activateMoveDrag("a")
	ab := c.FindCanvasNode("a").Bounds()
	c.moveDragOver("a", render.Point{X: ab.X + ab.W/2, Y: ab.Y + ab.H + 40})
	if active, _ := c.DragFeedback(); !active {
		t.Fatal("setup: move not active")
	}
	c.OnKeyDown(&core.KeyEvent{Key: core.KeyEscape})
	if active, _ := c.DragFeedback(); active {
		t.Errorf("after Esc the move is still active")
	}
	if got := matrixDocIDs(t, c); got != before {
		t.Errorf("document changed across an Esc cancel:\nbefore: %s\nafter:  %s", before, got)
	}
	if cn := c.FindCanvasNode("a"); cn == nil {
		t.Errorf("node a missing after Esc-cancel — the restore lost it")
	} else if !canvasRenders(c, cn.Widget) {
		t.Errorf("node a is rendered nowhere after Esc-cancel")
	}
}

// TestMoveDrag_HiddenCueReadsInvisible is the mutant half: with the ghost
// removed and no slot outline, an active drag reports (true,false) — the
// exact state the harness fails. It proves DragFeedback is honest rather
// than hard-wired to visible.
func TestMoveDrag_HiddenCueReadsInvisible(t *testing.T) {
	c := moveFeedbackCanvas(t)
	c.movePressID, c.moveActive = "a", true
	c.activateMoveDrag("a")
	// Hide the cue the way a swallowed ghost would: no inline host, no
	// parked outline.
	if c.dragGhost != nil {
		c.removeGhostFromLayout()
		c.dragGhost = nil
	}
	c.dropGhost = render.Rect{}
	active, visible := c.DragFeedback()
	if !active || visible {
		t.Fatalf("mutant state DragFeedback = (%v,%v), want (true,false) — an active drag with no cue must read invisible", active, visible)
	}
	c.clearMoveDrag()
}
