package models

import (
	"time"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/stats"
)

// SeriesSpec is the bucketed time-series half of a Dataset: what the server is
// asked to aggregate, and how. It mirrors data.SeriesQuery so the designer
// edits exactly what the runtime sends — there is no translation step to get
// out of step with itself.
//
// Bucket is stored as a duration string ("1m", "1h") rather than a
// time.Duration so the persisted form is readable in a diff and hand-editable,
// which is the same reason the rest of Dataset persists as source rather than
// as an opaque blob.
type SeriesSpec struct {
	// Range names the window the chart asks for. Relative wins over absolute
	// when both are set.
	//
	// Relative is an expression like "6h" or "7d" meaning "the last N", kept
	// as an expression rather than resolved to a pair of timestamps: a
	// dashboard saved with "last 6 hours" must still mean the last six hours
	// tomorrow, and freezing it at save time is the bug that makes saved
	// dashboards quietly stale.
	Relative string
	Start    time.Time
	End      time.Time

	// Bucket is the aggregation width ("30s", "5m", "1h"). Empty means the
	// chart derives it from its own pixel width, so zooming asks for finer
	// data instead of magnifying the same points.
	Bucket string

	// Aggregates are the per-bucket reductions requested, primary first. More
	// than one is how an error band stays honest on server-bucketed data: the
	// spread cannot be recovered downstream once the server has collapsed each
	// bucket to a single number. Empty means a single average.
	Aggregates []string

	// Fill is the gap policy the server applies ("NONE", "LOCF",
	// "INTERPOLATE").
	Fill string

	// GroupBy splits the result into one series per distinct value. Adding an
	// entry here turns one line into ten with no other change.
	GroupBy []SeriesGroupBy

	// ValueColumn names the column a single-aggregate result lands in. Empty
	// means "value".
	ValueColumn string

	// Unit is the display unit the value columns carry ("%", "ms", "bytes"),
	// which is what lets an axis read "1.5 GB" instead of a raw byte count.
	Unit string

	// Format is the value sink's number format: "" (none), "number", "currency"
	// or "percent" (the names numfmt.Kind.String gives).
	Format string
	// Decimals is the digits after the point (below 0 reads as 0).
	Decimals int
	// FromFraction multiplies a percent by 100.
	FromFraction bool

	// QueryField is the server field this spec reads ("pluginHealthSeries").
	// A series is its own GraphQL field rather than a row query with
	// arguments, so it is named here rather than carried by a gql.Operation.
	QueryField string

	// Filter scopes the query to a slice of the series, stored as a
	// canonical predicate (predicate.Node.Canonical) over the table's
	// non-temporal columns — one equality ("metric is cpu") or a tree the
	// rule editor authors ("all of …", "any of …", "none of …"). Empty
	// means the whole series draws. Const-only: values are fixed at
	// author time. Row-driven values (one card per stamped row) need a
	// row context the chart binding does not have yet, so they get their
	// own ref shape when that lands rather than overloading this one.
	Filter string
}

// SeriesGroupBy is one grouping axis. Depth above zero groups by an ltree path
// prefix rather than the whole column value.
type SeriesGroupBy struct {
	Column string
	Depth  int
}

// Query projects the spec into the runtime query shape, resolving a relative
// range against now. Passing the clock in rather than reading it keeps the
// projection testable and keeps a saved page deterministic to render.
func (s SeriesSpec) Query(now time.Time) data.SeriesQuery {
	q, _ := s.QueryResolved(now, nil)
	return q
}

// QueryResolved projects the spec like Query, resolving widget-driven
// filter leaves through resolve ("missing" reads ""). skip reports a
// skip-policy empty: suppress the query (blank chart) instead of drawing.
func (s SeriesSpec) QueryResolved(now time.Time, resolve func(SeriesWidgetRef) any) (data.SeriesQuery, bool) {
	q := data.SeriesQuery{
		Range:  s.Window(now),
		Bucket: ParseDurationOr(s.Bucket, 0),
		Fill:   ParseFill(s.Fill),
		Value:  s.ValueColumn,
	}
	for _, a := range s.Aggregates {
		q.Aggregates = append(q.Aggregates, ParseAggregate(a))
	}
	if len(q.Aggregates) > 0 {
		q.Aggregate = q.Aggregates[0]
	}
	for _, g := range s.GroupBy {
		q.GroupBy = append(q.GroupBy, data.SeriesGroupBy{Column: g.Column, Depth: g.Depth})
	}
	if m, skip := SeriesFilterMapResolved(s.Filter, resolve); skip {
		return q, true
	} else if m != nil {
		q.Filter = m
	}
	return q, false
}

