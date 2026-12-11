package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
)

// TestCanvas_ResetReleasesMouseCapture guards the drag-drop freeze: a move
// completed through the DnD controller consumes the up-event, so the canvas's
// own OnMouseUp release never runs and the drop's moveNode → Reset is the only
// teardown. Reset must drop the mouse capture the drag held, or the canvas
// keeps capturing and every later click (the inspector tab included) is
// silently swallowed.
func TestCanvas_ResetReleasesMouseCapture(t *testing.T) {
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prev)

	c := newTestCanvas(t)
	dispatch.CaptureMouse(c) // a move/resize drag grabbed the mouse
	if dispatch.ActiveDispatcher().Captured() != core.Widget(c) {
		t.Fatal("precondition: canvas should hold the capture")
	}
	c.Reset(models.New()) // a structural edit rebuilds the tree
	if got := dispatch.ActiveDispatcher().Captured(); got != nil {
		t.Errorf("Reset must release the canvas's mouse capture; still captured by %T", got)
	}
}

// TestCanvas_ClearMoveDragReleasesCaptureWhenBuried guards the release using
// ReleaseMouseFor rather than the pop-the-top ReleaseMouse: if another capture
// stacked above the canvas during the drag, the canvas's entry must still be
// removed (and the entry above left untouched).
func TestCanvas_ClearMoveDragReleasesCaptureWhenBuried(t *testing.T) {
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prev)
	d := dispatch.ActiveDispatcher()

	c := newTestCanvas(t)
	dispatch.CaptureMouse(c) // canvas move-drag capture
	overlay := core.NewBaseWidget("overlay")
	dispatch.CaptureMouse(overlay) // a transient capture stacks above it
	c.clearMoveDrag()              // canvas ends its drag
	if d.Captured() != core.Widget(overlay) {
		t.Fatalf("clearMoveDrag should remove the buried canvas entry without disturbing the top; top = %v", d.Captured())
	}
	dispatch.ReleaseMouseFor(overlay)
	if d.Captured() != nil {
		t.Errorf("stack should be empty after releasing the overlay, got %v", d.Captured())
	}
}
