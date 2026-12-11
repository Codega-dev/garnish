package pages

import (
	"context"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (objectives *Objectives) Build() {
	objectives.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ObjectivesEmpty := inputs.NewCard("ObjectivesEmpty")
	ObjectivesEmpty.SetHeadline("No objectives yet")
	ObjectivesEmpty.SetSupporting("Converge the Objective kind and wire a reader — each objective lands here as a card with a chart and a goal line.")
	objectives.AddChild(ObjectivesEmpty)
	ObjectivesCards := inputs.NewContainer("ObjectivesCards")
	ObjectivesCards.SetLayout(layout.NewGridLayout(2, theme.Active().Tokens.Space(theme.GapUnitDefault), theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ObjectivesCards.SetVisible(false)
	ObjectivesCards.OverflowY = inputs.OverflowAuto
	ObjectivesCards.SetStretch(1, 1)
	objectives.AddChild(ObjectivesCards)

	objectives.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var ObjectivesListDataset = models.Dataset{
	Name:   "objectives",
	Target: "ObjectivesCards",
	Op:     ops.TableQuery{Field: "objectives"},
	Columns: []models.ColumnBinding{
		{Field: "title"},
		{Field: "description"},
		{Field: "metric"},
		{Field: "target"},
		{Field: "direction"},
		{Field: "span"},
		{Field: "current"},
		{Field: "state.name"},
	},
}

// bindData wires this page's dataset to its card host — the same GraphQL
// client the bugs page uses (dataset plus bindData), ordered missed,
// active, met. The host hides itself until the first page lands, so an
// objectives table that does not exist yet reads as an empty page rather
// than an error.
func (objectives *Objectives) bindData() {
	cfg := appsettings.Load()
	ctx := context.Background()

	host := objectives.cardsHost()
	if host == nil {
		return
	}
	host.SetVisible(false)

	fields := gqlsource.FieldsFromNames(ObjectivesListDataset.Fields())
	src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), ObjectivesListDataset, fields)
	src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	src.SetAuthFailFn(authstate.Fail)

	refresh := func() {
		src.Page("", 0, 100, func(page inputs.Page, err error) {
			if err != nil || objectives == nil {
				return
			}
			objs := make([]Objective, 0, len(page.Items))
			for _, item := range page.Items {
				id := string(item.Key)
				if id == "" {
					continue
				}
				objs = append(objs, objectiveFromRecord(id, item.Record))
			}
			objectives.wireCards(objs)
		})
	}
	host.OnUpdate = func() { src.Poll() }
	host.OnAppear = func() {
		src.Activate()
		refresh()
	}
	go src.Watch(ctx)
}
