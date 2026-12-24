package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/overlay"
	"github.com/ricochet2200/glimmer/render"
)

// TestOpenBindingWizard_TreeOpens drives openBindingWizard for a Tree exactly
// as the right-click "Configure data…" item does: the binding wizard dialog is
// open on the overlay layer and is bound to the node Grid. Complements the
// canvas-side TestContextMenu_ConfigureDataForBindable.
func TestOpenBindingWizard_TreeOpens(t *testing.T) {
	withComboLayers(t)

	d := newTestDesigner(t)
	d.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: 900})

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	d.canvas = widgets.NewCanvas(d.registry, doc, func(string) {}, func() {})

	// The "Configure data…" path. A panic here (no recover in the event loop)
	// is the "nothing happens" the user reports.
	d.openBindingWizard("grid")

	var modal *dialogs.Dialog
	for _, w := range overlay.Widgets() {
		if dl, ok := w.(*dialogs.Dialog); ok && dl.IsOpen() {
			modal = dl
		}
	}
	if modal == nil {
		t.Fatal("binding wizard dialog is not open on the overlay layer")
	}
	ct := findConfigureDataIn(modal)
	if ct == nil {
		t.Fatal("open dialog does not host the binding wizard")
	}
	if ct.nodeID != "grid" {
		t.Fatalf("binding wizard is bound to %q, want grid", ct.nodeID)
	}
}

// TestOpenBindingWizard_MissingNodeShowsNothing is the negative case: a node
// id that is not in the document opens no dialog.
func TestOpenBindingWizard_MissingNodeShowsNothing(t *testing.T) {
	withComboLayers(t)

	d := newTestDesigner(t)
	d.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: 900})

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	d.canvas = widgets.NewCanvas(d.registry, doc, func(string) {}, func() {})

	d.openBindingWizard("missing")
	if n := len(overlay.Widgets()); n != 0 {
		t.Fatalf("openBindingWizard(missing) put %d widget(s) on the overlay layer, want none", n)
	}
}

// TestOpenBindingWizard_BoundTreeOpens covers the path the unbound case skips:
// a Tree that ALREADY has a dataset + authored Columns prop, so the wizard runs
// populateTreeColumns over real node.Props["Columns"]. This is the most likely
// place a real-designer-only panic would hide.
func TestOpenBindingWizard_BoundTreeOpens(t *testing.T) {
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prev)

	d := newTestDesigner(t)
	d.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: 900})

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid", Props: map[string]interface{}{
		"Columns": []interface{}{
			map[string]interface{}{"Title": "Title", "CellType": "Label"},
			map[string]interface{}{"Title": "Status", "CellType": "Chip"},
		},
	}})
	doc.Datasets = []models.Dataset{{
		Name:    "grid",
		Target:  "grid",
		Op:      ops.TableQuery{Field: "tickets"},
		Columns: []models.ColumnBinding{{Field: "title"}, {Field: "state"}},
	}}
	d.canvas = widgets.NewCanvas(d.registry, doc, func(string) {}, func() {})

	d.openBindingWizard("grid")
}
