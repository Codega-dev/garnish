package models

import "testing"

// pluginHealthFields mirrors the shape of a real telemetry table: a timestamp,
// a couple of measurements, an enum dimension, a foreign key and an id.
func pluginHealthFields() []TableField {
	return []TableField{
		{Name: "id", Type: "int"},
		{Name: "recorded_at", Type: "timestamptz"},
		{Name: "cpu", Type: "float64"},
		{Name: "rss_bytes", Type: "int64"},
		{Name: "metric", Type: "enum", EnumValues: []string{"cpu", "rss"}},
		{Name: "plugin_id", Type: "int", Reference: "Plugins"},
		{Name: "note", Type: "string"},
	}
}

func TestClassifyField(t *testing.T) {
	cases := []struct {
		f    TableField
		want FieldRole
	}{
		{TableField{Name: "recorded_at", Type: "timestamptz"}, RoleTemporal},
		{TableField{Name: "created", Type: "date"}, RoleTemporal},
		{TableField{Name: "cpu", Type: "float64"}, RoleNumeric},
		{TableField{Name: "count", Type: "int"}, RoleNumeric},
		{TableField{Name: "note", Type: "string"}, RoleCategorical},
		{TableField{Name: "metric", Type: "enum", EnumValues: []string{"a"}}, RoleCategorical},
		{TableField{Name: "owner", Type: "int", Reference: "Users"}, RoleCategorical},
		// A nullable column is the same role as its base type.
		{TableField{Name: "cpu", Type: "float64?"}, RoleNumeric},
	}
	for _, c := range cases {
		if got := ClassifyField(c.f); got != c.want {
			t.Errorf("ClassifyField(%q %q) = %v, want %v", c.f.Name, c.f.Type, got, c.want)
		}
	}
}

// An id is stored as a number but plotting it draws a meaningless straight
// line. Offering it as the default value channel is the fastest way to make a
// binding wizard look stupid, so identity columns are excluded by name.
func TestClassifyFieldExcludesIdentityColumns(t *testing.T) {
	for _, name := range []string{"id", "plugin_id", "userid"} {
		f := TableField{Name: name, Type: "int"}
		if got := ClassifyField(f); got == RoleNumeric {
			t.Errorf("%q classified as numeric — an identity column must not be a default value channel", name)
		}
	}
}

func TestInferChannels(t *testing.T) {
	plan := InferChannels(pluginHealthFields())

	if plan.X != "recorded_at" {
		t.Errorf("x = %q, want the timestamp column", plan.X)
	}
	if len(plan.Y) != 2 || plan.Y[0] != "cpu" || plan.Y[1] != "rss_bytes" {
		t.Errorf("y = %v, want the two measurements", plan.Y)
	}
	// A bounded category makes a good split; a free-text column does not — a
	// legend with a thousand entries is worse than no split at all.
	if plan.Color != "metric" {
		t.Errorf("split = %q, want the enum column", plan.Color)
	}
	if plan.Unit != "%" {
		t.Errorf("unit = %q, want %q inferred from the cpu column", plan.Unit, "%")
	}
	// The spread costs one extra column and is what makes a band honest.
	if len(plan.Aggregates) < 2 || plan.Aggregates[0] != "avg" {
		t.Errorf("aggregates = %v, want avg first plus a spread", plan.Aggregates)
	}
}

func TestInferChannelsWithoutCategories(t *testing.T) {
	plan := InferChannels([]TableField{
		{Name: "ts", Type: "timestamp"},
		{Name: "value", Type: "float64"},
		{Name: "note", Type: "string"},
	})
	if plan.Color != "" {
		t.Errorf("split = %q; a free-text column must not become a series split", plan.Color)
	}
}

