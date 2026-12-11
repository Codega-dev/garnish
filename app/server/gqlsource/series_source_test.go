package gqlsource

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/data"
)

// TestSeriesSource_QueryRoundTrip is the end-to-end test for Phase 6:
// a fake codegen server emits a SeriesResult, SeriesSource decodes it,
// and the chart-binding shape lands intact.
func TestSeriesSource_QueryRoundTrip(t *testing.T) {
	var capturedDoc string
	var capturedVars map[string]any
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		capturedDoc = req.Query
		capturedVars = req.Variables
		// Two series ("cpu_pct" and "mem_pct") each with 2 points.
		const body = `{
			"data": {
				"metricsSeries": {
					"series": [
						{"key": "cpu_pct", "points": [
							{"t": "2026-05-29T00:00:00Z", "v": 12.5},
							{"t": "2026-05-29T00:05:00Z", "v": 18}
						]},
						{"key": "mem_pct", "points": [
							{"t": "2026-05-29T00:00:00Z", "v": 50}
						]}
					]
				}
			}
		}`
		return body, 200
	})

	src := NewSeriesSource(SeriesConfig{
		Endpoint:   srv.URL,
		QueryField: "metricsSeries",
	})
	q := data.SeriesQuery{
		Range:     data.Range{Start: time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 5, 30, 0, 0, 0, 0, time.UTC)},
		Bucket:    5 * time.Minute,
		Aggregate: data.AggAvg,
		Fill:      data.FillNone,
		GroupBy:   []data.SeriesGroupBy{{Column: "name"}},
	}

	var got map[string][]data.SeriesPoint[float64]
	src.Query(q, func(m map[string][]data.SeriesPoint[float64], err error) {
		if err != nil {
			t.Errorf("Query err: %v", err)
		}
		got = m
	})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		src.Poll()
		if got != nil {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if got == nil {
		t.Fatal("Query never delivered")
	}
	if len(got["cpu_pct"]) != 2 || got["cpu_pct"][1].V != 18 {
		t.Errorf("cpu_pct = %+v", got["cpu_pct"])
	}
	if len(got["mem_pct"]) != 1 || got["mem_pct"][0].V != 50 {
		t.Errorf("mem_pct = %+v", got["mem_pct"])
	}

	// The first point's bucket parses back to the expected RFC3339 time.
	if got["cpu_pct"][0].T.UTC() != time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC) {
		t.Errorf("bucket 0 = %v", got["cpu_pct"][0].T)
	}

	// The generated query carries our shorthand bucket and aggregate
	// enum text — sanity check the wire shape, since the chart widgets
	// depend on this exact alignment with the server.
	if capturedVars["bucket"] != "5m" {
		t.Errorf("bucket var = %v, want \"5m\"", capturedVars["bucket"])
	}
	if capturedVars["aggregate"] != "avg" {
		t.Errorf("aggregate var = %v, want \"avg\"", capturedVars["aggregate"])
	}
	gb, _ := json.Marshal(capturedVars["groupBy"])
	if string(gb) != `[{"column":"name"}]` {
		t.Errorf("groupBy var = %s", gb)
	}
	if capturedDoc == "" || !contains(capturedDoc, "metricsSeries") {
		t.Errorf("captured doc missing series field: %s", capturedDoc)
	}
}

// TestSeriesSource_PluginHealthDoc pins the exact document the plugins
// page's state-of-health charts send: queryField "pluginHealthSeries"
// with a metric filter must declare the filter variable as
// PluginHealthFilter (the upperFirst derivation) — the name the omni
// engine generates for `series PluginHealth`.
func TestSeriesSource_PluginHealthDoc(t *testing.T) {
	var capturedDoc string
	var capturedVars map[string]any
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		capturedDoc = req.Query
		capturedVars = req.Variables
		return `{"data": {"pluginHealthSeries": {"series": []}}}`, 200
	})

	src := NewSeriesSource(SeriesConfig{Endpoint: srv.URL, QueryField: "pluginHealthSeries"})
	q := data.SeriesQuery{
		Range:     data.Range{Start: time.Date(2026, 8, 3, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 8, 3, 1, 0, 0, 0, time.UTC)},
		Bucket:    time.Minute,
		Aggregate: data.AggAvg,
		GroupBy:   []data.SeriesGroupBy{{Column: "plugin"}},
		Filter:    map[string]any{"metric": map[string]any{"_eq": "cpu"}},
	}
	delivered := false
	src.Query(q, func(map[string][]data.SeriesPoint[float64], error) { delivered = true })
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !delivered {
		src.Poll()
		time.Sleep(2 * time.Millisecond)
	}
	if !delivered {
		t.Fatal("Query never delivered")
	}

	if !contains(capturedDoc, "$filter: PluginHealthFilter") {
		t.Errorf("doc filter type wrong:\n%s", capturedDoc)
	}
	if !contains(capturedDoc, "pluginHealthSeries(range: $range") {
		t.Errorf("doc field wrong:\n%s", capturedDoc)
	}
	f, _ := json.Marshal(capturedVars["filter"])
	if string(f) != `{"metric":{"_eq":"cpu"}}` {
		t.Errorf("filter var = %s", f)
	}
	gb, _ := json.Marshal(capturedVars["groupBy"])
	if string(gb) != `[{"column":"plugin"}]` {
		t.Errorf("groupBy var = %s", gb)
	}
	if capturedVars["bucket"] != "1m" {
		t.Errorf("bucket var = %v, want 1m", capturedVars["bucket"])
	}
}

func TestSeriesSource_BucketShorthand(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{5 * time.Minute, "5m"},
		{1 * time.Hour, "1h"},
		{24 * time.Hour, "1d"},
		{30 * time.Second, "30s"},
		{7 * 24 * time.Hour, "7d"},
	}
	for _, c := range cases {
		if got := bucketShorthand(c.d); got != c.want {
			t.Errorf("bucketShorthand(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
