package gqlsource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
)

// SeriesSource wraps the codegen-generated `<series>Series(...)` field
// and presents it as a glimmer data.SeriesSource[float64]. The chart
// widget binds to one of these via SetSource and re-runs Query each
// time the user moves the range / changes the bucket.
//
// **invariant:** every successful Query returns a map whose values are
// in ascending Bucket order — the server's `ORDER BY bucket` is
// honoured end to end.
type SeriesSource struct {
	endpoint   string
	apiKey     string
	queryField string // e.g. "metricsSeries"
	http       *http.Client

	mu      sync.Mutex
	pending []pendingSeriesResult
	changes core.Publisher[data.Change[float64]]
}

type pendingSeriesResult struct {
	done   func(map[string][]data.SeriesPoint[float64], error)
	result map[string][]data.SeriesPoint[float64]
	err    error
}

// SeriesConfig configures a SeriesSource. Endpoint and QueryField are
// required; QueryField is the GraphQL field name the codegen server
// emits for this series (e.g. "salesSeries" for `series Sales`).
type SeriesConfig struct {
	Endpoint   string
	APIKey     string
	QueryField string
	HTTP       *http.Client
}

// NewSeriesSource builds a SeriesSource from cfg.
func NewSeriesSource(cfg SeriesConfig) *SeriesSource {
	httpc := cfg.HTTP
	if httpc == nil {
		httpc = &http.Client{Timeout: defaultTimeout}
	}
	return &SeriesSource{
		endpoint:   cfg.Endpoint,
		apiKey:     cfg.APIKey,
		queryField: cfg.QueryField,
		http:       httpc,
	}
}

// Changes implements data.Source[float64]. The chart subscribes here to
// know when the bound `<series>Events` channel has fired so it can
// re-issue Query.
func (s *SeriesSource) Changes() *core.Publisher[data.Change[float64]] {
	return &s.changes
}

// Query implements data.SeriesSource[float64]. Asynchronous — done
// fires once the HTTP roundtrip completes, marshalled onto the UI
// goroutine via Poll.
func (s *SeriesSource) Query(q data.SeriesQuery, done func(map[string][]data.SeriesPoint[float64], error)) {
	if done == nil {
		return
	}
	go func() {
		out, err := s.runQuery(context.Background(), q)
		s.enqueue(done, out, err)
	}()
}

// Poll satisfies data.Poller. The chart widget calls this on each
// frame to drain results that arrived on background goroutines.
func (s *SeriesSource) Poll() {
	s.mu.Lock()
	pending := s.pending
	s.pending = s.pending[:0]
	s.mu.Unlock()
	for _, p := range pending {
		p.done(p.result, p.err)
	}
}

func (s *SeriesSource) enqueue(done func(map[string][]data.SeriesPoint[float64], error), result map[string][]data.SeriesPoint[float64], err error) {
	s.mu.Lock()
	s.pending = append(s.pending, pendingSeriesResult{done: done, result: result, err: err})
	s.mu.Unlock()
}

// runQuery builds the GraphQL doc + vars, posts to the server, and
// decodes the response into the per-key SeriesPoint map.
func (s *SeriesSource) runQuery(ctx context.Context, q data.SeriesQuery) (map[string][]data.SeriesPoint[float64], error) {
	doc := buildSeriesQueryDoc(s.queryField, len(q.GroupBy) > 0, q.Filter != nil)
	vars := map[string]any{
		"range":     map[string]any{"start": q.Range.Start, "end": q.Range.End},
		"bucket":    bucketShorthand(q.Bucket),
		"aggregate": q.Aggregate.Wire(),
		"fill":      q.Fill.Wire(),
	}
	if len(q.GroupBy) > 0 {
		entries := make([]map[string]any, len(q.GroupBy))
		for i, g := range q.GroupBy {
			m := map[string]any{"column": g.Column}
			if g.Depth > 0 {
				m["ltreeDepth"] = g.Depth
			}
			entries[i] = m
		}
		vars["groupBy"] = entries
	}
	if q.Filter != nil {
		vars["filter"] = q.Filter
	}
	raw, err := doGraphQL(ctx, s.http, s.endpoint, s.apiKey, doc, vars)
	if err != nil {
		return nil, err
	}
	return decodeSeriesResponse(raw, s.queryField)
}

