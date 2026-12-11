//go:build shots

package pages

import (
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
)

// umlShotDoc builds a doc with a table-bound Diagram plus its dataset and
// sample rows, so the Preview shot stamps classes and associations offline.
func umlShotDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Diagram", ID: "diagram"})
	doc.Datasets = []models.Dataset{{
		Name:   "diagram",
		Target: "diagram",
		Op:     ops.TableQuery{Field: "classes"},
		UML: &models.UMLSpec{
			ClassField: "name", AttrsField: "attrs", PackageField: "pkg",
		},
		UMLEdges: &models.UMLEdge{
			Table: "associations", FromField: "from", ToField: "to",
			KindField: "kind",
			SampleRows: []map[string]any{
				{"id": "e1", "from": "a", "to": "b", "kind": "association"},
			},
		},
		SampleRows: []map[string]any{
			{"id": "a", "name": "Order", "attrs": []any{"id", "total"}, "pkg": "shop"},
			{"id": "b", "name": "Customer", "attrs": []any{"id"}},
		},
	}}
	return doc
}

// umlShotContext wires the binding dialog to doc with the same closures the
// Designer supplies, minus the canvas/dialog side effects.
func umlShotContext(doc *models.Document) bindingContext {
	return bindingContext{
		doc:         func() *models.Document { return doc },
		tables:      func() []string { return []string{"classes", "associations", "tickets"} },
		columnsFor:  func(table string) []string { return columnNames(shotSchemaMeta(table)) },
		columnsMeta: shotSchemaMeta,
		commit:      func() {},
	}
}

// ConfigureUmlShot stages the binding dialog with the diagram target: a
// diagram bound to classes with an associations table — no server, no
// designer. The rail reads Source · Filter · Bind with the diagram's
// subtitles.
func ConfigureUmlShot() core.Widget {
	doc := umlShotDoc()
	ct := NewConfigureData()
	ct.SetTarget(TargetDiagram)
	ct.Configure("diagram", umlShotContext(doc))
	return ct
}

// ConfigureUmlShotClasses is ConfigureUmlShot advanced to the Bind step, so
// the shot captures the class slots and the associations.
func ConfigureUmlShotClasses() core.Widget {
	ct := ConfigureUmlShot().(*ConfigureData)
	ct.showStep(StepBind)
	return ct
}

// ConfigureUmlShotAssociations is ConfigureUmlShot advanced to the Filter
// step (kept under its pre-rail name for the shot table).
func ConfigureUmlShotAssociations() core.Widget {
	ct := ConfigureUmlShot().(*ConfigureData)
	ct.showStep(StepFilter)
	return ct
}
