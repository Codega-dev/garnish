package models

import "strings"

// Channel inference is what makes binding a chart in the designer a matter of
// picking a table rather than filling in a form. Because omni's resources are
// DSL-defined, the wizard knows each column's real type — so the temporal
// column proposes itself as the position axis, numerics as values, and a
// low-cardinality enum or foreign key as the split that turns one line into
// several.
//
// This is the grammar-of-graphics idea that defaults come from column types,
// made concrete by a schema that actually carries them. A person can still
// override any of it; the point is that they rarely have to.

// SeriesTimeColumn is the name the bucketed query's time column arrives under.
// A series result is not the table: the server has collapsed the rows into
// buckets, so the frame holds "time" plus one column per aggregate, whatever
// the underlying timestamp column was called. A layer therefore binds its
// position channel to this, not to the schema column the buckets came from.
const SeriesTimeColumn = "time"

// ChartChannel names a visual role a column can be bound to.
type ChartChannel string

const (
	ChannelNone   ChartChannel = ""
	ChannelX      ChartChannel = "x"
	ChannelY      ChartChannel = "y"
	ChannelColor  ChartChannel = "color"
	ChannelLo     ChartChannel = "lo"
	ChannelHi     ChartChannel = "hi"
	ChannelSpread ChartChannel = "spread"
	ChannelCount  ChartChannel = "count"
)

// ChartChannels lists the channels a designer can assign, in the order they
// should be offered.
func ChartChannels() []ChartChannel {
	return []ChartChannel{
		ChannelNone, ChannelX, ChannelY, ChannelColor,
		ChannelLo, ChannelHi, ChannelSpread, ChannelCount,
	}
}

// Label is the human-facing name of a channel.
func (c ChartChannel) Label() string {
	switch c {
	case ChannelX:
		return "Position (x)"
	case ChannelY:
		return "Value (y)"
	case ChannelColor:
		return "Split by"
	case ChannelLo:
		return "Interval low"
	case ChannelHi:
		return "Interval high"
	case ChannelSpread:
		return "Spread"
	case ChannelCount:
		return "Sample count"
	}
	return "Not plotted"
}

// FieldRole classifies a schema column for charting purposes.
type FieldRole int

const (
	RoleOther FieldRole = iota
	RoleTemporal
	RoleNumeric
	RoleCategorical
)

// ClassifyField maps a DSL column type to its charting role.
//
// Identity columns are deliberately excluded from the numeric role: an id is
// stored as a number but plotting it produces a meaningless straight line, and
// offering it as the default value channel is the fastest way to make a
// binding wizard look stupid.
func ClassifyField(f TableField) FieldRole {
	if isIdentityName(f.Name) {
		return RoleOther
	}
	t := strings.ToLower(strings.TrimSuffix(f.Type, "?"))
	switch {
	case strings.Contains(t, "time") || strings.Contains(t, "date"):
		return RoleTemporal
	case len(f.EnumValues) > 0 || f.Reference != "":
		return RoleCategorical
	}
	switch t {
	case "int", "int32", "int64", "float", "float32", "float64",
		"number", "numeric", "decimal", "bigint", "smallint", "real",
		"double", "money", "duration":
		return RoleNumeric
	case "string", "text", "uuid", "bool", "boolean", "enum":
		return RoleCategorical
	}
	return RoleOther
}

// isIdentityName reports whether a column is a key rather than a measurement.
func isIdentityName(name string) bool {
	n := strings.ToLower(name)
	return n == "id" || strings.HasSuffix(n, "_id") || strings.HasSuffix(n, "id") && len(n) > 2 && n != "uuid"
}

// ChannelPlan is the inferred binding for one table: which column drives each
// channel, plus the aggregates worth requesting.
type ChannelPlan struct {
	X          string
	Y          []string
	Color      string
	Unit       string
	Aggregates []string
}

