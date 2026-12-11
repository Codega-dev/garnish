package datasetio

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/models"
)

// A series dataset must survive the dataset-var round trip: emit the var,
// parse it back, and get the same spec and layers — including a const rule
// layer and absolute bounds. A configured chart that loses its binding on
// save is the failure this guards.
func TestEmitParse_SeriesDatasetRoundTrip(t *testing.T) {
	want := models.Dataset{
		Name:   "objSamples",
		Target: "samples",
		Series: &models.SeriesSpec{
			QueryField:  "objectiveSamplesSeries",
			Relative:    "7d",
			Bucket:      "24h",
			Aggregates:  []string{"avg"},
			Fill:        "NONE",
			GroupBy:     []models.SeriesGroupBy{{Column: "objectiveId"}},
			ValueColumn: "value",
			Unit:        "",
		},
		ChartLayers: []models.ChartLayer{
			{Mark: "line", X: "time", Y: "avg"},
			{Mark: "rule", Value: 0.5, Horizontal: true},
		},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if !reflect.DeepEqual(got[0].Series, want.Series) {
		t.Errorf("Series = %#v, want %#v", got[0].Series, want.Series)
	}
	if !reflect.DeepEqual(got[0].ChartLayers, want.ChartLayers) {
		t.Errorf("ChartLayers = %#v, want %#v", got[0].ChartLayers, want.ChartLayers)
	}
}

func TestEmitParse_SeriesAbsoluteBoundsRoundTrip(t *testing.T) {
	start := time.Unix(1726000000, 0)
	end := time.Unix(1726086400, 0)
	want := models.Dataset{
		Name:   "frozen",
		Target: "chart",
		Series: &models.SeriesSpec{
			QueryField: "samplesSeries",
			Start:      start,
			End:        end,
			GroupBy:    []models.SeriesGroupBy{{Column: "path", Depth: 2}},
		},
		ChartLayers: []models.ChartLayer{{
			Mark: "band", Y: "avg", Spread: "stddev", Count: "count",
			Uncertainty: "sd", Alpha: 0.3, Hidden: true,
			Step: "before", Nulls: "zero", Stack: "percent",
			YAxis: 1, Stat: "rolling", Window: 7, Degree: 2,
			BinRule: "sturges", BinCount: 20, Level: 0.95,
			Color: "red", Label: "band",
		}},
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+Emit(want)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if !reflect.DeepEqual(got[0].Series, want.Series) {
		t.Errorf("Series = %#v, want %#v", got[0].Series, want.Series)
	}
	if !reflect.DeepEqual(got[0].ChartLayers, want.ChartLayers) {
		t.Errorf("ChartLayers = %#v, want %#v", got[0].ChartLayers, want.ChartLayers)
	}
}

// A series filter must survive the round trip and reach the emitted
// binding: the wizard authors it, the save keeps it, the query applies it.
func TestEmitParse_SeriesFilterRoundTrip(t *testing.T) {
	want := models.Dataset{
		Name:   "objSamples",
		Target: "samples",
		Series: &models.SeriesSpec{
			QueryField: "objectiveSamplesSeries",
			Relative:   "7d",
			Bucket:     "24h",
			Aggregates: []string{"avg"},
			Filter:     models.SeriesFilterCanonical("objectiveId", "obj-1"),
		},
		ChartLayers: []models.ChartLayer{{Mark: "line", X: "time", Y: "avg"}},
	}
	emitted := Emit(want)
	if !strings.Contains(emitted, `Filter: "`) || !strings.Contains(emitted, "objectiveId") {
		t.Errorf("emitted var missing the filter predicate:\n%s", emitted)
	}
	got, err := Parse("roundtrip.go", []byte("package p\n\n"+emitted))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	if got[0].Series.Filter != want.Series.Filter {
		t.Errorf("Filter = %q, want %q", got[0].Series.Filter, want.Series.Filter)
	}
}

// A legacy single-slice literal migrates to the equality it names, so
// charts configured before the rule editor keep their slice on save.
func TestParse_SeriesFilterLegacyMigrates(t *testing.T) {
	src := "package p\n\nvar d = models.Dataset{Name: \"s\", Target: \"c\", Series: models.SeriesSpec{Filter: &models.SeriesFilter{Column: \"objectiveId\", Value: \"obj-1\"}}}\n"
	got, err := Parse("legacy.go", []byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("parsed %d datasets, want 1", len(got))
	}
	want := models.SeriesFilterCanonical("objectiveId", "obj-1")
	if got[0].Series.Filter != want {
		t.Errorf("Filter = %q, want %q", got[0].Series.Filter, want)
	}
}
