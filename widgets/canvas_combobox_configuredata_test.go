package widgets

import (
	"testing"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/render"
)

// TestComboBox_RightClickOpensConfigureData is the end-to-end proof of the
// user-facing ask: right-clicking a ComboBox on the design canvas offers
// "Configure data…" and opening it launches the binding wizard for that combo —
// the same affordance the Tree family gets. Unlike the direct handleContextMenu
// unit test, this drives a real right-click through the dispatcher so the whole
// hit-test → OnContextMenu bubble → handleContextMenu routing over the live
// (interactive) ComboBox widget is exercised — the path the direct-call tests
// skip.
func TestComboBox_RightClickOpensConfigureData(t *testing.T) {
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prev)
	d := dispatch.ActiveDispatcher()

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "combo"})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	opened := ""
	c.OpenBindingWizard = func(id string) { opened = id }
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 300})

	cn := c.FindCanvasNode("combo")
	if cn == nil {
		t.Fatal("ComboBox CanvasNode missing after Reset/Layout")
	}
	b := cn.Bounds()
	if b.W <= 0 || b.H <= 0 {
		t.Fatalf("ComboBox laid out with empty bounds %+v — can't right-click it", b)
	}
	// Right-click the middle of the combo, through the dispatcher, exactly like a
	// user would.
	pt := render.ScreenPoint{X: b.X + b.W/2, Y: b.Y + b.H/2}
	d.SimulateClick(c, core.MouseButtonRight, pt, 0, time.Now())

	click := configureDataItem(t, c)
	if click == nil {
		t.Fatal("right-clicking a ComboBox on the canvas did not offer 'Configure data…'")
	}
	click()
	if opened != "combo" {
		t.Fatalf("'Configure data…' opened %q, want combo", opened)
	}
}
