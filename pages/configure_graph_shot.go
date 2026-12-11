//go:build shots

package pages

import (
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
)

// graphShotDoc builds a doc with a table-bound Graph: a "flow" Graph whose
// template child holds a bindable Label, a nodes dataset over states, and an
// edges dataset over transitions — plus sample rows for both, so the Preview
// shot stamps and connects offline.
func graphShotDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Graph", ID: "flow", Children: []models.NodeJSON{
		{Type: "Label", ID: "flow-card"},
	}})
	doc.Datasets = []models.Dataset{{
		Name:   "flow",
		Target: "flow",
		Op:     ops.TableQuery{Field: "states"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "flow-card", Column: "title"},
		},
		Edge: &models.EdgeSource{
			Table: "transitions", FromField: "from", ToField: "to",
			LabelField: "verb",
			SampleRows: []map[string]any{
				{"id": "e1", "from": "s1", "to": "s2", "verb": "start"},
			},
		},
		SampleRows: []map[string]any{
			{"id": "s1", "title": "Open"},
			{"id": "s2", "title": "Done"},
		},
	}}
	return doc
}

// graphShotContext wires the binding dialog to doc with the same closures
// the Designer supplies, minus the canvas/dialog side effects.
func graphShotContext(doc *models.Document) bindingContext {
	return bindingContext{
		doc:         func() *models.Document { return doc },
		tables:      func() []string { return []string{"states", "transitions", "tickets"} },
		columnsFor:  func(table string) []string { return columnNames(shotSchemaMeta(table)) },
		columnsMeta: shotSchemaMeta,
		rowWidgets:  shotRowWidgets,
		commit:      func() {},
	}
}

// ConfigureGraphShot stages the binding dialog with the graph target: a graph
// bound to states with a transitions edge table — no server, no designer. The
// rail reads Source · Filter · Bind with the graph's subtitles.
func ConfigureGraphShot() core.Widget {
	doc := graphShotDoc()
	ct := NewConfigureData()
	ct.SetTarget(TargetGraph)
	ct.Configure("flow", graphShotContext(doc))
	return ct
}

// ConfigureGraphShotWidget is ConfigureGraphShot advanced to the Bind step,
// so the shot captures the node-widget picker, the pins, and the edges
// (kept under its pre-rail name for the shot table).
func ConfigureGraphShotWidget() core.Widget {
	ct := ConfigureGraphShot().(*ConfigureData)
	ct.showStep(StepBind)
	return ct
}

// ConfigureGraphShotEdges is ConfigureGraphShot advanced to the Filter step
// (kept under its pre-rail name for the shot table).
func ConfigureGraphShotEdges() core.Widget {
	ct := ConfigureGraphShot().(*ConfigureData)
	ct.showStep(StepFilter)
	return ct
}
