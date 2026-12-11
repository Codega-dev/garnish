package cards

import (
	"fmt"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/views"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

func init() {
	// The card's bindable scalar is its title: a column bound to the card
	// populates the headline, the way a column bound to the Bug's heading
	// populates it. Without this the container wizard's Widget step never
	// offers ObjectiveCard as a row template.
	catalog.DeclareRecordInput("ObjectiveCard", catalog.BindInput{
		Field: "title", Type: "string", Setter: "SetTitle",
	})
}

// ObjectiveValueText renders current against target for a value label. It
// delegates to the served-display contract so compiled and served cards
// stay letter-identical; it is also the GoName the value-function registry
// resolves "objectiveValueText" through for emitted bindings.
func ObjectiveValueText(current, target string) string {
	return views.ValueText(current, target)
}

// ObjectiveCard is one row of the Objectives page: a ticket's title and
// description, its current value against the target, its open-children
// count, and a chart of its samples with the target drawn as a goal line.
// The card border follows the workflow state, and clicking the card opens
// the ticket through OnOpen.
//
// The chrome is defined in objective_card.glimmer.go (Build). The samples
// chart's query, series source, and goal-line layer are bound per objective
// with BindSamples, since they need the row's metric, span, and target —
// none of which the designer can preview without a live series.
//
// **invariant:** every resolved control is nil-tolerated. Build is
// designer-editable, so a renamed or deleted control degrades to a card
// that simply lacks that piece rather than a panic on the objectives path.
// **invariant:** no colour reaches the card except through a theme token:
// the state border is token-derived and the goal line paints in
// ThresholdLine, taking no colour slot.
type ObjectiveCard struct {
	*core.BaseWidget

	// OnOpen fires when the card is clicked. It is the page's "open the
	// ticket" route: the host sets it per row to carry that row's key to
	// the ticket surface. Nil means no route is wired yet.
	OnOpen func()

	card     *inputs.Card
	value    *inputs.Label
	children *inputs.Label
	samples  *charts.Chart
	funnel   *charts.Chart
}

// NewObjectiveCard constructs an ObjectiveCard: runs Build() to install
// the designer-defined card chrome (card body with the value and children
// labels plus the live TimeSeries samples chart and the Flow funnel chart),
// then resolves the controls the host fills and wires the click route.
//
// The charts live in Build because both constructors have a reader form:
// the card through inputs.NewCard and the charts through charts.NewChart,
// with their TimeSeries/Flow recipes applied as catalog variants. No
// child-list mutation remains here — behaviour only finds widgets by id.
func NewObjectiveCard() *ObjectiveCard {
	objectiveCard := &ObjectiveCard{BaseWidget: core.NewBaseWidget("objectiveCard")}
	objectiveCard.Build()

	objectiveCard.card, _ = core.FindByID(objectiveCard, "objective-card").(*inputs.Card)
	objectiveCard.value, _ = core.FindByID(objectiveCard, "objective-value").(*inputs.Label)
	objectiveCard.children, _ = core.FindByID(objectiveCard, "objective-children").(*inputs.Label)
	objectiveCard.samples, _ = core.FindByID(objectiveCard, "objective-samples").(*charts.Chart)
	objectiveCard.funnel, _ = core.FindByID(objectiveCard, "objective-funnel").(*charts.Chart)
	if objectiveCard.card != nil {
		objectiveCard.card.SubscribeClicked(func() { objectiveCard.open() })
	}
	return objectiveCard
}

// open routes a card click to the host's ticket opener.
func (c *ObjectiveCard) open() {
	if c == nil || c.OnOpen == nil {
		return
	}
	c.OnOpen()
}

// SetTitle fills the card headline — the only title on the card.
func (c *ObjectiveCard) SetTitle(title string) {
	if c.card != nil {
		c.card.SetHeadline(title)
	}
}

// SetDescription fills the card supporting line — the only description.
func (c *ObjectiveCard) SetDescription(text string) {
	if c.card != nil {
		c.card.SetSupporting(text)
	}
}

// SetValue fills the value label: current against target. It renders
// through the served-display contract, so compiled and served cards stay
// letter-identical; a missing current reads as an em dash rather than a
// zero that never sampled.
func (c *ObjectiveCard) SetValue(current *float64, target float64) {
	if c.value == nil {
		return
	}
	if current == nil {
		c.value.SetText(ObjectiveValueText("", databinding.FormatScalar(target)))
		return
	}
	c.value.SetText(ObjectiveValueText(databinding.FormatScalar(*current), databinding.FormatScalar(target)))
}

// SetChildren fills the children label from the ticket's subtree count.
func (c *ObjectiveCard) SetChildren(n int) {
	if c.children == nil {
		return
	}
	if n == 1 {
		c.children.SetText("1 child")
		return
	}
	c.children.SetText(fmt.Sprintf("%d children", n))
}

// SetState recolors the card border from the workflow state. Token-derived
// by construction: no raw colours reach the card.
func (c *ObjectiveCard) SetState(state string) {
	if c.card == nil {
		return
	}
	c.card.BorderColor = theme.TokenColor(borderTokenForState(state))
}

// borderTokenForState maps a workflow state to a theme token.
func borderTokenForState(state string) theme.ColorToken {
	switch state {
	case "missed":
		return theme.ColorError
	case "met":
		return theme.ColorSuccess
	case "active":
		return theme.ColorWarning
	default:
		return theme.ColorOutlineVariant
	}
}

// SetMetric names the chart: the reader whose samples it shows.
func (c *ObjectiveCard) SetMetric(metric string) {
	if c.samples != nil {
		c.samples.Title = metric
	}
}

// BindSamples binds the chart to one objective's samples with a goal line
// at the target: a line layer on the primary value column plus a
// horizontal rule layer pinned to the target, which paints in
// ThresholdLine and takes no colour slot. The average runs over the
// trailing span, filtered to this objective's samples.
func (c *ObjectiveCard) BindSamples(endpoint, apiKey, queryField, objectiveID, span string, target float64) {
	if c.samples == nil {
		return
	}
	bindSamplesChart(c.samples, endpoint, apiKey, queryField, objectiveID, span, "", target)
}

// BindFunnel binds the flow face to the ticket funnel for one
// population: a Flow chart over the source's stages-plus-links frames.
// SetSource subscribes the chart to the source's Changes and pumps its
// Poll through the chart's own Update, the same path the samples chart
// takes.
func (c *ObjectiveCard) BindFunnel(endpoint, apiKey, ticketKind string) {
	if c.funnel == nil {
		return
	}
	src := gqlsource.NewFunnelSource(gqlsource.FunnelConfig{
		Endpoint: endpoint,
		APIKey:   apiKey,
		Filter:   gqlsource.FunnelFilter{TicketKind: ticketKind},
	})
	// Six columns (chain plus the terminal stack) need horizontal room
	// more than height; the grid absorbs the width.
	c.funnel.SetFixedSize(0, theme.Active().Tokens.Space(70))
	c.funnel.SetSource(src)
}

// bindSamplesChart is the one home for the samples-chart binding both the
// card and the standalone evidence face use.
func bindSamplesChart(c *charts.Chart, endpoint, apiKey, queryField, objectiveID, span, metric string, target float64) {
	src := gqlsource.NewFrameSource(gqlsource.FrameConfig{
		SeriesConfig: gqlsource.SeriesConfig{
			Endpoint:   endpoint,
			APIKey:     apiKey,
			QueryField: queryField,
		},
	})
	query := samplesQuery(objectiveID, span, time.Now())
	if metric != "" {
		c.Title = metric
	}
	c.Query = query
	c.Layers = []charts.Layer{
		{Mark: charts.MarkLine, X: "time", Y: gqlsource.PrimaryValueColumn(query)},
		{Mark: charts.MarkRule, Value: target},
	}
	c.SetFixedSize(0, theme.Active().Tokens.Space(50))
	c.SetSource(src)
}

// samplesQuery binds a card's chart exactly like wireHealthCharts: an
// average over the trailing span, filtered to this objective's samples.
// An absent or unparsable span reads as 7 days — the same default the
// served twin (views.ParseSpan contract) documents.
func samplesQuery(objectiveID, span string, now time.Time) data.SeriesQuery {
	window, ok := views.ParseSpan(span)
	if !ok {
		window = 7 * 24 * time.Hour
	}
	return data.SeriesQuery{
		Range:     data.Range{Start: now.Add(-window), End: now},
		Bucket:    24 * time.Hour,
		Aggregate: data.AggAvg,
		Fill:      data.FillNone,
		Filter:    map[string]any{"objectiveId": map[string]any{"_eq": objectiveID}},
	}
}
