package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/predicate"
)

// seriesDataset is the fixture the emitter tests share: a grouped, multi-
// aggregate query feeding a chart with a banded line.
func seriesDataset() models.Dataset {
	return models.Dataset{
		Name:   "CpuSeries",
		Target: "cpuChart",
		Series: &models.SeriesSpec{
			QueryField: "pluginHealthSeries",
			Relative:   "6h",
			Bucket:     "1m",
			Aggregates: []string{"avg", "stddev", "count"},
			Fill:       "NONE",
			GroupBy:    []models.SeriesGroupBy{{Column: "plugin"}},
			Unit:       "%",
		},
		ChartLayers: []models.ChartLayer{{
			Mark:        "line",
			Y:           "avg",
			Spread:      "stddev",
			Count:       "count",
			Uncertainty: "sd",
		}},
	}
}

func TestEmitSeriesBinding(t *testing.T) {
	out, err := emitSeriesBinding(seriesDataset(), BindContext{})
	if err != nil {
		t.Fatalf("emitSeriesBinding: %v", err)
	}

	for _, want := range []string{
		"gqlsource.NewFrameSource(",
		`QueryField: "pluginHealthSeries"`,
		`Unit: "%"`,
		`Relative: "6h"`,
		`Bucket: "1m"`,
		`Aggregates: []string{"avg", "stddev", "count"}`,
		`GroupBy: []models.SeriesGroupBy{{Column: "plugin"}}`,
		"charts.Layer{",
		`Y: "avg"`,
		`Spread: "stddev"`,
		"Uncertainty: charts.UncertaintySD",
		"cpuChart.SetSource(CpuSeriesSrc)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted binding is missing %q\n--- got ---\n%s", want, out)
		}
	}
}

// The query must be rebuilt per refresh, not captured once: a page saved with
// "last 6 hours" has to still mean the last six hours when it is reopened
// tomorrow, and a frozen pair of timestamps is the bug that breaks that.
func TestEmitSeriesBindingRebuildsTheQuery(t *testing.T) {
	out, err := emitSeriesBinding(seriesDataset(), BindContext{})
	if err != nil {
		t.Fatalf("emitSeriesBinding: %v", err)
	}
	if !strings.Contains(out, "func() data.SeriesQuery") {
		t.Errorf("expected a query closure, got:\n%s", out)
	}
	if !strings.Contains(out, "time.Now()") {
		t.Errorf("expected the range to resolve against the clock, got:\n%s", out)
	}
	if strings.Count(out, "CpuSeriesQuery()") < 2 {
		t.Errorf("query closure should be called on bind and again on appear, got:\n%s", out)
	}
}

func TestEmitSeriesBindingRejectsIncompleteDatasets(t *testing.T) {
	noSpec := seriesDataset()
	noSpec.Series = nil
	if _, err := emitSeriesBinding(noSpec, BindContext{}); err == nil {
		t.Error("a dataset with no series spec should be rejected, not emitted half-formed")
	}

	noTarget := seriesDataset()
	noTarget.Target = ""
	if _, err := emitSeriesBinding(noTarget, BindContext{}); err == nil {
		t.Error("a series dataset with no target should be rejected")
	}
}

func TestChartLayerLiteralOmitsDefaults(t *testing.T) {
	// A generated file should state the configuration, not restate every
	// default — the emitted source is meant to be read.
	bare := chartLayerLiteral(models.ChartLayer{Mark: "line"})
	if bare != "charts.Layer{}" {
		t.Errorf("a default line layer emitted %q, want an empty literal", bare)
	}

	full := chartLayerLiteral(models.ChartLayer{
		Mark: "bar", Stat: "bins", BinCount: 20,
		Stack: "percent", Step: "after", Nulls: "zero",
		YAxis: 1, Value: 12.5, Horizontal: true, Level: 0.99,
	})
	for _, want := range []string{
		"Mark: charts.MarkBar",
		"Stat: charts.StatBins",
		"BinCount: 20",
		"Stack: charts.StackPercent",
		"Step: charts.StepAfter",
		"Nulls: charts.NullZero",
		"YAxis: 1",
		"Value: 12.5",
		"Horizontal: true",
		"Level: 0.99",
	} {
		if !strings.Contains(full, want) {
			t.Errorf("layer literal missing %q, got %s", want, full)
		}
	}
}

// Every persisted name must map to a real Go identifier. A silent fallback to
// a wrong default would emit source that compiles and draws the wrong chart,
// which is worse than a compile error.
func TestConstMappingsCoverEveryName(t *testing.T) {
	marks := map[string]string{
		"line": "MarkLine", "area": "MarkArea", "band": "MarkBand",
		"dot": "MarkDot", "bar": "MarkBar", "rule": "MarkRule",
	}
	for name, want := range marks {
		if got := markConst(name); got != want {
			t.Errorf("markConst(%q) = %q, want %q", name, got, want)
		}
	}
	stats := map[string]string{
		"none": "StatNone", "linreg": "StatLinReg", "rolling": "StatRolling",
		"bins": "StatBins", "ewma": "StatEWMA", "cumsum": "StatCumSum",
	}
	for name, want := range stats {
		if got := statConst(name); got != want {
			t.Errorf("statConst(%q) = %q, want %q", name, got, want)
		}
	}
	uncs := map[string]string{
		"none": "UncertaintyNone", "sd": "UncertaintySD", "sem": "UncertaintySEM",
		"ci": "UncertaintyCI", "pi": "UncertaintyPI", "minmax": "UncertaintyMinMax",
		"iqr": "UncertaintyIQR", "p5p95": "UncertaintyP5P95",
	}
	for name, want := range uncs {
		if got := uncertaintyConst(name); got != want {
			t.Errorf("uncertaintyConst(%q) = %q, want %q", name, got, want)
		}
	}
}

