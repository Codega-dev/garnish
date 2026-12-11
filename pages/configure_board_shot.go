//go:build shots

package pages

import (
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
)

// boardShotDoc builds a doc with a table-bound Kanban plus its dataset and
// sample rows, so the Preview shot stamps a populated board offline.
func boardShotDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Kanban", ID: "board"})
	doc.Datasets = []models.Dataset{{
		Name:   "board",
		Target: "board",
		Op:     ops.TableQuery{Field: "tickets"},
		SampleRows: []map[string]any{
			{"id": "t1", "title": "Fix login", "state": "open"},
			{"id": "t2", "title": "Write docs", "state": "closed"},
		},
	}}
	return doc
}

// boardShotContext wires the binding dialog to doc with the same closures
// the Designer supplies, minus the canvas/dialog side effects.
func boardShotContext(doc *models.Document) bindingContext {
	return bindingContext{
		doc:         func() *models.Document { return doc },
		tables:      func() []string { return []string{"tickets", "users", "groups", "workflowStates"} },
		columnsFor:  func(table string) []string { return columnNames(shotSchemaMeta(table)) },
		columnsMeta: shotSchemaMeta,
		commit:      func() {},
	}
}

// ConfigureBoardShot stages the binding dialog with the board target the way
// the widget-shots harness needs it: a board bound to tickets, slots seeded
// and lanes derived from the state enum on Configure — no server, no
// designer. The rail reads Source · Filter · Bind · Actions with the board's
// subtitles.
func ConfigureBoardShot() core.Widget {
	doc := boardShotDoc()
	ct := NewConfigureData()
	ct.SetTarget(TargetBoard)
	ct.Configure("board", boardShotContext(doc))
	return ct
}

// ConfigureBoardShotCards is ConfigureBoardShot advanced to the Bind step,
// so the shot captures the slot rows over the tickets fields plus the
// derived lane list with its titles.
func ConfigureBoardShotCards() core.Widget {
	ct := ConfigureBoardShot().(*ConfigureData)
	ct.showStep(StepBind)
	return ct
}

// ConfigureBoardShotMoves is ConfigureBoardShot advanced to the Actions step,
// so the shot captures the persistence picker with its three options.
func ConfigureBoardShotMoves() core.Widget {
	ct := ConfigureBoardShot().(*ConfigureData)
	ct.showStep(StepActions)
	return ct
}
