package pages

import (
	"context"
	"sort"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"

	garnishcards "example.com/garnish/cards"
)

// Objectives is the root widget defined by objectives.glimmer.go. Build() (in
// that file) lays out the initial child tree; add any extra setup below.
type Objectives struct {
	*core.BaseWidget

	// OnOpen fires with the objective id when a card is clicked. It is the
	// page's "open the ticket" route: the bugs page hands a row key to the
	// detail widget's record scope, and this page hands the card's key to
	// whoever owns the ticket surface. Nil means no route is wired yet.
	OnOpen func(id string)

	// cards is the sorted objectives the card host stamps.
	cards *inputs.SliceSource[Objective]

	// reload starts a load from the top unless one is in flight; bindData
	// installs it and the Retry button runs it.
	reload func()

	// watch runs the source's change subscription until ctx ends. Nil runs
	// the source's own Watch; tests replace it to observe the context.
	watch func(ctx context.Context, src *gqlsource.Source)
}

// Objective is one row of the objectives table: an Objective ticket kind
// whose samples live in the objectiveSamplesSeries series. Current is the
// materialized last sample so the card and the state flip need no join;
// nil means no sample has landed yet and no transition may fire.
type Objective struct {
	ID          string
	Title       string
	Description string
	Metric      string
	Target      float64
	Direction   string
	Span        string
	Current     *float64
	State       string
	Children    int
}

// ObjectiveSeriesQueryField is the GraphQL series field the per-card chart
// binds to. The codegen server derives it from `series ObjectiveSamples`
// via the lowerFirst(Name)+Series rule.
const ObjectiveSeriesQueryField = "objectiveSamplesSeries"

// NewObjectives constructs an Objectives: seeds the base widget, runs Build()
// to install the designer-defined layout, then performs any further wiring.
func NewObjectives() *Objectives {
	objectives := &Objectives{BaseWidget: core.NewBaseWidget("objectives")}
	objectives.Hints.StretchH, objectives.Hints.StretchV = 1, 1
	objectives.Build()
	objectives.bindCards()
	return objectives
}

// openObjective routes a card click the same way the bugs page opens a
// ticket: it carries the row's key, not the whole payload, to the ticket
// surface. The bugs page hands the key to the detail widget's record scope;
// this page hands it to OnOpen, which the shell wires to its ticket opener.
func (o *Objectives) openObjective(id string) {
	if o == nil || id == "" || o.OnOpen == nil {
		return
	}
	o.OnOpen(id)
}

// cardsHost is the vertical list host Build() declares. Cards are added at
// wire time from data and the host hides itself when empty, per the
// "glimmer file declares all" rule.
func (o *Objectives) cardsHost() *inputs.Container {
	host, _ := core.FindByID(o, "ObjectivesCards").(*inputs.Container)
	return host
}

// bindCards stamps the card host through SetSource: one ObjectiveCard per
// sorted objective, filled from the row's key. The row template is its own
// card with its own .glimmer.go; the list itself stays designer-hidden.
func (o *Objectives) bindCards() {
	host := o.cardsHost()
	if host == nil {
		return
	}
	o.cards = &inputs.SliceSource[Objective]{
		Key: func(obj Objective) inputs.RowKey { return inputs.RowKey(obj.ID) },
		Row: func(obj Objective) inputs.Row {
			return inputs.Row{Key: inputs.RowKey(obj.ID), Label: objectiveCardTitle(obj)}
		},
	}
	host.SetSource(o.cards, func() (core.Widget, func(data.Row)) {
		card := garnishcards.NewObjectiveCard()
		return card, func(r data.Row) { o.fillObjectiveCard(card, string(r.Key)) }
	})
}

// retry runs the load again; the Retry button of the error state calls it.
func (o *Objectives) retry() {
	if o != nil && o.reload != nil {
		o.reload()
	}
}

// showLoadError shows the declared error state and hides the empty and
// loading states: a failed load says nothing about whether there are
// objectives. Cards already stamped from an earlier load stay as they were.
func (o *Objectives) showLoadError() {
	o.setLoadingShown(false)
	o.setErrorShown(true)
	if empty, _ := core.FindByID(o, "ObjectivesEmpty").(*inputs.Card); empty != nil {
		empty.SetVisible(!o.errorShown())
	}
}

// errorShown reports whether the declared error state is showing.
func (o *Objectives) errorShown() bool {
	errBox, _ := core.FindByID(o, "ObjectivesError").(*inputs.Container)
	return errBox != nil && errBox.IsVisible()
}

// setErrorShown shows or hides the declared error state.
func (o *Objectives) setErrorShown(shown bool) {
	if errBox, _ := core.FindByID(o, "ObjectivesError").(*inputs.Container); errBox != nil {
		errBox.SetVisible(shown)
	}
}

// setLoadingShown shows or hides the declared loading state.
func (o *Objectives) setLoadingShown(shown bool) {
	if loading, _ := core.FindByID(o, "ObjectivesLoading").(*inputs.Card); loading != nil {
		loading.SetVisible(shown)
	}
}