// buildSeriesQueryDoc produces the GraphQL document for one Series
// query. The shape of the variables it expects matches what runQuery
// builds; the `groupBy` / `filter` parameters are only added when
// they are non-empty so the server's default values (or absence) takes
// over for the unused ones.
func buildSeriesQueryDoc(queryField string, hasGroupBy, hasFilter bool) string {
	var b strings.Builder
	b.WriteString("query($range: SeriesRangeInput!, $bucket: String!, $aggregate: SeriesAggregate!, $fill: SeriesFill")
	if hasGroupBy {
		b.WriteString(", $groupBy: [SeriesGroupByInput!]")
	}
	if hasFilter {
		// The filter input is per-series; we send it as JSON without
		// declaring a typed variable — the server engine accepts the
		// generic map shape.
		b.WriteString(", $filter: ")
		b.WriteString(upperFirst(queryField[:len(queryField)-len("Series")]))
		b.WriteString("Filter")
	}
	b.WriteString(") { ")
	b.WriteString(queryField)
	b.WriteString("(range: $range, bucket: $bucket, aggregate: $aggregate, fill: $fill")
	if hasGroupBy {
		b.WriteString(", groupBy: $groupBy")
	}
	if hasFilter {
		b.WriteString(", filter: $filter")
	}
	b.WriteString(") { series { key points { t v } } } }")
	return b.String()
}

// decodeSeriesResponse takes the raw `data` payload and projects out
// the per-key SeriesPoint map.
func decodeSeriesResponse(raw json.RawMessage, queryField string) (map[string][]data.SeriesPoint[float64], error) {
	var shell map[string]struct {
		Series []struct {
			Key    string
			Points []struct {
				T string  `json:"t"`
				V float64 `json:"v"`
			}
		}
	}
	if err := json.Unmarshal(raw, &shell); err != nil {
		return nil, fmt.Errorf("gqlsource: decode series response: %w", err)
	}
	payload, ok := shell[queryField]
	if !ok {
		return nil, fmt.Errorf("gqlsource: response missing field %q", queryField)
	}
	out := make(map[string][]data.SeriesPoint[float64], len(payload.Series))
	for _, g := range payload.Series {
		points := make([]data.SeriesPoint[float64], 0, len(g.Points))
		for _, p := range g.Points {
			t, err := time.Parse(time.RFC3339, p.T)
			if err != nil {
				return nil, fmt.Errorf("gqlsource: bad bucket time %q: %w", p.T, err)
			}
			points = append(points, data.SeriesPoint[float64]{T: t, V: p.V})
		}
		out[g.Key] = points
	}
	return out, nil
}

// bucketShorthand renders a time.Duration as the codegen shorthand the
// server's `bucket:` argument accepts ("5m", "1h", "1d"). Falls back
// to seconds for sub-minute durations.
func bucketShorthand(d time.Duration) string {
	switch {
	case d%(24*time.Hour) == 0:
		return fmt.Sprintf("%dd", d/(24*time.Hour))
	case d%time.Hour == 0:
		return fmt.Sprintf("%dh", d/time.Hour)
	case d%time.Minute == 0:
		return fmt.Sprintf("%dm", d/time.Minute)
	default:
		return fmt.Sprintf("%ds", d/time.Second)
	}
}

// Compile-time assertions.
var (
	_ data.SeriesSource[float64] = (*SeriesSource)(nil)
	_ data.Poller                = (*SeriesSource)(nil)
)

// upperFirst returns s with its first ASCII letter upper-cased. The
// codegen filter input names are "<UpperCamel>Filter" (Persons →
// PersonsFilter, ticketLinks → TicketLinksFilter); the queryField we
// derive them from is lowerCamel ("metricsSeries"), so this is the
// minimal renormalisation we need without dragging in strings.Title's
// deprecated behaviour.
func upperFirst(s string) string {
	if s == "" {
		return s
	}
	c := s[0]
	if c >= 'a' && c <= 'z' {
		return string(c-('a'-'A')) + s[1:]
	}
	return s
}
