package gowrite

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/ops"
)

// A chart bound in the wizard must survive save → reopen: the dataset var
// keeps its series spec and layers, and bindData drives the chart through
// a FrameSource. Before Series/ChartLayers emitted, a configured chart
// silently lost its binding on save.
func TestRoundTrip_SeriesDataset(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Chart", ID: "cpu"})
	doc.Datasets = []models.Dataset{{
		Name:   "cpu",
		Target: "cpu",
		Op:     ops.TableQuery{Field: "pluginHealth"},
		Series: &models.SeriesSpec{
			QueryField: "pluginHealthSeries",
			Relative:   "6h",
			Bucket:     "1m",
			Aggregates: []string{"avg", "stddev", "count"},
			Fill:       "NONE",
			GroupBy:    []models.SeriesGroupBy{{Column: "plugin"}},
			Unit:       "%",
		},
		ChartLayers: []models.ChartLayer{
			{Mark: "line", X: "time", Y: "avg", Spread: "stddev", Count: "count", Uncertainty: "sd"},
			{Mark: "rule", Value: 80, Horizontal: true},
		},
	}}

	src, err := EmitFile(catalog.New(), doc, "pages", "Dash")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		"var DashCpuDataset = models.Dataset{",
		`Series: &models.SeriesSpec{`,
		`QueryField: "pluginHealthSeries"`,
		`ChartLayers: []models.ChartLayer{`,
		"gqlsource.NewFrameSource(",
		"cpu.SetSource(",
		"cpu.Refresh()",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted file missing %q:\n%s", want, got)
		}
	}

	parsed, err := goread.ParseSource("dash.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, got)
	}
	if len(parsed.Datasets) != 1 {
		t.Fatalf("expected 1 dataset, got %d", len(parsed.Datasets))
	}
	back := parsed.Datasets[0]
	if !reflect.DeepEqual(back.Series, doc.Datasets[0].Series) {
		t.Errorf("Series = %#v, want %#v", back.Series, doc.Datasets[0].Series)
	}
	if !reflect.DeepEqual(back.ChartLayers, doc.Datasets[0].ChartLayers) {
		t.Errorf("ChartLayers = %#v, want %#v", back.ChartLayers, doc.Datasets[0].ChartLayers)
	}
}

// A series dataset aimed at a non-chart widget binds nothing: the emitted
// binding would call chart seams on a widget that has none.
func TestRoundTrip_SeriesDatasetWrongTargetDropped(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Label", ID: "lbl"})
	doc.Datasets = []models.Dataset{{
		Name:   "cpu",
		Target: "lbl",
		Op:     ops.TableQuery{Field: "pluginHealth"},
		Series: &models.SeriesSpec{QueryField: "pluginHealthSeries", Relative: "6h"},
	}}
	src, err := EmitFile(catalog.New(), doc, "pages", "Dash")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if strings.Contains(string(src), "DashCpuDataset") {
		t.Errorf("series dataset on a Label should be dropped:\n%s", src)
	}
}
