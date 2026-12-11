package widgets

import (
	"testing"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestButtonGroup_RightClickOpensConfigureData is the end-to-end proof of the
// rail's binding entry point: right-clicking a ButtonGroup on the design
// canvas offers "Configure data…" and opening it launches the binding wizard
// for that rail — the same affordance the Tree family and ComboBox get. It
// drives a real right-click through the dispatcher so the whole hit-test →
// OnContextMenu bubble → handleContextMenu routing over the live group is
// exercised.
func TestButtonGroup_RightClickOpensConfigureData(t *testing.T) {
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prev)
	d := dispatch.ActiveDispatcher()

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "rail", Props: map[string]interface{}{
		"members": []interface{}{
			map[string]interface{}{"Label": "Save"},
			map[string]interface{}{"Label": "Cancel"},
		},
	}})

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	opened := ""
	c.OpenBindingWizard = func(id string) { opened = id }
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 300})

	cn := c.FindCanvasNode("rail")
	if cn == nil {
		t.Fatal("ButtonGroup CanvasNode missing after Reset/Layout")
	}
	b := cn.Bounds()
	if b.W <= 0 || b.H <= 0 {
		t.Fatalf("ButtonGroup laid out with empty bounds %+v — can't right-click it", b)
	}
	// Right-click the middle of the rail, through the dispatcher, exactly like
	// a user would.
	pt := render.ScreenPoint{X: b.X + b.W/2, Y: b.Y + b.H/2}
	d.SimulateClick(c, core.MouseButtonRight, pt, 0, time.Now())

	click := configureDataItem(t, c)
	if click == nil {
		t.Fatal("right-clicking a ButtonGroup on the canvas did not offer 'Configure data…'")
	}
	click()
	if opened != "rail" {
		t.Fatalf("'Configure data…' opened %q, want rail", opened)
	}
}

// TestButtonGroup_SharedStaticListDrivesDestinations covers the manual-list
// sharing path: a rail targeted by a shared static dataset renders the
// dataset's items as its destinations (via the group's SetSource seam), so a
// rail can display the same list as its sibling selectors.
func TestButtonGroup_SharedStaticListDrivesDestinations(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "rail", Props: map[string]interface{}{
		"members": []interface{}{map[string]interface{}{"Label": "Manual"}},
	}})
	doc.Datasets = []models.Dataset{{
		Name: "kinds", StaticItems: []string{"A", "B"}, Targets: []string{"rail"},
	}}

	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 300})

	cn := c.FindCanvasNode("rail")
	if cn == nil {
		t.Fatal("ButtonGroup CanvasNode missing after Reset/Layout")
	}
	bg, ok := cn.Widget.(*inputs.ButtonGroup)
	if !ok {
		t.Fatalf("rail widget is %T, want *inputs.ButtonGroup", cn.Widget)
	}
	if got := bg.DestinationCount(); got != 2 {
		t.Fatalf("destinations = %d, want 2 (the shared list)", got)
	}
	if btn := bg.Button(0); btn == nil || btn.Text != "A" {
		t.Fatalf("destination 0 = %+v, want A", btn)
	}
}
