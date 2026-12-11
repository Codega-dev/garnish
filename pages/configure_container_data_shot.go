//go:build shots

package pages

import (
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
)

// shotRowWidgets is the canned Step-2 catalogue the container shots bind
// against: a text card, a numeric badge, and a toggle. Against the tickets
// schema (shotSchemaMeta) the text and numeric widgets are compatible and the
// toggle is not — tickets has no bool column — so the shots capture the
// compat filter with something kept and something cut.
func shotRowWidgets() []rowWidgetChoice {
	return []rowWidgetChoice{
		{Type: "CountBadge", InputType: "int"},
		{Type: "TextCard", InputType: "string"},
		{Type: "Toggle", InputType: "bool"},
	}
}

// containerShotDoc builds a doc with a bound container: a "cards" Container
// whose template child holds a bindable Label, plus its dataset.
func containerShotDoc() *models.Document {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "cards", Children: []models.NodeJSON{
		{Type: "Container", ID: "card", Children: []models.NodeJSON{
			{Type: "Label", ID: "card-title"},
		}},
	}})
	doc.Datasets = []models.Dataset{{
		Name:   "cards",
		Target: "cards",
		Op:     ops.TableQuery{Field: "tickets"},
		ItemBindings: []models.RecordFieldBinding{
			{Target: "card-title", Column: "title"},
		},
	}}
	return doc
}

// containerShellContext wires the one dialog to doc for the container shots,
// with the same closures the Designer supplies minus the canvas side effects.
func containerShellContext(doc *models.Document) bindingContext {
	return bindingContext{
		doc:         func() *models.Document { return doc },
		tables:      func() []string { return []string{"tickets", "users", "groups", "workflowStates"} },
		columnsFor:  func(table string) []string { return columnNames(shotSchemaMeta(table)) },
		columnsMeta: shotSchemaMeta,
		template:    func() (ids, labels []string) { return nil, nil },
		rowWidgets:  shotRowWidgets,
		kind:        bindItems,
		commit:      func() {},
	}
}

// ConfigureContainerDataShot builds the container binding dialog populated
// the way the widget-shots harness needs it: a container bound to tickets
// with one field bound, fed by the canned offline schema — no server, no
// designer. The shell serves the container target now; the wizard is gone.
func ConfigureContainerDataShot() core.Widget {
	doc := containerShotDoc()
	ct := NewConfigureBinding()
	ct.SetTarget(TargetContainer)
	ct.Configure("cards", containerShellContext(doc))
	return ct
}

// ConfigureContainerDataShotWidget is ConfigureContainerDataShot advanced to
// the Bind step, so the shot captures the compat-filtered row-widget combo.
func ConfigureContainerDataShotWidget() core.Widget {
	cc := ConfigureContainerDataShot().(*ConfigureBinding)
	cc.showStep("Bind")
	return cc
}

// DataSourcePickerShot builds the shared source picker seeded the way a
// wizard shows it: a bound table selected, function discovery offering two
// sources. Used by the shots harness to eyeball the extracted step on its own.
func DataSourcePickerShot() core.Widget {
	p := NewDataSourcePicker()
	p.SetTables([]string{"tickets", "users", "groups"}, "tickets")
	p.SetKind(DataSourceTable)
	p.SetFuncSources([]models.FuncSource{
		{Recv: "Variants", Name: "FieldsSource"},
		{Recv: "Variants", Name: "StyleSource"},
	}, -1)
	p.SetHint("One row stamps one widget — pick where the rows come from, then which widget shows them.")
	return p
}