func TestUnitForField(t *testing.T) {
	cases := map[string]string{
		"rss_bytes":    "bytes",
		"memory_used":  "bytes",
		"cpu":          "%",
		"cpu_pct":      "%",
		"latency_ms":   "ms",
		"duration":     "ms",
		"wait_seconds": "s",
		"widgets":      "",
	}
	for name, want := range cases {
		if got := UnitForField(TableField{Name: name, Type: "float64"}); got != want {
			t.Errorf("UnitForField(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestInferSeriesSpecAndLayers(t *testing.T) {
	plan := InferChannels(pluginHealthFields())
	spec := InferSeriesSpec("pluginHealthSeries", plan)

	if spec.QueryField != "pluginHealthSeries" {
		t.Errorf("query field = %q", spec.QueryField)
	}
	// A relative window keeps meaning "the last hour" after the page is saved.
	if spec.Relative == "" {
		t.Error("inferred spec should use a relative window, not a frozen pair of timestamps")
	}
	// The bucket is left to the chart so zooming refines the aggregation.
	if spec.Bucket != "" {
		t.Errorf("bucket = %q, want empty so the chart derives it from its width", spec.Bucket)
	}
	if len(spec.GroupBy) != 1 || spec.GroupBy[0].Column != "metric" {
		t.Errorf("groupBy = %v, want the inferred split", spec.GroupBy)
	}

	layers := InferChartLayers(plan, spec)
	if len(layers) != 1 {
		t.Fatalf("inferred %d layers, want 1", len(layers))
	}
	l := layers[0]
	// The position channel binds to the BUCKETED frame's time column, not to
	// the schema column the buckets were computed from — "recorded_at" does
	// not survive aggregation, and a layer pointing at it resolves to nothing.
	if l.X != SeriesTimeColumn || l.Y != spec.PrimaryColumn() {
		t.Errorf("layer channels = x:%q y:%q, want the frame's time column and the spec's primary value", l.X, l.Y)
	}
	if plan.X == "" {
		t.Error("the plan should still identify the schema's timestamp column — it is what makes this table time series")
	}
	// A banded line shows both the measurement and how certain it is — the
	// pair a mean alone withholds.
	if l.Spread == "" || l.Uncertainty != "sd" {
		t.Errorf("inferred layer has no error band: spread=%q uncertainty=%q", l.Spread, l.Uncertainty)
	}
	if l.Count == "" {
		t.Error("a spread band should carry its sample count so SEM stays available")
	}
}

func TestInferChartLayersWithoutSpread(t *testing.T) {
	plan := ChannelPlan{X: "ts", Aggregates: []string{"avg"}}
	spec := InferSeriesSpec("f", plan)
	layers := InferChartLayers(plan, spec)
	if len(layers) != 1 {
		t.Fatalf("inferred %d layers, want 1", len(layers))
	}
	// Without a spread column the band is simply absent — the chart never
	// invents one.
	if layers[0].Uncertainty != "" {
		t.Errorf("uncertainty = %q, want none when no spread was requested", layers[0].Uncertainty)
	}
}

func TestApplyChannelReleasesThePreviousColumn(t *testing.T) {
	l := ChartLayer{X: "ts", Y: "cpu"}

	// A channel holds one column, so assigning a new one has to release the
	// old — otherwise a column silently drives two channels at once.
	ApplyChannel(&l, "rss", ChannelY)
	if l.Y != "rss" {
		t.Errorf("y = %q, want the newly assigned column", l.Y)
	}

	// Reassigning a column that already held a channel clears its old slot.
	ApplyChannel(&l, "ts", ChannelColor)
	if l.X != "" {
		t.Errorf("x = %q, want cleared when ts moved to the colour channel", l.X)
	}
	if l.Color != "ts" {
		t.Errorf("colour = %q, want ts", l.Color)
	}

	ApplyChannel(&l, "rss", ChannelNone)
	if l.Y != "" {
		t.Errorf("y = %q, want cleared when the column was unassigned", l.Y)
	}
}

func TestChannelOf(t *testing.T) {
	l := ChartLayer{X: "ts", Y: "cpu", Color: "host", Spread: "sd", Count: "n", Lo: "p5", Hi: "p95"}
	cases := map[string]ChartChannel{
		"ts": ChannelX, "cpu": ChannelY, "host": ChannelColor,
		"sd": ChannelSpread, "n": ChannelCount, "p5": ChannelLo, "p95": ChannelHi,
		"unbound": ChannelNone, "": ChannelNone,
	}
	for col, want := range cases {
		if got := ChannelOf(l, col); got != want {
			t.Errorf("ChannelOf(%q) = %q, want %q", col, got, want)
		}
	}
}

func TestChartChannelsHaveLabels(t *testing.T) {
	for _, c := range ChartChannels() {
		if c.Label() == "" {
			t.Errorf("channel %q has no label", c)
		}
	}
}
