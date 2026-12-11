package models

import (
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/charts"
	"github.com/ricochet2200/glimmer/data"
)

func TestSeriesSpecWindowPrefersRelative(t *testing.T) {
	now := time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC)

	// A relative range must stay relative. Freezing "last 6h" into a pair of
	// timestamps at save time is what makes a saved dashboard quietly stale,
	// so the expression is what persists and it resolves against the clock.
	rel := SeriesSpec{Relative: "6h"}
	w := rel.Window(now)
	if !w.End.Equal(now) || !w.Start.Equal(now.Add(-6*time.Hour)) {
		t.Errorf("relative window = %v..%v, want the 6h ending now", w.Start, w.End)
	}

	// Resolving again at a later moment must move the window, not repeat it.
	later := now.Add(3 * time.Hour)
	if got := rel.Window(later); !got.End.Equal(later) {
		t.Errorf("relative window did not follow the clock: end = %v, want %v", got.End, later)
	}

	abs := SeriesSpec{
		Start: now.Add(-2 * time.Hour),
		End:   now.Add(-time.Hour),
	}
	if got := abs.Window(now); !got.Start.Equal(abs.Start) || !got.End.Equal(abs.End) {
		t.Errorf("absolute window = %v, want the stored pair", got)
	}

	// Relative wins when both are set.
	both := SeriesSpec{Relative: "1h", Start: now.Add(-99 * time.Hour), End: now.Add(-98 * time.Hour)}
	if got := both.Window(now); !got.End.Equal(now) {
		t.Error("relative should win over an absolute pair")
	}

	// An unusable spec still yields a drawable window rather than an inverted
	// or empty one.
	if got := (SeriesSpec{}).Window(now); !got.End.After(got.Start) {
		t.Errorf("empty spec window = %v, want a forward-ordered default", got)
	}
}

func TestSeriesSpecQuery(t *testing.T) {
	now := time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC)
	spec := SeriesSpec{
		Relative:    "6h",
		Bucket:      "5m",
		Aggregates:  []string{"avg", "stddev", "count"},
		Fill:        "LOCF",
		GroupBy:     []SeriesGroupBy{{Column: "host"}, {Column: "path", Depth: 2}},
		ValueColumn: "latency",
		Unit:        "ms",
	}
	q := spec.Query(now)

	if q.Bucket != 5*time.Minute {
		t.Errorf("bucket = %v, want 5m", q.Bucket)
	}
	if q.Fill != data.FillLOCF {
		t.Errorf("fill = %v, want LOCF", q.Fill)
	}
	if len(q.Aggregates) != 3 || q.Aggregates[0] != data.AggAvg || q.Aggregates[1] != data.AggStdDev {
		t.Errorf("aggregates = %v, want avg/stddev/count", q.Aggregates)
	}
	// The primary aggregate must also land in the single-aggregate field, so a
	// source that cannot serve several still draws the right one.
	if q.Aggregate != data.AggAvg {
		t.Errorf("primary aggregate = %v, want avg", q.Aggregate)
	}
	if len(q.GroupBy) != 2 || q.GroupBy[1].Depth != 2 {
		t.Errorf("groupBy = %v, want two entries with the second at depth 2", q.GroupBy)
	}
	if q.ValueName() != "latency" {
		t.Errorf("value name = %q, want %q", q.ValueName(), "latency")
	}
}

func TestSeriesSpecQueryAppliesFilter(t *testing.T) {
	now := time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC)
	filtered := SeriesSpec{
		Relative: "7d",
		Filter:   SeriesFilterCanonical("objectiveId", "obj-1"),
	}
	q := filtered.Query(now)
	clause, ok := q.Filter["objectiveId"].(map[string]any)
	if !ok || clause["_eq"] != "obj-1" {
		t.Errorf("filter = %v, want objectiveId _eq obj-1", q.Filter)
	}
	for _, spec := range []SeriesSpec{
		{},
		{Filter: ""},
		{Filter: SeriesFilterCanonical("objectiveId", "")},
		{Filter: SeriesFilterCanonical("", "obj-1")},
		{Filter: "nonsense"},
	} {
		if q := spec.Query(now); q.Filter != nil {
			t.Errorf("spec %+v projected filter %v, want none", spec, q.Filter)
		}
	}
}

func TestSeriesSpecColumnHelpers(t *testing.T) {
	spec := SeriesSpec{Aggregates: []string{"avg", "stddev", "count"}}
	if got := spec.PrimaryColumn(); got != "avg" {
		t.Errorf("primary column = %q, want %q", got, "avg")
	}
	// These two are what let an error band be measured rather than estimated:
	// without them the chart has only a mean and has to guess at the spread.
	if got := spec.SpreadColumn(); got != "stddev" {
		t.Errorf("spread column = %q, want %q", got, "stddev")
	}
	if got := spec.CountColumn(); got != "count" {
		t.Errorf("count column = %q, want %q", got, "count")
	}

	plain := SeriesSpec{ValueColumn: "v"}
	if got := plain.PrimaryColumn(); got != "v" {
		t.Errorf("primary column = %q, want %q", got, "v")
	}
	if plain.SpreadColumn() != "" || plain.CountColumn() != "" {
		t.Error("a single-aggregate spec has no spread or count column")
	}
	if got := (SeriesSpec{}).PrimaryColumn(); got != "value" {
		t.Errorf("default primary column = %q, want %q", got, "value")
	}
}

