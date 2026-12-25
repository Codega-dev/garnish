package gqlsource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"example.com/garnish/app/server/gqlws"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
)

// AggregateFunc names the scalar reduction an AggregateSource computes — the
// `count`, `sum`, or `avg` field of the engine's `<table>Aggregate` query.
type AggregateFunc string

const (
	// AggCount counts rows matching the filter. Column is ignored.
	AggCount AggregateFunc = "count"
	// AggSum sums Column over the matching rows.
	AggSum AggregateFunc = "sum"
	// AggAvg averages Column over the matching rows.
	AggAvg AggregateFunc = "avg"
)

// AggregateConfig configures an AggregateSource. Endpoint and Query are
// required. Query is the aggregate query field the engine emits for a table
// (e.g. "ticketsAggregate"). For AggSum / AggAvg, Column is the camelCase
// GraphQL field name to reduce (e.g. "amount"); it is ignored for AggCount.
type AggregateConfig struct {
	Endpoint string
	APIKey   string
	Query    string        // aggregate query field, e.g. "ticketsAggregate"
	Func     AggregateFunc // count | sum | avg
	Column   string        // sum/avg target field; ignored for count
	Filter   map[string]any
	HTTP     *http.Client
}

// AggregateSource wraps the codegen-generated `<table>Aggregate(filter){
// aggregate { count | sum{col} | avg{col} } }` field and presents it as a
// single scalar value with the same SetFilter / reload shape as the paging
// Source. It is the value-sink feed: a scalar widget (Label / Badge) shows
// the result, and the binding runtime re-fetches when the filter changes or
// a backend event fires.
//
// **invariant:** Fetch resolves to the numeric value of the configured
// aggregate function over the rows matching the current filter; a sum/avg
// over zero matching rows (the engine returns null) resolves to 0.
type AggregateSource struct {
	endpoint  string
	apiKey    string
	query     string
	fn        AggregateFunc
	column    string
	queryText string
	wsURL     string
	subQuery  string
	http      *http.Client

	mu      sync.Mutex
	filter  map[string]any
	pending []pendingAggResult
	changes core.Publisher[data.Change[float64]]
}

type pendingAggResult struct {
	done  func(float64, error)
	value float64
	err   error
}

// Compile-time assertions: the aggregate source is a data.Source[float64]
// whose results are drained on the UI goroutine via Poll.
var (
	_ data.Source[float64] = (*AggregateSource)(nil)
	_ data.Poller          = (*AggregateSource)(nil)
)

// NewAggregateSource builds an AggregateSource from cfg.
func NewAggregateSource(cfg AggregateConfig) *AggregateSource {
	httpc := cfg.HTTP
	if httpc == nil {
		httpc = &http.Client{Timeout: defaultTimeout}
	}
	fn := cfg.Func
	if fn == "" {
		fn = AggCount
	}
	filter := cloneFilter(cfg.Filter)
	return &AggregateSource{
		endpoint:  cfg.Endpoint,
		apiKey:    cfg.APIKey,
		query:     cfg.Query,
		fn:        fn,
		column:    cfg.Column,
		queryText: buildAggregateQuery(cfg.Query, fn, cfg.Column, filter),
		wsURL:     gqlws.Endpoint(cfg.Endpoint),
		subQuery:  aggregateSubQuery(cfg.Query),
		http:      httpc,
		filter:    filter,
	}
}

// Changes implements data.Source[float64]. The value-sink subscribes here;
// SetFilter, Reload, and Watch publish a ChangeReload so the sink re-fetches.
func (s *AggregateSource) Changes() *core.Publisher[data.Change[float64]] { return &s.changes }

// Poll drains results that arrived from background Fetch goroutines. Must be
// called on the UI goroutine. Implements data.Poller.
func (s *AggregateSource) Poll() {
	s.mu.Lock()
	pending := s.pending
	s.pending = s.pending[:0]
	s.mu.Unlock()
	for _, p := range pending {
		p.done(p.value, p.err)
	}
}

// Fetch runs the aggregate query and delivers the scalar value. Asynchronous:
// it returns immediately and invokes done from a goroutine once the HTTP
// round-trip completes; done is drained on the UI goroutine via Poll.
func (s *AggregateSource) Fetch(done func(float64, error)) {
	if done == nil {
		return
	}
	s.mu.Lock()
	queryText := s.queryText
	s.mu.Unlock()
	go func() {
		v, err := s.run(context.Background(), queryText)
		s.enqueue(done, v, err)
	}()
}

