//go:build shots

package pages

import (
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
)

// ConfigureConditionShot builds the field-list dialog the way the
// widget-shots harness needs it: a Condition bound to tickets, fields seeded
// from the typed shot schema on Configure — no server, no designer. The
// shell serves the condition target now; the wizard is gone.
func ConfigureConditionShot() core.Widget {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Condition", ID: "cond"})
	doc.Datasets = []models.Dataset{{Name: "condFields", Target: "cond", Op: ops.TableQuery{Field: "tickets"}}}
	ct := NewConfigureBinding()
	ct.SetTarget(TargetCondition)
	ct.Configure("cond", bindingContext{
		doc:         func() *models.Document { return doc },
		tables:      func() []string { return []string{"tickets", "users"} },
		columnsFor:  func(table string) []string { return columnNames(shotSchemaMeta(table)) },
		columnsMeta: shotSchemaMeta,
		commit:      func() {},
	})
	return ct
}

// ConfigureConditionShotFields is ConfigureConditionShot advanced to the
// Fields step, so the shot captures the typed field list and the live
// Condition preview over it.
func ConfigureConditionShotFields() core.Widget {
	ct := ConfigureConditionShot().(*ConfigureBinding)
	ct.showStep("Fields")
	return ct
}
