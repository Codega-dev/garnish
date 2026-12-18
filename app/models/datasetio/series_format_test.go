package datasetio

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

func TestSeriesFormatRoundTrip(t *testing.T) {
	cases := []struct {
		name         string
		format       string
		decimals     int
		fromFraction bool
	}{
		{"number", "number", 2, false},
		{"currency", "currency", 2, false},
		{"percent", "percent", 2, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ds := models.Dataset{
				Name:   "series_" + tc.name,
				Target: "chart",
				Series: &models.SeriesSpec{
					QueryField:   "samplesSeries",
					Relative:     "7d",
					Format:       tc.format,
					Decimals:     tc.decimals,
					FromFraction: tc.fromFraction,
				},
			}
			got := roundTrip(t, ds)
			if !reflect.DeepEqual(got.Series, ds.Series) {
				t.Errorf("Series = %#v, want %#v", got.Series, ds.Series)
			}
		})
	}

	plain := models.Dataset{
		Name:   "plain",
		Target: "chart",
		Series: &models.SeriesSpec{QueryField: "samplesSeries", Relative: "7d"},
	}
	text := Emit(plain)
	for _, forbidden := range []string{"Format:", "Decimals:", "FromFraction:"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("a series with no format should not emit %q:\n%s", forbidden, text)
		}
	}
}

func TestSeriesBindingEmitsFormat(t *testing.T) {
	formatted := models.Dataset{
		Name:   "spend",
		Target: "chart",
		Series: &models.SeriesSpec{
			QueryField: "spendSeries",
			Relative:   "7d",
			Format:     "currency",
			Decimals:   2,
		},
	}
	out, err := emitSeriesBinding(formatted, BindContext{})
	if err != nil {
		t.Fatalf("emitSeriesBinding: %v", err)
	}
	parseStmts(t, out)
	for _, want := range []string{`Format: "currency"`, "Decimals: 2"} {
		if !strings.Contains(out, want) {
			t.Errorf("emitted binding is missing %q\n--- got ---\n%s", want, out)
		}
	}

	plain := models.Dataset{
		Name:   "spend",
		Target: "chart",
		Series: &models.SeriesSpec{QueryField: "spendSeries", Relative: "7d"},
	}
	out, err = emitSeriesBinding(plain, BindContext{})
	if err != nil {
		t.Fatalf("emitSeriesBinding: %v", err)
	}
	for _, forbidden := range []string{"Format:", "Decimals:", "FromFraction:"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("a binding with no format should not emit %q\n--- got ---\n%s", forbidden, out)
		}
	}
}