// SetFilter swaps the source's filter literal and publishes a ChangeReload so
// the bound sink re-fetches. No-op when the filter is unchanged — the same
// double-fetch guard the paging Source applies.
func (s *AggregateSource) SetFilter(filter map[string]any) {
	s.mu.Lock()
	if filtersEqual(s.filter, filter) {
		s.mu.Unlock()
		return
	}
	s.filter = cloneFilter(filter)
	s.queryText = buildAggregateQuery(s.query, s.fn, s.column, s.filter)
	s.mu.Unlock()
	s.Reload()
}

// Reload publishes a ChangeReload so the bound sink re-fetches. Call it after
// a mutation the source has no finer signal for.
func (s *AggregateSource) Reload() {
	s.changes.Publish(data.Change[float64]{Kind: data.ChangeReload})
}

// Watch keeps the table's `<table>Events` subscription open and republishes
// every backend change as a ChangeReload so the bound sink re-fetches. Blocks
// until ctx is cancelled or the source is no longer in use; run it in its own
// goroutine. Like Source.Watch it does not keep its source alive (see that
// method's invariant).
func (s *AggregateSource) Watch(ctx context.Context) {
	ctx, stop, ref := untilCollected(ctx, s)
	defer stop()
	wsURL, apiKey, subQuery := s.wsURL, s.apiKey, s.subQuery
	s = nil
	gqlws.Watch(ctx, wsURL, apiKey, subQuery, func() {
		if src := ref.Value(); src != nil {
			src.Reload()
		}
	})
}

func (s *AggregateSource) enqueue(done func(float64, error), value float64, err error) {
	s.mu.Lock()
	s.pending = append(s.pending, pendingAggResult{done: done, value: value, err: err})
	s.mu.Unlock()
}

// run posts the aggregate query and decodes the single scalar.
func (s *AggregateSource) run(ctx context.Context, queryText string) (float64, error) {
	raw, err := doGraphQL(ctx, s.http, s.endpoint, s.apiKey, queryText, nil)
	if err != nil {
		return 0, err
	}
	return decodeAggregate(raw, s.query, s.fn, s.column)
}

// buildAggregateQuery assembles the `<field>(filter:{…}){ aggregate { … } }`
// document. count selects the scalar directly; sum/avg select the per-column
// sub-object `sum { <col> }`. A non-empty filter is inlined as a GraphQL
// object literal in the same camelCase shape the paging query uses.
func buildAggregateQuery(queryField string, fn AggregateFunc, column string, filter map[string]any) string {
	var sel string
	switch fn {
	case AggSum, AggAvg:
		sel = string(fn) + " { " + column + " }"
	default: // AggCount and any unknown func fall back to count
		sel = "count"
	}
	args := ""
	if len(filter) > 0 {
		args = "(filter: " + gqlObjectLiteral(filter) + ")"
	}
	return fmt.Sprintf("query { %s%s { aggregate { %s } } }", queryField, args, sel)
}

// aggregateSubQuery returns the `<table>Events` subscription text for the
// aggregate's table, derived from the "<table>Aggregate" query field name.
func aggregateSubQuery(queryField string) string {
	table := strings.TrimSuffix(queryField, "Aggregate")
	return fmt.Sprintf("subscription { %sEvents { eventType } }", table)
}

// decodeAggregate projects the single scalar out of the aggregate response.
// For count it reads `aggregate.count`; for sum/avg it reads
// `aggregate.<fn>.<column>`. A null sub-object (no matching rows) is 0.
func decodeAggregate(raw json.RawMessage, queryField string, fn AggregateFunc, column string) (float64, error) {
	var shell map[string]struct {
		Aggregate map[string]json.RawMessage `json:"aggregate"`
	}
	if err := json.Unmarshal(raw, &shell); err != nil {
		return 0, fmt.Errorf("gqlsource: decode aggregate response: %w", err)
	}
	outer, ok := shell[queryField]
	if !ok {
		return 0, fmt.Errorf("gqlsource: response missing field %q", queryField)
	}
	switch fn {
	case AggSum, AggAvg:
		raw, ok := outer.Aggregate[string(fn)]
		if !ok || isJSONNull(raw) {
			return 0, nil
		}
		var byCol map[string]float64
		if err := json.Unmarshal(raw, &byCol); err != nil {
			return 0, fmt.Errorf("gqlsource: decode aggregate %s: %w", fn, err)
		}
		return byCol[column], nil
	default:
		raw, ok := outer.Aggregate["count"]
		if !ok || isJSONNull(raw) {
			return 0, nil
		}
		var v float64
		if err := json.Unmarshal(raw, &v); err != nil {
			return 0, fmt.Errorf("gqlsource: decode aggregate count: %w", err)
		}
		return v, nil
	}
}

// isJSONNull reports whether raw is the JSON literal null.
func isJSONNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}