// A driven filter resolves widget outputs live: the emitted refresh
// closure reads each driver, suppresses the query to a blank chart on a
// skip-policy empty, and re-subscribes on driver changes.
func TestEmitSeriesBindingDriven(t *testing.T) {
	ds := seriesDataset()
	ds.Series.Filter = predicate.Node{Op: predicate.OpAnd, Args: []predicate.Node{
		{Op: predicate.OpEq, Ref: "metric", Val: "cpu"},
		{Op: predicate.OpEq, Ref: "plugin", Val: map[string]any{"widget": "pluginPicker", "field": "value"}},
	}}.Canonical()
	bc := BindContext{
		Reg:      catalog.New(),
		NodeType: widgetTypes(map[string]string{"pluginPicker": "ComboBox"}),
	}
	out, err := emitSeriesBinding(ds, bc)
	if err != nil {
		t.Fatalf("emitSeriesBinding: %v", err)
	}
	parseStmts(t, out)
	for _, want := range []string{
		"RefreshSeries := func()",
		"QueryResolved(time.Now(), resolve)",
		`case "pluginPicker.value":`,
		"return pluginPicker.Value()",
		"pluginPicker.SubscribeChanged(func(inputs.ComboChangeEvent)",
		"RefreshSeries()",
		".Clear()",
		"cpuChart.SetSource(CpuSeriesSrc)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("driven binding is missing %q\n--- got ---\n%s", want, out)
		}
	}
	if strings.Contains(out, "CpuSeriesQuery") {
		t.Errorf("driven binding must not emit the const query closure:\n%s", out)
	}
}

// A column-pinned row output resolves through the row-field reader; a
// column on any other output fails closed at emit.
func TestEmitSeriesBindingDrivenRowColumn(t *testing.T) {
	ds := seriesDataset()
	ds.Series.Filter = predicate.Node{Op: predicate.OpEq, Ref: "plugin",
		Val: map[string]any{"widget": "Tree1", "field": "selectedRow", "column": "name"}}.Canonical()
	bc := BindContext{
		Reg:      catalog.New(),
		NodeType: widgetTypes(map[string]string{"Tree1": "Tree"}),
	}
	out, err := emitSeriesBinding(ds, bc)
	if err != nil {
		t.Fatalf("emitSeriesBinding: %v", err)
	}
	parseStmts(t, out)
	for _, want := range []string{
		`case "Tree1.selectedRow.name":`,
		`return Tree1.SelectedRowField("name")`,
		"Tree1.SubscribeSelectionChanged(func(*inputs.TreeNode)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("driven binding is missing %q\n--- got ---\n%s", want, out)
		}
	}
	bad := seriesDataset()
	bad.Series.Filter = predicate.Node{Op: predicate.OpEq, Ref: "plugin",
		Val: map[string]any{"widget": "pluginPicker", "field": "value", "column": "name"}}.Canonical()
	if _, err := emitSeriesBinding(bad, BindContext{
		Reg:      catalog.New(),
		NodeType: widgetTypes(map[string]string{"pluginPicker": "ComboBox"}),
	}); err == nil {
		t.Error("a column on a scalar output should fail emit")
	}
}

// Unknown widgets and outputs fail closed at emit: a binding that reads
// nothing would draw a silently wrong chart.
func TestEmitSeriesBindingDrivenRejectsUnknown(t *testing.T) {
	driven := func() models.Dataset {
		ds := seriesDataset()
		ds.Series.Filter = predicate.Node{Op: predicate.OpEq, Ref: "plugin",
			Val: map[string]any{"widget": "ghost", "field": "value"}}.Canonical()
		return ds
	}
	if _, err := emitSeriesBinding(driven(), BindContext{
		Reg:      catalog.New(),
		NodeType: widgetTypes(map[string]string{}),
	}); err == nil {
		t.Error("unknown driver widget should fail emit")
	}
	badField := driven()
	badField.Series.Filter = predicate.Node{Op: predicate.OpEq, Ref: "plugin",
		Val: map[string]any{"widget": "pluginPicker", "field": "nope"}}.Canonical()
	if _, err := emitSeriesBinding(badField, BindContext{
		Reg:      catalog.New(),
		NodeType: widgetTypes(map[string]string{"pluginPicker": "ComboBox"}),
	}); err == nil {
		t.Error("unknown driver output should fail emit")
	}
}

// collectWidgetIDs declares driven filter widgets beside rows operands,
// or the emitted resolve closure names vars that were never declared.
func TestCollectWidgetIDsIncludesSeriesDrivers(t *testing.T) {
	ds := seriesDataset()
	ds.Series.Filter = predicate.Node{Op: predicate.OpEq, Ref: "plugin",
		Val: map[string]any{"widget": "pluginPicker", "field": "value"}}.Canonical()
	bc := BindContext{
		Reg:      catalog.New(),
		NodeType: widgetTypes(map[string]string{"cpuChart": "Chart", "pluginPicker": "ComboBox"}),
	}
	ids, err := collectWidgetIDs([]models.Dataset{ds}, bc)
	if err != nil {
		t.Fatalf("collectWidgetIDs: %v", err)
	}
	for _, want := range []string{"cpuChart", "pluginPicker"} {
		found := false
		for _, id := range ids {
			found = found || id == want
		}
		if !found {
			t.Errorf("ids = %v, want %q declared", ids, want)
		}
	}
}