func TestParseDurationOrHandlesDays(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
	}{
		{"30s", 30 * time.Second},
		{"5m", 5 * time.Minute},
		{"2h", 2 * time.Hour},
		// The server's bucket shorthand uses a day suffix time.ParseDuration
		// does not accept, so a "7d" range must not silently become zero.
		{"7d", 7 * 24 * time.Hour},
		{"", 0},
		{"nonsense", 0},
	}
	for _, c := range cases {
		if got := ParseDurationOr(c.in, 0); got != c.want {
			t.Errorf("ParseDurationOr(%q) = %v, want %v", c.in, got, c.want)
		}
	}
	if got := ParseDurationOr("", time.Minute); got != time.Minute {
		t.Errorf("empty input should take the fallback, got %v", got)
	}
}

func TestChartLayerRoundTrip(t *testing.T) {
	original := charts.Layer{
		Mark:         charts.MarkDot,
		X:            "ts",
		Y:            "latency",
		Lo:           "p5",
		Hi:           "p95",
		Spread:       "stddev",
		Count:        "n",
		Color:        "host",
		Label:        "Latency",
		Stat:         charts.StatLinReg,
		Window:       9,
		Alpha:        0.4,
		BinCount:     20,
		Degree:       2,
		Uncertainty:  charts.UncertaintyCI,
		Level:        0.99,
		Step:         charts.StepAfter,
		Nulls:        charts.NullConnectUnder,
		ConnectUnder: 90 * time.Second,
		Stack:        charts.StackPercent,
		YAxis:        1,
		Value:        42,
		Horizontal:   true,
		Hidden:       true,
	}

	// A chart configured live must survive being written to the document and
	// read back, or the designer silently loses the reader's work on save.
	got := FromChartLayer(original).Layer()
	if got != original {
		t.Errorf("layer did not round-trip:\n got %+v\nwant %+v", got, original)
	}
}

func TestChartLayerDefaultsRoundTrip(t *testing.T) {
	var zero charts.Layer
	if got := FromChartLayer(zero).Layer(); got != zero {
		t.Errorf("zero layer did not round-trip: %+v", got)
	}
}

func TestChartLayersProjection(t *testing.T) {
	specs := []ChartLayer{
		{Mark: "dot", X: "x", Y: "y"},
		{Mark: "line", Stat: "linreg", Uncertainty: "ci"},
	}
	got := ChartLayers(specs)
	if len(got) != 2 {
		t.Fatalf("projected %d layers, want 2", len(got))
	}
	if got[0].Mark != charts.MarkDot || got[1].Stat != charts.StatLinReg {
		t.Errorf("projection lost the recipe: %+v", got)
	}
	if got[1].Uncertainty != charts.UncertaintyCI {
		t.Errorf("uncertainty = %v, want CI", got[1].Uncertainty)
	}
}

func TestParseAggregateAndFill(t *testing.T) {
	for _, name := range AggregateNames() {
		if got := ParseAggregate(name).Wire(); got != name {
			t.Errorf("aggregate %q round-tripped to %q", name, got)
		}
	}
	for _, name := range FillNames() {
		if got := ParseFill(name).Wire(); got != name {
			t.Errorf("fill %q round-tripped to %q", name, got)
		}
	}
	// An unknown name takes the sensible default rather than a zero value that
	// happens to mean something else.
	if ParseAggregate("bogus") != data.AggAvg {
		t.Error("unknown aggregate should default to avg")
	}
	if ParseFill("bogus") != data.FillNone {
		t.Error("unknown fill should default to NONE")
	}
}

func TestBinRuleNamesRoundTrip(t *testing.T) {
	for _, name := range BinRuleNames() {
		if got := BinRuleName(ParseBinRule(name)); got != name {
			t.Errorf("bin rule %q round-tripped to %q", name, got)
		}
	}
}

func TestDatasetIsSeries(t *testing.T) {
	if (Dataset{}).IsSeries() {
		t.Error("a plain dataset is not a series dataset")
	}
	if !(Dataset{Series: &SeriesSpec{}}).IsSeries() {
		t.Error("a dataset with a series spec is a series dataset")
	}
}

func TestChartLayerStrokeMaps(t *testing.T) {
	for word, want := range map[string]charts.StrokeStyle{
		"": charts.StrokeSolid, "solid": charts.StrokeSolid,
		"dashed": charts.StrokeDashed, "dotted": charts.StrokeDotted,
	} {
		if got := (ChartLayer{Stroke: word}).Layer().Stroke; got != want {
			t.Errorf("Stroke %q = %v, want %v", word, got, want)
		}
	}
	if got := FromChartLayer(charts.Layer{}).Stroke; got != "" {
		t.Errorf("solid writes %q, want empty", got)
	}
	for _, w := range []string{"dashed", "dotted"} {
		if got := FromChartLayer((ChartLayer{Stroke: w}).Layer()).Stroke; got != w {
			t.Errorf("%s round-trips to %q", w, got)
		}
	}
}

func TestChartLayerInnerRadiusMaps(t *testing.T) {
	l := ChartLayer{Mark: "arc", InnerRadius: 0.68}.Layer()
	if l.Mark != charts.MarkArc || l.InnerRadius != 0.68 {
		t.Errorf("Layer = %+v", l)
	}
	if got := FromChartLayer(l); got.Mark != "arc" || got.InnerRadius != 0.68 {
		t.Errorf("FromChartLayer = %+v", got)
	}
}
