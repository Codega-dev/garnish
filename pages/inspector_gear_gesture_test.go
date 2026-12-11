package pages

import (
	"strconv"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// gearHarness boots a real Designer with the Inspector tab open, driven through
// the real frame loop — UpdateRoot (dispatch) then Draw, in that order, exactly
// like cmd/garnish's Update/Draw. Drawing matters: a scrolling Container re-runs
// its own Layout inside Draw, and that is the only thing that re-positions the
// inspector's rows after a selection change (the app calls MeasureAndLayout on
// window resize only). A harness that force-relayouts instead would test a
// frame ordering the app never has.
type gearHarness struct {
	t    *testing.T
	d    *Designer
	g    *gestureHarness
	surf canvas.Surface
}

func newGearHarness(t *testing.T) *gearHarness {
	t.Helper()
	// The draw path reads the scrollbar style table; the zero theme has none.
	theme.SetTheme(themes.Light())
	d := newTestDesigner(t)
	g := newGestureHarness(t, d, 1400, 900)

	tabs, _ := core.FindByID(d, "canvas-page-side-tabs").(*inputs.TabView)
	if tabs == nil {
		t.Fatal("designer has no side tab view")
	}
	// Select the Inspector tab by label, not rail index — the rail order
	// is user-editable (the designer dogfoods its own tab reorder), so a
	// hardcoded index breaks the moment someone rearranges the side tabs.
	selected := false
	for i := 0; i < tabs.RailLen(); i++ {
		if btn := tabs.HeaderButton(i); btn != nil && btn.Label.Text == "Inspector" {
			tabs.Select(i)
			selected = true
			break
		}
	}
	if !selected {
		t.Fatal("designer side tabs have no Inspector tab")
	}

	return &gearHarness{t: t, d: d, g: g, surf: core.NewOffscreenSurface(1400, 900)}
}

// frame runs one app frame: dispatch, then paint, then commit the scripted
// input edges so just-pressed/released fire once.
func (h *gearHarness) frame() {
	h.g.mw.UpdateRoot()
	h.g.frameN++
	h.g.mw.Root.Draw(h.surf)
	h.g.mw.Dispatcher().DrawOverlays(h.surf)
	h.g.si.NextFrame()
}

// selectTree puts a Tree on the canvas and selects it, leaving the inspector
// painted for that selection — the state the user's gear click starts from.
func (h *gearHarness) selectTree() {
	h.t.Helper()
	doc := h.d.canvas.Doc()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	h.d.canvas.Reset(doc)
	h.frame()
	h.d.canvas.SelectNode("grid")
	h.frame()
}

func (h *gearHarness) gear() *inputs.Button {
	h.t.Helper()
	b, _ := core.FindByID(h.d.inspectorChrome, "Button2").(*inputs.Button)
	if b == nil {
		h.t.Fatal("inspector header has no gear button (Button2)")
	}
	return b
}

// TestInspectorGear_ClickOpensWizard_RealLoop is the live gesture: select a
// widget on the canvas, then click the inspector header's gear. Nothing between
// the selection and the click re-runs a top-level layout, so the gear's bounds
// at press time are whatever the last paint left — the same pixels the user is
// aiming at.
func TestInspectorGear_ClickOpensWizard_RealLoop(t *testing.T) {
	h := newGearHarness(t)
	h.selectTree()

	gear := h.gear()
	if !gear.Base().IsVisible() {
		t.Fatal("gear hidden for a Tree selection — refreshHeader's show rule")
	}
	b := gear.Bounds()
	if b.W <= 0 || b.H <= 0 {
		t.Fatalf("the gear the user can see has no clickable bounds: %+v", b)
	}
	pt := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}

	h.g.si.MoveTo(pt.X, pt.Y)
	h.frame()
	h.g.si.SetButton(core.MouseButtonLeft, true)
	h.frame()
	h.g.si.SetButton(core.MouseButtonLeft, false)
	h.frame()

	if dispatch.Captured() == nil {
		t.Fatal("gear click did not open the configure-data wizard")
	}
}

// TestInspectorGear_ClickWithHandDrift_RealLoop is the regression for "clicking
// the gear rarely opens the dialog the first time — I click until I get lucky".
// A hand drifts a few pixels between press and release; both still land on the
// 36px gear, which every desktop toolkit calls a click. The dispatcher used to
// require the cursor to stay within 5px of the press, and cursor positions are
// PHYSICAL pixels — at 200% display scale that budget is ~2 logical pixels of
// hand movement, so ordinary clicks vanished at random.
func TestInspectorGear_ClickWithHandDrift_RealLoop(t *testing.T) {
	for _, drift := range []int{0, 4, 6, 10, 16} {
		t.Run("drift="+strconv.Itoa(drift), func(t *testing.T) {
			h := newGearHarness(t)
			h.selectTree()

			b := h.gear().Bounds()
			pt := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
			rel := render.Point{X: pt.X + drift, Y: pt.Y}
			if !b.ContainsPoint(rel) {
				t.Fatalf("test drift %dpx leaves the %dx%d gear — not a click by any rule", drift, b.W, b.H)
			}

			h.g.si.MoveTo(pt.X, pt.Y)
			h.frame()
			h.g.si.SetButton(core.MouseButtonLeft, true)
			h.frame()
			h.g.si.MoveTo(rel.X, rel.Y)
			h.frame()
			h.g.si.SetButton(core.MouseButtonLeft, false)
			h.frame()

			if dispatch.Captured() == nil {
				t.Errorf("press and release both inside the %dx%d gear (%dpx drift) did not click",
					b.W, b.H, drift)
			}
		})
	}
}

// TestInspectorGear_ClickAfterReselect_RealLoop walks the selection sequence
// that toggles the gear's visibility: a widget with no editable collection (the
// gear hides, and its bounds collapse to zero) and then a Tree (the gear shows
// again). The re-shown gear must be clickable, not still parked at its
// collapsed rect.
func TestInspectorGear_ClickAfterReselect_RealLoop(t *testing.T) {
	h := newGearHarness(t)

	doc := h.d.canvas.Doc()
	doc.AddChild("root", models.NodeJSON{Type: "Separator", ID: "sep"})
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	h.d.canvas.Reset(doc)
	h.frame()

	h.d.canvas.SelectNode("sep") // no collection → gear hides
	h.frame()
	h.d.canvas.SelectNode("grid") // gear shows again
	h.frame()

	gear := h.gear()
	b := gear.Bounds()
	if b.W <= 0 || b.H <= 0 {
		t.Fatalf("re-shown gear has no clickable bounds: %+v", b)
	}
	pt := render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}

	h.g.si.MoveTo(pt.X, pt.Y)
	h.frame()
	h.g.si.SetButton(core.MouseButtonLeft, true)
	h.frame()
	h.g.si.SetButton(core.MouseButtonLeft, false)
	h.frame()

	if dispatch.Captured() == nil {
		t.Fatalf("gear click after re-show did not open the wizard (bounds %+v)", gear.Bounds())
	}
}
