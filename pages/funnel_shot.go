//go:build shots

package pages

import (
	"math"
	"time"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/theme"
)

// funnelShotStages mirrors a live bugs funnel: stage names in workflow
// order with current inventory. Dwell is finite on a few stages so the
// shot exercises dwell labels; untouched stages carry NaN, which the
// chart renders as a gap rather than a zero.
func funnelShotFrame() data.Frame {
	stages := []string{"detected", "confirmed", "fix_proposed", "fix_approved", "applied", "implemented", "dismissed", "auto_resolved", "changes_requested", "withdrawn"}
	counts := []float64{16, 227, 22, 0, 25, 4, 26, 53, 0, 0}
	dwells := []float64{math.NaN(), 3600 * 30, 3600 * 5, math.NaN(), 3600 * 51, 3600 * 12, math.NaN(), math.NaN(), math.NaN(), math.NaN()}
	return data.NewFrame("funnel",
		data.StringField("stage", stages),
		data.NumberField("count", counts),
		data.NumberField("avgSecs", dwells),
	)
}

// FunnelChartShot builds a funnel chart the way the widget-shots harness
// needs it: the Funnel variant over a canned bugs-like frame, no server.
// Also the way to eyeball the funnel mark without launching garnish.
func FunnelChartShot() core.Widget {
	c := charts.NewChart("funnel-shot")
	charts.ApplyChartVariant(c, "Funnel")
	c.Title = "Where bugs sit"
	c.Layers = []charts.Layer{{Mark: charts.MarkFunnel, X: "stage", Y: "count"}}
	c.SetFixedSize(700, theme.Active().Tokens.Space(70))
	c.SetSource(data.StaticFrames(funnelShotFrame()))
	c.Refresh()
	return c
}

// GoalRuleShot builds a line chart with a const goal rule the way the
// widget-shots harness needs it: canned history plus a dotted red goal,
// no server. The objective card's samples chart is this composition.
func GoalRuleShot() core.Widget {
	c := charts.NewChart("goal-rule-shot")
	charts.ApplyChartVariant(c, "TimeSeries")
	c.Title = "Findings over time"
	c.Layers = []charts.Layer{
		{Mark: charts.MarkLine, X: "time", Y: "value"},
		{Mark: charts.MarkRule, Value: 0, Label: "goal 0"},
	}
	c.SetFixedSize(700, theme.Active().Tokens.Space(50))
	vals := make([]float64, 30)
	times := make([]time.Time, 30)
	base := time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC)
	for i := range vals {
		vals[i] = 180 - float64(i)
		times[i] = base.Add(time.Duration(i) * 24 * time.Hour)
	}
	c.SetSource(data.StaticFrames(data.NewFrame("history",
		data.TimeField("time", times),
		data.NumberField("value", vals),
	)))
	c.Refresh()
	return c
}