// InferChannels proposes a chart binding for a table's columns.
//
// The proposal is deliberately conservative: one position column, the numeric
// columns as values, and a split only when a categorical column looks like it
// has few enough distinct values to be worth one series each. A split on a
// free-text column would produce a legend with a thousand entries, which is
// worse than no split at all.
func InferChannels(fields []TableField) ChannelPlan {
	var plan ChannelPlan
	for _, f := range fields {
		switch ClassifyField(f) {
		case RoleTemporal:
			if plan.X == "" {
				plan.X = f.Name
			}
		case RoleNumeric:
			plan.Y = append(plan.Y, f.Name)
			if plan.Unit == "" {
				plan.Unit = UnitForField(f)
			}
		case RoleCategorical:
			// Only a bounded category makes a good split. An enum is bounded
			// by definition; a foreign key is bounded in practice.
			if plan.Color == "" && (len(f.EnumValues) > 0 || f.Reference != "") {
				plan.Color = f.Name
			}
		}
	}
	// A chart of aggregated buckets is far more useful with its spread than
	// without, and asking for it costs one extra column.
	plan.Aggregates = []string{"avg", "stddev", "count"}
	return plan
}

// UnitForField guesses a display unit from a column's name and type, so an
// axis reads "1.5 GB" or "250ms" rather than a bare number. A guess is
// appropriate here because the DSL carries no unit of its own and a wrong
// guess is visible and one click to correct.
func UnitForField(f TableField) string {
	n := strings.ToLower(f.Name)
	switch {
	case strings.Contains(n, "bytes") || strings.HasSuffix(n, "_rss") || n == "rss" || strings.Contains(n, "memory"):
		return "bytes"
	case strings.Contains(n, "percent") || strings.HasSuffix(n, "_pct") || n == "cpu":
		return "%"
	case strings.Contains(n, "millis") || strings.HasSuffix(n, "_ms") || strings.Contains(n, "latency") || strings.Contains(n, "duration"):
		return "ms"
	case strings.HasSuffix(n, "_seconds") || strings.HasSuffix(n, "_secs"):
		return "s"
	}
	return ""
}

// InferSeriesSpec builds a series query from an inferred plan.
func InferSeriesSpec(queryField string, plan ChannelPlan) *SeriesSpec {
	spec := &SeriesSpec{
		QueryField: queryField,
		// An hour of data at whatever resolution the chart can show is the
		// window a monitoring chart opens on; the bucket is left empty so the
		// chart derives it from its own width.
		Relative:   "1h",
		Fill:       "NONE",
		Aggregates: plan.Aggregates,
		Unit:       plan.Unit,
	}
	if plan.Color != "" {
		spec.GroupBy = []SeriesGroupBy{{Column: plan.Color}}
	}
	return spec
}

// InferChartLayers builds the chart composition for an inferred plan and spec.
// One banded line is the right default: it shows the measurement and how
// certain it is, which is the pair a reader needs and the pair a mean alone
// withholds.
func InferChartLayers(plan ChannelPlan, spec *SeriesSpec) []ChartLayer {
	if spec == nil {
		return nil
	}
	l := ChartLayer{
		Mark: "line",
		// The plan's X names the schema's timestamp column, which is what told
		// us this table is time series; the bucketed frame it produces names
		// its own time column SeriesTimeColumn.
		X:     SeriesTimeColumn,
		Y:     spec.PrimaryColumn(),
		Nulls: "gap",
	}
	if s := spec.SpreadColumn(); s != "" {
		l.Spread = s
		l.Count = spec.CountColumn()
		l.Uncertainty = "sd"
	}
	return []ChartLayer{l}
}

// ApplyChannel records a channel assignment onto a layer, clearing any other
// column that already held it — a channel takes one column, so assigning a new
// one has to release the old.
func ApplyChannel(l *ChartLayer, column string, ch ChartChannel) {
	if l == nil {
		return
	}
	for _, slot := range []*string{&l.X, &l.Y, &l.Lo, &l.Hi, &l.Spread, &l.Count, &l.Color} {
		if *slot == column {
			*slot = ""
		}
	}
	switch ch {
	case ChannelX:
		l.X = column
	case ChannelY:
		l.Y = column
	case ChannelColor:
		l.Color = column
	case ChannelLo:
		l.Lo = column
	case ChannelHi:
		l.Hi = column
	case ChannelSpread:
		l.Spread = column
	case ChannelCount:
		l.Count = column
	}
}

// ChannelOf reports which channel a column currently drives.
func ChannelOf(l ChartLayer, column string) ChartChannel {
	if column == "" {
		return ChannelNone
	}
	switch column {
	case l.X:
		return ChannelX
	case l.Y:
		return ChannelY
	case l.Color:
		return ChannelColor
	case l.Lo:
		return ChannelLo
	case l.Hi:
		return ChannelHi
	case l.Spread:
		return ChannelSpread
	case l.Count:
		return ChannelCount
	}
	return ChannelNone
}
