// Fixture: chart datasets carrying a number format round-trip
// byte-identically through the Data section.
package lossless

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (chartFormat *ChartFormat) Build() {
	chartFormat.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	spend := charts.NewChart("spend")
	catalog.ApplyVariant(spend, "Chart", "TimeSeries")
	chartFormat.AddChild(spend)
	rate := charts.NewChart("rate")
	catalog.ApplyVariant(rate, "Chart", "TimeSeries")
	chartFormat.AddChild(rate)

	// Data
	chartFormat.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var ChartFormatSpendDataset = models.Dataset{
	Name:   "spend",
	Target: "spend",
	Series: &models.SeriesSpec{Relative: "7d", Aggregates: []string{"avg"}, Fill: "NONE", Format: "currency", Decimals: 2, QueryField: "spendSeries"},
	ChartLayers: []models.ChartLayer{
		{X: "time", Y: "avg"},
	},
}

var ChartFormatRateDataset = models.Dataset{
	Name:   "rate",
	Target: "rate",
	Series: &models.SeriesSpec{Relative: "7d", Aggregates: []string{"avg"}, Fill: "NONE", Format: "percent", FromFraction: true, QueryField: "rateSeries"},
	ChartLayers: []models.ChartLayer{
		{X: "time", Y: "avg"},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (page *ChartFormat) bindData() {
}