// wireCards hands the sorted list to the stamped host, ordered missed, active, met.
// It is called only for a successful load, so it also hides the error state
// and the loading state (whether or not there are rows to show).
// It is the objectives-wire half of the page: Build() declares the host,
// a loading state and an empty-state note, this hands the sorted rows to
// the stamped host, shows the note when there is nothing to show, and hides
// the host then so the page still paints instead of going blank.
func (o *Objectives) wireCards(objs []Objective) {
	host := o.cardsHost()
	if host == nil {
		return
	}
	empty, _ := core.FindByID(o, "ObjectivesEmpty").(*inputs.Card)
	o.setLoadingShown(false)
	o.setErrorShown(false)
	sorted := append([]Objective(nil), objs...)
	sortObjectives(sorted)
	showCards := len(sorted) > 0
	host.SetVisible(showCards)
	if empty != nil {
		empty.SetVisible(!showCards)
	}
	if o.cards != nil {
		o.cards.Items = sorted
		o.cards.Reload()
	}
}

// sortObjectives orders cards missed first, then active, then met; anything
// else sorts after the three known states, by title within a state so the
// order is stable.
func sortObjectives(objs []Objective) {
	rank := map[string]int{"missed": 0, "active": 1, "met": 2}
	sort.SliceStable(objs, func(i, j int) bool {
		ri, ok := rank[objs[i].State]
		if !ok {
			ri = 3
		}
		rj, ok := rank[objs[j].State]
		if !ok {
			rj = 3
		}
		if ri != rj {
			return ri < rj
		}
		if objs[i].Title != objs[j].Title {
			return objs[i].Title < objs[j].Title
		}
		return objs[i].ID < objs[j].ID
	})
}

// fillObjectiveCard stamps one ObjectiveCard for obj: title, description,
// value against target, children count, and a samples chart with a goal
// line at the target. Presentation (border token, em-dash gap, goal rule)
// is the widget's; this only carries the row's key, not its payload, to
// the ticket surface via onOpen.
func (o *Objectives) fillObjectiveCard(card *garnishcards.ObjectiveCard, id string) {
	if card == nil || o == nil || o.cards == nil {
		return
	}
	var obj Objective
	found := false
	for _, item := range o.cards.Items {
		if item.ID == id {
			obj = item
			found = true
			break
		}
	}
	if !found {
		return
	}
	card.SetTitle(objectiveCardTitle(obj))
	card.SetDescription(obj.Description)
	card.SetValue(obj.Current, obj.Target)
	card.SetChildren(obj.Children)
	card.SetState(obj.State)
	card.SetMetric(obj.Metric)
	cfg := appsettings.Load()
	card.BindSamples(cfg.ServerURL, cfg.DataToken(), ObjectiveSeriesQueryField, obj.ID, obj.Span, obj.Target)
	card.BindFunnel(cfg.ServerURL, cfg.DataToken(), "bugs")
	card.OnOpen = func() { o.openObjective(id) }
}

// objectiveCardTitle is the card's headline: the title when there is one,
// otherwise the id so a row with no title still reads as something.
func objectiveCardTitle(obj Objective) string {
	if obj.Title != "" {
		return obj.Title
	}
	return "Objective " + obj.ID
}

// objectiveFromRecord reads one objectives row off the table source. The row
// is the authority, the same way the bugs table row is for the bugs detail:
// title, description, the typed fields, and the state label.
func objectiveFromRecord(id string, record map[string]any) Objective {
	obj := Objective{ID: id, Direction: "above", Span: "7d"}
	if v, _ := record["title"].(string); v != "" {
		obj.Title = v
	}
	if v, _ := record["description"].(string); v != "" {
		obj.Description = v
	}
	if v, _ := record["metric"].(string); v != "" {
		obj.Metric = v
	}
	if v, ok := record["target"].(float64); ok {
		obj.Target = v
	}
	if v, _ := record["direction"].(string); v != "" {
		obj.Direction = v
	}
	if v, _ := record["span"].(string); v != "" {
		obj.Span = v
	}
	switch v := record["current"].(type) {
	case float64:
		obj.Current = &v
	case float32:
		f := float64(v)
		obj.Current = &f
	case int:
		f := float64(v)
		obj.Current = &f
	}
	obj.State = objectiveStateOf(record)
	return obj
}

// objectiveStateOf reads the workflow state label off a row, tolerating the
// shapes the table source produces: a joined "state.name", a bare "state"
// string, or a map carrying "name".
func objectiveStateOf(record map[string]any) string {
	if v, _ := record["state.name"].(string); v != "" {
		return v
	}
	switch v := record["state"].(type) {
	case string:
		return v
	case map[string]any:
		if name, _ := v["name"].(string); name != "" {
			return name
		}
	}
	if v, _ := record["status"].(string); v != "" {
		return v
	}
	return ""
}
