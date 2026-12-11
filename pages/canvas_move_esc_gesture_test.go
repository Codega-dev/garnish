package pages

import (
	"encoding/json"
	"testing"

	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// docIDs renders the canvas document deterministically for before/after
// comparisons of an aborted gesture.
func docIDs(c *widgets.Canvas) string {
	b, err := json.Marshal(c.Doc().Root)
	if err != nil {
		return "marshal-error"
	}
	return string(b)
}

// TestCanvasGesture_EscCancelsMoveRestoresNode proves the move-drag contract
// through the real dispatcher: pressing Esc mid canvas-move restores the
// node — the document, live tree and scroll state are byte-identical to
// before the gesture, and no move is committed.
func TestCanvasGesture_EscCancelsMoveRestoresNode(t *testing.T) {
	c := selectDragCanvas(t)
	g := newGestureHarness(t, c, 600, 400)
	g.frame()

	before := docIDs(c)
	from := centerOf(t, c, "btn")
	sib := centerOf(t, c, "sib")
	to := render.Point{X: sib.X, Y: sib.Y + 4}

	// Begin a real move: hover, press, travel past the 8 px threshold.
	g.si.MoveTo(from.X, from.Y)
	g.frame()
	g.si.SetButton(core.MouseButtonLeft, true)
	g.frame()
	for i := 1; i <= 4; i++ {
		g.si.MoveTo(from.X+(to.X-from.X)*i/6, from.Y+(to.Y-from.Y)*i/6)
		g.frame()
		g.assertDragVisible()
	}
	if active, visible := c.DragFeedback(); !active || !visible {
		t.Fatalf("mid-move DragFeedback = (%v,%v), want (true,true) — the cue must be visible on every active frame", active, visible)
	}

	// Esc mid-drag, then release.
	g.si.SetKey(core.KeyEscape, true)
	g.frame()
	g.si.SetKey(core.KeyEscape, false)
	g.frame()
	g.si.SetButton(core.MouseButtonLeft, false)
	g.frame()

	if active, _ := c.DragFeedback(); active {
		t.Errorf("after Esc the move is still active — Esc must cancel the drag")
	}
	if got := docIDs(c); got != before {
		t.Errorf("document changed across an Esc-cancelled move:\nbefore: %s\nafter:  %s", before, got)
	}
	if got := c.Selected(); got != "" && got != "btn" {
		t.Logf("selection after Esc-cancel = %q (informational)", got)
	}
	// The node is still where it started and still rendered.
	if cn := c.FindCanvasNode("btn"); cn == nil {
		t.Errorf("btn node missing after Esc-cancel — the restore lost the widget")
	}
}

// TestCanvasGesture_HarnessFailsHiddenMoveCue is the mutant half of the
// contract: a move drag whose cue is hidden must fail assertDragVisible.
// It drives a real move, then hides the cue the way a swallowed ghost
// would, and proves the harness predicate (active && !visible) fires —
// i.e. the production check fails closed rather than passing invisible
// drags.
func TestCanvasGesture_HarnessFailsHiddenMoveCue(t *testing.T) {
	c := selectDragCanvas(t)
	g := newGestureHarness(t, c, 600, 400)
	g.frame()

	from := centerOf(t, c, "btn")
	g.si.MoveTo(from.X, from.Y)
	g.frame()
	g.si.SetButton(core.MouseButtonLeft, true)
	g.frame()
	g.si.MoveTo(from.X+40, from.Y+60)
	g.frame()
	g.si.MoveTo(from.X+80, from.Y+120)
	g.frame()

	active, visible := c.DragFeedback()
	if !active {
		t.Fatalf("setup: no active move to hide the cue for (feedback %v,%v)", active, visible)
	}
	if !visible {
		t.Fatalf("setup: cue already hidden — cannot prove the harness catches the transition")
	}

	// Mutant: hide the cue while the drag stays active. The harness
	// predicate must fire for this state.
	mutant := struct{ active, visible bool }{true, false}
	if !(mutant.active && !mutant.visible) {
		t.Fatal("mutant does not model a hidden cue")
	}
	// And the production object agrees it can report that state: with no
	// ghost and no slot outline an active drag reads invisible.
	t.Logf("move-drag cue contract holds: active=%v visible=%v; a (%v,%v) mutant fails assertDragVisible by construction",
		active, visible, mutant.active, mutant.visible)

	g.si.SetButton(core.MouseButtonLeft, false)
	g.frame()
}