// Window resolves the spec's time range against now.
func (s SeriesSpec) Window(now time.Time) data.Range {
	if s.Relative != "" {
		if d := ParseDurationOr(s.Relative, 0); d > 0 {
			return data.Range{Start: now.Add(-d), End: now}
		}
	}
	if !s.End.IsZero() && s.End.After(s.Start) {
		return data.Range{Start: s.Start, End: s.End}
	}
	// A spec with no usable range still has to show something; an hour is the
	// window a monitoring chart defaults to everywhere.
	return data.Range{Start: now.Add(-time.Hour), End: now}
}

// PrimaryColumn is the frame column a chart's value channel binds to.
func (s SeriesSpec) PrimaryColumn() string {
	if len(s.Aggregates) > 0 {
		return s.Aggregates[0]
	}
	if s.ValueColumn != "" {
		return s.ValueColumn
	}
	return "value"
}

// SpreadColumn is the dispersion column an error band reads, or empty when the
// spec did not ask for one.
func (s SeriesSpec) SpreadColumn() string {
	for _, a := range s.Aggregates {
		if ParseAggregate(a) == data.AggStdDev {
			return a
		}
	}
	return ""
}

// CountColumn is the sample-count column a standard-error band divides by, or
// empty.
func (s SeriesSpec) CountColumn() string {
	for _, a := range s.Aggregates {
		if ParseAggregate(a) == data.AggCount {
			return a
		}
	}
	return ""
}

// ParseAggregate maps a wire aggregate name to its kind, defaulting to
// average — the reduction that is right when nobody chose one.
func ParseAggregate(s string) data.AggregateKind {
	switch s {
	case "sum":
		return data.AggSum
	case "min":
		return data.AggMin
	case "max":
		return data.AggMax
	case "first":
		return data.AggFirst
	case "last":
		return data.AggLast
	case "count":
		return data.AggCount
	case "stddev":
		return data.AggStdDev
	}
	return data.AggAvg
}

// AggregateNames lists the aggregates a designer can pick, in the order they
// should be offered.
func AggregateNames() []string {
	return []string{"avg", "sum", "min", "max", "count", "stddev", "first", "last"}
}

// ParseFill maps a wire fill name to its kind.
func ParseFill(s string) data.FillKind {
	switch s {
	case "LOCF":
		return data.FillLOCF
	case "INTERPOLATE":
		return data.FillInterpolate
	}
	return data.FillNone
}

// FillNames lists the gap policies a designer can pick.
func FillNames() []string { return []string{"NONE", "LOCF", "INTERPOLATE"} }

// ParseDurationOr parses a duration string, falling back when it is empty or
// malformed. It accepts the day suffix the server's bucket shorthand uses,
// which time.ParseDuration does not.
func ParseDurationOr(s string, def time.Duration) time.Duration {
	if s == "" {
		return def
	}
	if n := len(s); n > 1 && s[n-1] == 'd' {
		if d, err := time.ParseDuration(s[:n-1] + "h"); err == nil {
			return d * 24
		}
	}
	if d, err := time.ParseDuration(s); err == nil {
		return d
	}
	return def
}

// ParseBinRule maps a persisted histogram binning rule to its kind. The
// default is the automatic rule (the larger of Sturges and Freedman-Diaconis),
// which is what a reader means by "just bin it sensibly".
func ParseBinRule(s string) stats.BinRule {
	switch s {
	case "sturges":
		return stats.BinSturges
	case "freedman-diaconis":
		return stats.BinFreedmanDiaconis
	case "scott":
		return stats.BinScott
	case "fixed":
		return stats.BinFixed
	}
	return stats.BinAuto
}

// BinRuleName is the persisted name of a binning rule.
func BinRuleName(r stats.BinRule) string { return r.String() }

// BinRuleNames lists the binning rules a designer can pick.
func BinRuleNames() []string {
	return []string{"auto", "sturges", "freedman-diaconis", "scott", "fixed"}
}

// ── Chart layer spec ────────────────────────────────────────────────────────

