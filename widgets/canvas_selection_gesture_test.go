package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// nestedSelectionCanvas is root > outer > leaf, the shape where "select this"
// and "walk up to the parent" are the two readings of the same press.
func nestedSelectionCanvas(t *testing.T) *Canvas {
	t.Helper()
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "Container", ID: "outer", Props: map[string]interface{}{"layout": "Vertical"},
		Children: []models.NodeJSON{{Type: "Label", ID: "leaf"}},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	return c
}

// TestCanvas_SetSelectedNeverWalksUp pins the split that fixes "dragging a
// selected widget selects its parent". setSelected is the PROGRAMMATIC path — a
// drop, a duplicate, a move, the inspector — and must land exactly where it is
// told. Only a completed click (selectFromClick) walks the ancestor chain.
// While the two were one function, every programmatic re-selection of an
// already-selected node silently escalated instead.
func TestCanvas_SetSelectedNeverWalksUp(t *testing.T) {
	c := nestedSelectionCanvas(t)
	for i := 0; i < 4; i++ {
		c.setSelected("leaf")
		if got := c.Selected(); got != "leaf" {
			t.Fatalf("setSelected #%d landed on %q, want leaf — the programmatic path must not walk up", i+1, got)
		}
	}
}

// TestCanvas_SetSelectedResetsTheClickWalk covers the follow-on: after a
// programmatic selection (say, the node you just dropped), the user's next
// click on that node must select it, not jump to its parent — the walk starts
// fresh rather than resuming a chain the user never began.
func TestCanvas_SetSelectedResetsTheClickWalk(t *testing.T) {
	c := nestedSelectionCanvas(t)
	clickNode(c, "leaf") // arms the walk on leaf
	c.setSelected("leaf")
	clickNode(c, "leaf")
	if got := c.Selected(); got != "leaf" {
		t.Errorf("first click after a programmatic selection = %q, want leaf", got)
	}
	clickNode(c, "leaf")
	if got := c.Selected(); got != "outer" {
		t.Errorf("second click = %q, want outer — the walk should resume normally", got)
	}
}

// TestCanvas_PressDoesNotWalkUp is the unit-level statement of the bug: the
// press half of a click must never advance the walk, because at mouse-down a
// click and the start of a drag are the same event.
func TestCanvas_PressDoesNotWalkUp(t *testing.T) {
	c := nestedSelectionCanvas(t)
	clickNode(c, "leaf")

	c.armClickSelection("leaf") // press on the already-selected node
	if got := c.Selected(); got != "leaf" {
		t.Errorf("the press alone moved selection to %q — a drag starting here would show the parent selected", got)
	}
	// Release without a drag: NOW the walk advances.
	c.commitClickSelection()
	if got := c.Selected(); got != "outer" {
		t.Errorf("after release selection = %q, want outer", got)
	}
}

// TestCanvas_DiscardedPressLeavesSelectionAlone is the drag path in miniature:
// the release is consumed by the move, so the pending click is discarded and
// the selection stays on the node the user dragged.
func TestCanvas_DiscardedPressLeavesSelectionAlone(t *testing.T) {
	c := nestedSelectionCanvas(t)
	clickNode(c, "leaf")

	c.armClickSelection("leaf")
	c.discardClickSelection() // the press became a drag
	c.commitClickSelection()  // the release finds nothing pending
	if got := c.Selected(); got != "leaf" {
		t.Errorf("selection = %q after a discarded press, want leaf", got)
	}
}

// TestCanvas_PressOnANewNodeSelectsImmediately keeps the responsiveness half:
// a press outside the current selection's chain selects on the way down, so the
// ring is on the widget you are about to drag rather than appearing on release.
func TestCanvas_PressOnANewNodeSelectsImmediately(t *testing.T) {
	c := nestedSelectionCanvas(t)
	c.doc.Root.Children = append(c.doc.Root.Children, models.NodeJSON{Type: "Label", ID: "other"})
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	clickNode(c, "leaf")
	c.armClickSelection("other")
	if got := c.Selected(); got != "other" {
		t.Errorf("press on an unselected node left selection at %q, want other", got)
	}
}

// TestCanvas_PressInsideTheSelectionMovesTheSelection pins which node a drag
// picks up. A container is normally covered by its own content, so the deepest
// widget under the cursor is almost never the container — a detail pane whose
// form fills it could only be grabbed by whatever padding no child covers, and
// a drag aimed elsewhere carried the FORM off and left the empty pane behind.
// Selecting the pane first is how the designer already says "I mean this
// level", so a press inside the selection moves the selection.
func TestCanvas_PressInsideTheSelectionMovesTheSelection(t *testing.T) {
	for _, tc := range []struct {
		name     string
		selected string
		pressed  string
		want     string
	}{
		{"nothing selected moves what was pressed", "", "leaf", "leaf"},
		{"the selection itself", "leaf", "leaf", "leaf"},
		{"a press inside the selection moves the selection", "outer", "leaf", "outer"},
		{"a press outside it moves what was pressed", "other", "leaf", "leaf"},
		{"the root is never the subject", "", "leaf", "leaf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := nestedSelectionCanvas(t)
			c.doc.Root.Children = append(c.doc.Root.Children, models.NodeJSON{Type: "Label", ID: "other"})
			c.Reset(c.doc)
			c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
			if tc.selected != "" {
				c.setSelected(tc.selected)
			}
			if got := c.moveSubject(tc.pressed); got != tc.want {
				t.Errorf("selection %q + press on %q moves %q, want %q", tc.selected, tc.pressed, got, tc.want)
			}
		})
	}
}

// TestCanvas_SelectedRootIsNeverDragged is the exclusion that keeps the page
// from being dragged into itself: the root fills the canvas, so with it
// selected every press lands "inside the selection".
func TestCanvas_SelectedRootIsNeverDragged(t *testing.T) {
	c := nestedSelectionCanvas(t)
	c.setSelected(c.doc.Root.ID)
	if got := c.moveSubject("leaf"); got != "leaf" {
		t.Errorf("with the page root selected, pressing leaf moves %q — the root has no parent to move within", got)
	}
}
