package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/render"
)

// gestureHarness drives the REAL runtime loop headlessly: a MainWindow (all
// four dispatcher layers attached, exactly like cmd/garnish), a scripted
// dispatch.InputSource instead of live Ebiten devices, and the dnd trace
// collected per frame. Unit tests that call controller methods directly have
// repeatedly diverged from the live app; this harness runs the same
// UpdateRoot → DispatchFrame path the app runs, one synthetic frame at a
// time — the input-side companion of the widget-shots render harness.
// (Pixel capture is not possible under `go test` — Ebiten only reads pixels
// inside a running game frame; use the widget-shots cmd for visuals.)
type gestureHarness struct {
	t      *testing.T
	mw     *mainwindow.MainWindow
	si     *dispatch.ScriptInput
	trace  []string
	frameN int

	// onFrame, when set, runs after every frame — tests hang mid-gesture
	// assertions on it (e.g. the drop-gap preview being open while a drag
	// hovers a tree).
	onFrame func()
}

func newGestureHarness(t *testing.T, root core.Widget, w, h int) *gestureHarness {
	t.Helper()
	prevDisp := dispatch.ActiveDispatcher()
	mw := newTestWindow(t, root)
	mw.MeasureAndLayout(w, h)
	si := dispatch.NewScriptInput()
	prevIn := dispatch.SetInputSource(si)
	g := &gestureHarness{t: t, mw: mw, si: si}
	prevTrace := dnd.Trace
	dnd.Trace = func(m string) {
		g.trace = append(g.trace, m)
		t.Logf("dnd[%03d]: %s", g.frameN, m)
	}
	t.Cleanup(func() {
		dispatch.SetInputSource(prevIn)
		dnd.Trace = prevTrace
		dispatch.SetActiveDispatcher(prevDisp)
	})
	return g
}

// frame runs one full app frame: input snapshot → DispatchFrame → widget
// updates, then commits the input edges so just-pressed/released fire once.
func (g *gestureHarness) frame() {
	g.mw.UpdateRoot()
	g.frameN++
	if g.onFrame != nil {
		g.onFrame()
	}
	g.si.NextFrame()
}

// click scripts a plain click at pt: hover, press, release — the dispatcher
// synthesizes OnClick from the down/up pairing exactly as with a real mouse.
func (g *gestureHarness) click(pt render.Point) {
	g.si.MoveTo(pt.X, pt.Y)
	g.frame()
	g.si.SetButton(core.MouseButtonLeft, true)
	g.frame()
	g.si.SetButton(core.MouseButtonLeft, false)
	g.frame()
}

// drag scripts the human gesture: hover the start point, press, move to the
// end point across `steps` frames (each step within the 8px drag threshold
// of the last is fine — the TOTAL travel crosses it), release. On every
// frame the drag is active it asserts the VISIBLE contract: the user must
// be able to see something — a cursor ghost or the target's inline
// insertion preview. A drag that mutates the model invisibly still reads
// as "nothing happened" and fails here.
func (g *gestureHarness) drag(from, to render.Point, steps int) {
	g.t.Helper()
	g.si.MoveTo(from.X, from.Y)
	g.frame()
	g.si.SetButton(core.MouseButtonLeft, true)
	g.frame()
	for i := 1; i <= steps; i++ {
		g.si.MoveTo(from.X+(to.X-from.X)*i/steps, from.Y+(to.Y-from.Y)*i/steps)
		g.frame()
		g.assertDragVisible()
	}
	g.si.SetButton(core.MouseButtonLeft, false)
	g.frame()
}

// assertDragVisible fails the test if a drag is active with no visible
// affordance this frame. It checks the drag layer and the captured widget:
// palette drags run through the DragController, canvas moves hold mouse
// capture on the canvas — both must honour the same visible-cue contract,
// or an invisible drag reads as "nothing happened" and fails here.
func (g *gestureHarness) assertDragVisible() {
	g.t.Helper()
	if c, ok := g.mw.Dispatcher().DragLayer().(*dnd.DragController); ok && c.Active() {
		if !c.DragFeedbackVisible() {
			g.t.Errorf("frame %d: drag active but INVISIBLE — no ghost and no target preview (payload %v)",
				g.frameN, c.PayloadVal())
		}
		return
	}
	// A canvas move bypasses the controller: the canvas captures the mouse
	// for the gesture, so ask whoever holds capture through the shared cue
	// interface. A broken DragFeedback (always invisible mid-drag) must fail
	// here — proved by a mutant test.
	if cap := dispatch.Captured(); cap != nil {
		if fb, ok := cap.(interface{ DragFeedback() (bool, bool) }); ok {
			if active, visible := fb.DragFeedback(); active && !visible {
				g.t.Errorf("frame %d: move drag active but INVISIBLE — no inline preview and no slot outline", g.frameN)
			}
		}
	}
}
