package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

func layerDS(l models.ChartLayer) models.Dataset {
	return models.Dataset{
		Name: "s", Target: "chart",
		Series:      &models.SeriesSpec{QueryField: "sSeries", Aggregates: []string{"count"}},
		ChartLayers: []models.ChartLayer{l},
	}
}

func TestChartLayerStrokeRoundTrips(t *testing.T) {
	for _, w := range []string{"dashed", "dotted"} {
		ds := layerDS(models.ChartLayer{Mark: "line", X: "time", Y: "count", Stroke: w})
		src := Emit(ds)
		if !strings.Contains(src, `Stroke: "`+w+`"`) {
			t.Fatalf("Stroke not emitted:\n%s", src)
		}
		if got := roundTrip(t, ds); got.ChartLayers[0].Stroke != w {
			t.Errorf("Stroke = %q, want %q", got.ChartLayers[0].Stroke, w)
		}
	}
}

func TestChartLayerInnerRadiusRoundTrips(t *testing.T) {
	ds := layerDS(models.ChartLayer{Mark: "arc", Y: "count", InnerRadius: 0.68})
	if src := Emit(ds); !strings.Contains(src, "InnerRadius: 0.68") {
		t.Fatalf("InnerRadius not emitted:\n%s", src)
	}
	got := roundTrip(t, ds).ChartLayers[0]
	if got.Mark != "arc" || got.InnerRadius != 0.68 {
		t.Errorf("layer = %+v", got)
	}
}

func TestSolidStrokeAndZeroRadiusOmitted(t *testing.T) {
	plain := Emit(layerDS(models.ChartLayer{Mark: "line", X: "time", Y: "count"}))
	solid := Emit(layerDS(models.ChartLayer{Mark: "line", X: "time", Y: "count", Stroke: "solid"}))
	if plain != solid {
		t.Errorf("solid changed the emission:\n%s\n%s", plain, solid)
	}
	if strings.Contains(plain, "Stroke") || strings.Contains(plain, "InnerRadius") {
		t.Errorf("defaults emitted:\n%s", plain)
	}
}

func TestUnknownChartLayerKeyStillFails(t *testing.T) {
	src := "package p\n\nimport \"example.com/garnish/app/models\"\n\nvar D = models.Dataset{Name: \"s\", ChartLayers: []models.ChartLayer{{Mark: \"line\", Bogus: 1}}}\n"
	if _, err := Parse("p.go", []byte(src)); err == nil {
		t.Fatal("unknown key accepted")
	}
}

func TestBindSeriesWritesStrokeAndArcConsts(t *testing.T) {
	got := chartLayerLiteral(models.ChartLayer{Mark: "line", Stroke: "dashed"})
	if !strings.Contains(got, "Stroke: charts.StrokeDashed") {
		t.Errorf("dashed: %s", got)
	}
	if got := chartLayerLiteral(models.ChartLayer{Stroke: "dotted"}); !strings.Contains(got, "charts.StrokeDotted") {
		t.Errorf("dotted: %s", got)
	}
	got = chartLayerLiteral(models.ChartLayer{Mark: "arc", InnerRadius: 0.68})
	if !strings.Contains(got, "Mark: charts.MarkArc") || !strings.Contains(got, "InnerRadius: 0.68") {
		t.Errorf("arc: %s", got)
	}
}
