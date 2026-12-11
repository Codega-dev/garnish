package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/render"
)

// TestOpenBindingWizard_TreeOpens drives openBindingWizard for a Tree exactly
// as the right-click "Configure data…" item does, and confirms it runs to
// completion (reaches modal.Show) without panicking. Complements the canvas-side
// TestContextMenu_ConfigureDataForBindable.
func TestOpenBindingWizard_TreeOpens(t *testing.T) {
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	defer dispatch.SetActiveDispatcher(prev)

	d := newTestDesigner(t)
	d.Layout(render.Rect{X: 0, Y: 0, W: 1400, H: 900})

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid"})
	d.canvas = widgets.NewCanvas(d.registry, doc, func(string) {}, func() {})

	// The "Configure data…" path. A panic here (no recover in the event loop)
	// is the "nothing happens" the user reports.
	d.openBindingWizard("grid")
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
