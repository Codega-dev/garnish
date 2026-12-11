package views

import (
	"example.com/garnish/app/models"
)

// SeriesFromDataset projects an authored series dataset onto its served
// form — the constructor a future cards.describe handler calls to serve a
// manually-configured chart. The mapping is verbatim: relative range and
// bucket cross as expressions, a single-equality filter as column + value,
// a richer rule-editor tree as a canonical predicate, and the first const
// rule layer as the goal. Row-driven knobs stay empty (a served
// template's scope supplies those), and the title stays empty (an
// authored title is a widget prop, not dataset state). False when the
// dataset has no series to serve.
func SeriesFromDataset(ds models.Dataset, scope string) (DocSeries, bool) {
	if ds.Series == nil || ds.Target == "" {
		return DocSeries{}, false
	}
	spec := ds.Series
	out := DocSeries{
		Target:     ds.Target,
		Scope:      scope,
		QueryField: spec.QueryField,
		Span:       spec.Relative,
		Bucket:     spec.Bucket,
		Aggregate:  firstAggregate(spec.Aggregates),
	}
	if column, value, ok := models.SingleSeriesSlice(spec.Filter); ok {
		out.FilterColumn = column
		out.FilterValue = value
	} else if spec.Filter != "" {
		out.FilterExpr = spec.Filter
	}
	for i := range ds.ChartLayers {
		if ds.ChartLayers[i].Mark == "rule" {
			goal := ds.ChartLayers[i].Value
			out.GoalValue = &goal
			break
		}
	}
	return out, true
}

// firstAggregate names the primary reduction, or "" for the average — the
// renderer's default, so an unaggregated spec needs no name.
func firstAggregate(aggs []string) string {
	if len(aggs) > 0 {
		return aggs[0]
	}
	return ""
}