// sankeyShotFrames mirrors a live bugs funnel plus its window moves:
// per-stage inventory in workflow order, terminal kinds on the sinks,
// forward flow with one backward return (fix_proposed→confirmed) and
// dropout moves into the terminal stack.
func sankeyShotFrames() (stages, links data.Frame) {
	names := []string{"detected", "confirmed", "fix_proposed", "fix_approved", "applied", "implemented", "dismissed", "auto_resolved", "changes_requested", "withdrawn"}
	ids := []string{"d", "c", "fp", "fa", "a", "i", "x", "ar", "cr", "w"}
	kinds := []string{"initial", "human", "human", "human", "human", "terminal", "terminal", "terminal", "terminal", "terminal"}
	cats := []string{"open", "in_progress", "in_progress", "in_progress", "in_progress", "done", "done", "done", "done", "done"}
	counts := []float64{16, 227, 22, 0, 25, 4, 26, 53, 0, 0}
	dwells := []float64{math.NaN(), 3600 * 30, 3600 * 5, math.NaN(), 3600 * 51, 3600 * 12, math.NaN(), math.NaN(), math.NaN(), math.NaN()}
	stages = data.NewFrame("funnel",
		data.StringField("stage", names),
		data.StringField("stateId", ids),
		data.StringField("category", cats),
		data.StringField("kind", kinds),
		data.NumberField("rank", []float64{0, 1, 2, 3, 4, 5, 2, 1, 3, 1}),
		data.NumberField("count", counts),
		data.NumberField("avgSecs", dwells),
		data.NumberField("currentAvgSecs", []float64{3600 * 3, 86400 * 4.2, 86400 * 1.5, math.NaN(), 86400 * 2, 86400 * 9, 86400 * 30, 86400 * 21, math.NaN(), math.NaN()}),
	)
	from := []string{"d", "c", "fp", "fa", "a", "c", "fp", "a", "fp", "c"}
	to := []string{"c", "fp", "fa", "a", "i", "x", "c", "ar", "cr", "w"}
	moves := []float64{12, 30, 18, 15, 4, 6, 3, 9, 2, 1}
	stays := []float64{3600 * 6, 3600 * 30, 3600 * 5, 3600 * 20, 3600 * 51, 3600 * 70, 3600 * 9, 3600 * 120, 3600 * 4, math.NaN()}
	links = data.NewFrame("funnel-links",
		data.StringField("from", from),
		data.StringField("to", to),
		data.NumberField("count", moves),
		data.NumberField("avgSecs", stays),
	)
	return stages, links
}

// bindSankeyShot feeds canned funnel frames into a fresh Flow chart: the
// same frames production data sends, with no server. The chart's Sankey
// mark reads them directly by frame name ("funnel" / "funnel-links").
func bindSankeyShot(id string, stages, links data.Frame, h int) core.Widget {
	c := charts.NewChart(id)
	charts.ApplyChartVariant(c, "Flow")
	c.SetFixedSize(700, h)
	c.SetSource(data.StaticFrames(stages, links))
	c.Refresh()
	return c
}

// SankeyChartShot builds a sankey the way the widget-shots harness needs
// it: canned bugs-like stages plus links, no server. Also the way to
// eyeball the widget without launching garnish.
func SankeyChartShot() core.Widget {
	stages, links := sankeyShotFrames()
	return bindSankeyShot("sankey-shot", stages, links, theme.Active().Tokens.Space(70))
}

// bugsLiveRanks is omni's workflow rank for the live/quiet shots' stage
// order (applied, detected, changes_requested, confirmed, fix_approved,
// fix_proposed, auto_resolved, dismissed, implemented, withdrawn): the
// frame arrives name-sorted within category, and rank restores the
// workflow axis detected → confirmed → fix_proposed → fix_approved →
// applied → implemented.
var bugsLiveRanks = []float64{4, 0, 3, 1, 3, 2, 1, 2, 5, 1}

// SankeyLiveShot replays the live bugs funnel shape: six chain stages
// with NaN dwell on most, four terminal sinks, sparse links whose
// largest is a backward return (confirmed→applied). A regresion scene
// for the shape production data actually takes, not the tidywed canned
// one above.
func SankeyLiveShot() core.Widget {
	stages := data.NewFrame("funnel",
		data.StringField("stage", []string{"applied", "detected", "changes_requested", "confirmed", "fix_approved", "fix_proposed", "auto_resolved", "dismissed", "implemented", "withdrawn"}),
		data.StringField("stateId", []string{"a", "d", "cr", "c", "fa", "fp", "ar", "x", "i", "w"}),
		data.StringField("category", []string{"open", "open", "in_progress", "in_progress", "in_progress", "in_progress", "done", "done", "done", "done"}),
		data.StringField("kind", []string{"human", "initial", "plugin", "plugin", "plugin", "plugin", "terminal", "terminal", "terminal", "terminal"}),
		data.NumberField("rank", bugsLiveRanks),
		data.NumberField("count", []float64{32, 25, 1, 217, 0, 22, 57, 26, 6, 0}),
		data.NumberField("avgSecs", []float64{45297, math.NaN(), 5922, math.NaN(), math.NaN(), math.NaN(), 45297, math.NaN(), 59684, math.NaN()}),
	)
	links := data.NewFrame("funnel-links",
		data.StringField("from", []string{"d", "a", "a", "c"}),
		data.StringField("to", []string{"ar", "cr", "i", "a"}),
		data.NumberField("count", []float64{4, 1, 2, 10}),
	)
	return bindSankeyShot("sankey-live-shot", stages, links, theme.Active().Tokens.Space(70))
}