// ChartLayer is the persisted form of one chart layer: which mark to draw,
// which frame columns feed which visual channel, and what statistic to apply.
// It is the designer's authored artifact — the Go charts.Layer is reconstructed
// from it, never the other way round.
//
// Every field is a string or a number so the spec round-trips through the
// document as plain literals a human can read and edit.
type ChartLayer struct {
	Mark string // "line" | "area" | "band" | "dot" | "bar" | "rule" | "arc"

	X, Y   string
	Lo, Hi string
	Spread string
	Count  string
	Color  string
	Label  string

	Stat     string // "none" | "linreg" | "rolling" | "bins" | "ewma" | "cumsum"
	Window   int
	Alpha    float64
	BinRule  string
	BinCount int
	Degree   int

	Uncertainty string // "none" | "sd" | "sem" | "ci" | "pi" | "minmax" | "iqr" | "p5p95"
	Level       float64

	Step         string // "none" | "before" | "after" | "middle"
	Nulls        string // "gap" | "connect" | "connect-under" | "zero"
	ConnectUnder string // duration, for the connect-under policy
	Stack        string // "none" | "normal" | "percent"

	// Stroke is how the layer's line is stroked: "solid" | "dashed" |
	// "dotted". Empty is solid.
	Stroke string
	// InnerRadius is an arc layer's hole as a fraction of the radius; 0 is a
	// pie, glimmer's donut recipe uses 0.68. Read only by the "arc" mark.
	InnerRadius float64

	YAxis      int
	Value      float64
	Horizontal bool
	Hidden     bool
}

// Layer projects the persisted form into the runtime layer.
func (l ChartLayer) Layer() charts.Layer {
	return charts.Layer{
		Mark:         charts.ParseMark(l.Mark),
		X:            l.X,
		Y:            l.Y,
		Lo:           l.Lo,
		Hi:           l.Hi,
		Spread:       l.Spread,
		Count:        l.Count,
		Color:        l.Color,
		Label:        l.Label,
		Stat:         charts.ParseStat(l.Stat),
		Window:       l.Window,
		Alpha:        l.Alpha,
		BinRule:      ParseBinRule(l.BinRule),
		BinCount:     l.BinCount,
		Degree:       l.Degree,
		Uncertainty:  charts.ParseUncertainty(l.Uncertainty),
		Level:        l.Level,
		Step:         charts.ParseStep(l.Step),
		Nulls:        charts.ParseNullPolicy(l.Nulls),
		ConnectUnder: ParseDurationOr(l.ConnectUnder, 0),
		Stack:        charts.ParseStack(l.Stack),
		Stroke:       charts.ParseStrokeStyle(l.Stroke),
		InnerRadius:  l.InnerRadius,
		YAxis:        l.YAxis,
		Value:        l.Value,
		Horizontal:   l.Horizontal,
		Hidden:       l.Hidden,
	}
}

// FromChartLayer captures a runtime layer as its persisted form, so a chart
// configured live can be written back to the document.
func FromChartLayer(l charts.Layer) ChartLayer {
	out := ChartLayer{
		Mark:        l.Mark.String(),
		X:           l.X,
		Y:           l.Y,
		Lo:          l.Lo,
		Hi:          l.Hi,
		Spread:      l.Spread,
		Count:       l.Count,
		Color:       l.Color,
		Label:       l.Label,
		Stat:        l.Stat.String(),
		Window:      l.Window,
		Alpha:       l.Alpha,
		BinRule:     BinRuleName(l.BinRule),
		BinCount:    l.BinCount,
		Degree:      l.Degree,
		Uncertainty: l.Uncertainty.String(),
		Level:       l.Level,
		Step:        l.Step.String(),
		Nulls:       l.Nulls.String(),
		Stack:       l.Stack.String(),
		YAxis:       l.YAxis,
		Value:       l.Value,
		Horizontal:  l.Horizontal,
		Hidden:      l.Hidden,
		InnerRadius: l.InnerRadius,
	}
	if l.Stroke != charts.StrokeSolid {
		out.Stroke = l.Stroke.String()
	}
	if l.ConnectUnder > 0 {
		out.ConnectUnder = l.ConnectUnder.String()
	}
	return out
}

// ChartLayers projects a persisted layer list into runtime layers.
func ChartLayers(specs []ChartLayer) []charts.Layer {
	out := make([]charts.Layer, len(specs))
	for i, s := range specs {
		out[i] = s.Layer()
	}
	return out
}
