//go:build shots

package pages

import (
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/core"
)

// ConfigureSeriesShot stages the binding dialog with the chart target: a
// chart bound to a canned metrics table, no server and no designer. Also
// the way to eyeball the dialog's chart steps without launching garnish.
// The rail reads Source · Filter · Bind with the chart's subtitles.
func ConfigureSeriesShot() core.Widget {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Chart", ID: "chart"})
	doc.Datasets = []models.Dataset{{
		Name:   "chartData",
		Target: "chart",
		Op:     ops.TableQuery{Field: "pluginHealth"},
	}}

	ct := NewConfigureData()
	ct.SetTarget(TargetChart)
	ct.Configure("chart", seriesShotContext(doc))
	return ct
}

// seriesShotContext wires the binding dialog to doc with the same closures
// the Designer supplies, minus the canvas/dialog side effects.
func seriesShotContext(doc *models.Document) bindingContext {
	return bindingContext{
		doc:         func() *models.Document { return doc },
		tables:      func() []string { return []string{"pluginHealth", "requests", "tickets"} },
		columnsFor:  func(table string) []string { return columnNames(shotSeriesSchema(table)) },
		columnsMeta: shotSeriesSchema,
		commit:      func() {},
	}
}

// shotSeriesSchema is the canned schema the chart shots bind against: a
// metrics table with a timestamp, two measurements whose names imply their
// units, a bounded enum to split on, and an id the inference must decline to
// plot.
func shotSeriesSchema(table string) []schemaColumn {
	if table != "pluginHealth" {
		return nil
	}
	return []schemaColumn{
		{Name: "id", Base: "int"},
		{Name: "recordedAt", Base: "timestamptz"},
		{Name: "rssBytes", Base: "int"},
		{Name: "latencyMs", Base: "decimal"},
		{Name: "metric", Base: "enum", EnumValues: []string{"cpu", "rss", "io"}},
		{Name: "pluginId", Base: "uuid", IsFK: true, FKTable: "plugins"},
	}
}

// ConfigureSeriesShotWindow advances to the Bind step's window card, where
// the query's range, resolution and per-bucket statistics are chosen.
func ConfigureSeriesShotWindow() core.Widget {
	ct := ConfigureSeriesShot().(*ConfigureData)
	ct.showStep(StepBind)
	return ct
}

// ConfigureSeriesShotFilter advances to the Filter step: the slice editor
// scoping the chart to a slice of the series.
func ConfigureSeriesShotFilter() core.Widget {
	ct := ConfigureSeriesShot().(*ConfigureData)
	ct.showStep(StepFilter)
	return ct
}

// ConfigureSeriesShotPlot advances to the Bind step's plot card: the channel
// table over the columns the query returns, the mark it draws them with, and
// the goal line.
func ConfigureSeriesShotPlot() core.Widget {
	ct := ConfigureSeriesShot().(*ConfigureData)
	ct.showStep(StepBind)
	return ct
}