// SankeyQuietShot is the near-zero window: one modest pillar, hairlines
// everywhere, tiny flows. It pins the quiet-regime behavior — outside
// labels only for stocked or flow-touched stages, ribbons thin in
// absolute terms — which a rich-window scene never exercises.
func SankeyQuietShot() core.Widget {
	stages := data.NewFrame("funnel",
		data.StringField("stage", []string{"applied", "detected", "changes_requested", "confirmed", "fix_approved", "fix_proposed", "auto_resolved", "dismissed", "implemented", "withdrawn"}),
		data.StringField("stateId", []string{"a", "d", "cr", "c", "fa", "fp", "ar", "x", "i", "w"}),
		data.StringField("category", []string{"open", "open", "in_progress", "in_progress", "in_progress", "in_progress", "done", "done", "done", "done"}),
		data.StringField("kind", []string{"human", "initial", "plugin", "plugin", "plugin", "plugin", "terminal", "terminal", "terminal", "terminal"}),
		data.NumberField("rank", bugsLiveRanks),
		data.NumberField("count", []float64{0, 22, 0, 0, 0, 0, 0, 0, 0, 0}),
		data.NumberField("avgSecs", []float64{144000, math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN(), math.NaN()}),
	)
	links := data.NewFrame("funnel-links",
		data.StringField("from", []string{"d", "d"}),
		data.StringField("to", []string{"x", "ar"}),
		data.NumberField("count", []float64{2, 1}),
	)
	return bindSankeyShot("sankey-quiet-shot", stages, links, theme.Active().Tokens.Space(70))
}

// SankeyChartShotSmall is the three-stage minimal case: node stacking,
// one dropout ribbon and one re-entered stage, checkable by eye in a
// way ten crowded stages are not.
func SankeyChartShotSmall() core.Widget {
	stages := data.NewFrame("funnel",
		data.StringField("stage", []string{"a", "b", "c"}),
		data.StringField("stateId", []string{"a", "b", "c"}),
		data.StringField("kind", []string{"initial", "human", "terminal"}),
		data.NumberField("count", []float64{100, 50, 25}),
	)
	links := data.NewFrame("funnel-links",
		data.StringField("from", []string{"a", "b", "b"}),
		data.StringField("to", []string{"b", "c", "a"}),
		data.NumberField("count", []float64{40, 20, 5}),
	)
	return bindSankeyShot("sankey-shot-small", stages, links, theme.Active().Tokens.Space(40))
}

// FunnelChartShotSmall is the three-stage minimal case: exact trapezoid
// geometry is checkable by eye here in a way ten crowded rows are not.
func FunnelChartShotSmall() core.Widget {
	c := charts.NewChart("funnel-shot-small")
	charts.ApplyChartVariant(c, "Funnel")
	c.Title = "Funnel geometry check"
	c.Layers = []charts.Layer{{Mark: charts.MarkFunnel, X: "stage", Y: "count"}}
	c.SetFixedSize(700, theme.Active().Tokens.Space(40))
	c.SetSource(data.StaticFrames(data.NewFrame("funnel",
		data.StringField("stage", []string{"a", "b", "c"}),
		data.NumberField("count", []float64{100, 50, 25}),
	)))
	c.Refresh()
	return c
}
