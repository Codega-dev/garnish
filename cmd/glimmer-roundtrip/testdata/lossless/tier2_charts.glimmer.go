// Fixture: a series dataset whose Line layer is Stroke "dashed" and a second
// whose arc layer (InnerRadius 0.68, Count, split by a status column) draws a
// donut, each bound to a Chart, round-trip byte-identically through the Data
// section.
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
func (tier2Charts *Tier2Charts) Build() {
	tier2Charts.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	trend := charts.NewChart("trend")
	catalog.ApplyVariant(trend, "Chart", "TimeSeries")
	tier2Charts.AddChild(trend)
	byStatus := charts.NewChart("byStatus")
	catalog.ApplyVariant(byStatus, "Chart", "Donut")
	tier2Charts.AddChild(byStatus)

	// Data
	tier2Charts.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var Tier2ChartsTrendDataset = models.Dataset{
	Name:   "trend",
	Target: "trend",
	Series: &models.SeriesSpec{Relative: "7d", Aggregates: []string{"count"}, Fill: "NONE", QueryField: "ticketsSeries"},
	ChartLayers: []models.ChartLayer{
		{X: "time", Y: "count", Stroke: "dashed"},
	},
}

var Tier2ChartsByStatusDataset = models.Dataset{
	Name:   "byStatus",
	Target: "byStatus",
	Series: &models.SeriesSpec{Relative: "7d", Aggregates: []string{"count"}, Fill: "NONE", GroupBy: []models.SeriesGroupBy{{Column: "status"}}, QueryField: "ticketsSeries"},
	ChartLayers: []models.ChartLayer{
		{Mark: "arc", X: "time", Y: "count", InnerRadius: 0.68},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (page *Tier2Charts) bindData() {
}
