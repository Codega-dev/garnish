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
	ObjectivesLoading := inputs.NewCard("ObjectivesLoading")
	ObjectivesLoading.SetHeadline("Loading objectives…")
	ObjectivesLoading.SetSupporting("Fetching the live objectives from the server.")
	objectives.AddChild(ObjectivesLoading)
	ObjectivesEmpty := inputs.NewCard("ObjectivesEmpty")
	ObjectivesEmpty.SetVisible(false)
	ObjectivesEmpty.SetHeadline("No objectives yet")
	ObjectivesEmpty.SetSupporting("Converge the Objective kind and wire a reader — each objective lands here as a card with a chart and a goal line.")
	objectives.AddChild(ObjectivesEmpty)
	ObjectivesError := inputs.NewContainer("ObjectivesError")
	ObjectivesError.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ObjectivesError.SetVisible(false)
	ObjectivesErrorCard := inputs.NewCard("ObjectivesErrorCard")
	ObjectivesErrorCard.SetHeadline("Objectives could not be loaded")
	ObjectivesErrorCard.SetSupporting("The server could not be reached or refused the request. Check the connection and sign-in, then retry.")
	ObjectivesError.AddChild(ObjectivesErrorCard)
	ObjectivesRetry := inputs.NewButton("ObjectivesRetry", "Retry")
	ObjectivesError.AddChild(ObjectivesRetry)
	objectives.AddChild(ObjectivesError)
	ObjectivesCards := inputs.NewContainer("ObjectivesCards")
	ObjectivesCards.SetLayout(layout.NewGridLayout(2, theme.Active().Tokens.Space(theme.GapUnitDefault), theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ObjectivesCards.SetVisible(false)
	ObjectivesCards.OverflowY = inputs.OverflowAuto
	ObjectivesCards.SetStretch(1, 1)
	objectives.AddChild(ObjectivesCards)

	// Wires
	ObjectivesRetry.SubscribeClicked(func() { objectives.retry() })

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

// objectivesPageSize is the page size every load requests; further pages
// are requested until one comes back short.
const objectivesPageSize = 100

// bindData wires this page's dataset to its card host — the same GraphQL
// client the bugs page uses (dataset plus bindData), ordered missed,
// active, met. Build() shows the declared loading state until the first load
// finishes: wireCards hides it on success and showLoadError hides it on
// failure, and it stays hidden afterwards, including during a Retry or a
// change-driven reload. The host hides itself until a load succeeds, so a
// failed load shows the error state with Retry and only a successful load
// with no rows shows the empty state.
//
// A load pages through the source until a page comes back short; only one
// load runs at a time (the source keeps a single paging cursor), and a
// change announced meanwhile abandons the load in flight and starts one
// from the top on the next frame, so a burst costs one refresh. The watch
// runs under a context cancelled when the page is unmounted, and polling
// stops then.
func (objectives *Objectives) bindData() {
	cfg := appsettings.Load()

	host := objectives.cardsHost()
	if host == nil {
		return
	}
	host.SetVisible(false)

	fields := gqlsource.FieldsFromNames(ObjectivesListDataset.Fields())
	src := gqlsource.NewFromDataset(cfg.ServerURL, cfg.DataToken(), ObjectivesListDataset, fields)
	src.SetAPIKeyFn(func() string { return appsettings.Load().DataToken() })
	src.SetAuthFailFn(authstate.Fail)

	var (
		loading bool // a paged load is in flight
		changed bool // a change arrived since the last load started
		closed  bool // the page was unmounted
		cancel  context.CancelFunc
		unsub   func()
	)
	var load func()
	var step func(offset int, acc []Objective)
	load = func() {
		if closed || loading {
			return
		}
		loading, changed = true, false
		step(0, nil)
	}
	step = func(offset int, acc []Objective) {
		src.Page("", offset, objectivesPageSize, func(page inputs.Page, err error) {
			if closed {
				loading = false
				return
			}
			if changed {
				// Stale: drop it; the next frame restarts from the top.
				loading = false
				return
			}
			if err != nil {
				loading = false
				objectives.showLoadError()
				return
			}
			for _, item := range page.Items {
				if id := string(item.Key); id != "" {
					acc = append(acc, objectiveFromRecord(id, item.Record))
				}
			}
			if len(page.Items) < objectivesPageSize {
				loading = false
				objectives.wireCards(acc)
				return
			}
			step(offset+len(page.Items), acc)
		})
	}
	objectives.reload = func() {
		changed = false
		load()
	}
	unsub = src.Changes().Subscribe(func(inputs.Change) { changed = true })

	host.OnUpdate = func() {
		if closed {
			return
		}
		src.Poll()
		if changed && !loading {
			load()
		}
	}
	host.OnAppear = func() {
		if closed {
			return
		}
		// Activate queues a reload for the first load this appearance is
		// about to start; deliver it now so it does not read as a change.
		src.Activate()
		src.Poll()
		if cancel == nil {
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.Background())
			watch := objectives.watch
			if watch == nil {
				watch = func(ctx context.Context, s *gqlsource.Source) { s.Watch(ctx) }
			}
			go watch(ctx, src)
		}
		load()
	}
	host.OnUnmount = func() {
		closed = true
		host.OnUpdate = nil
		if cancel != nil {
			cancel()
		}
		if unsub != nil {
			unsub()
		}
	}
}
