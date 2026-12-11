package gqlsource

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/data"
)

// fetchAgg runs Fetch and waits for its asynchronous done callback, polling
// the source on the UI-thread drain like the Tree would.
func fetchAgg(t *testing.T, s *AggregateSource) (float64, error) {
	t.Helper()
	type result struct {
		v   float64
		err error
	}
	ch := make(chan result, 1)
	s.Fetch(func(v float64, e error) { ch <- result{v, e} })
	deadline := time.After(5 * time.Second)
	tick := time.NewTicker(2 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case r := <-ch:
			return r.v, r.err
		case <-tick.C:
			s.Poll()
		case <-deadline:
			t.Fatal("Fetch did not invoke done within 5s")
			return 0, nil
		}
	}
}

func TestAggregateBuildQuery(t *testing.T) {
	count := buildAggregateQuery("ticketsAggregate", AggCount, "", nil)
	for _, want := range []string{"ticketsAggregate", "aggregate {", "count"} {
		if !strings.Contains(count, want) {
			t.Errorf("count query missing %q: %s", want, count)
		}
	}
	if strings.Contains(count, "filter:") {
		t.Errorf("unfiltered count query should carry no filter: %s", count)
	}

	sum := buildAggregateQuery("ticketsAggregate", AggSum, "amount", map[string]any{"groupId": "g-1"})
	for _, want := range []string{`filter: {`, `groupId: "g-1"`, "sum { amount }"} {
		if !strings.Contains(sum, want) {
			t.Errorf("sum query missing %q: %s", want, sum)
		}
	}
}

func TestAggregateFetchCount(t *testing.T) {
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		return `{"data":{"ticketsAggregate":{"aggregate":{"count":7}}}}`, 200
	})
	s := NewAggregateSource(AggregateConfig{Endpoint: srv.URL, Query: "ticketsAggregate", Func: AggCount})
	v, err := fetchAgg(t, s)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if v != 7 {
		t.Errorf("count = %v, want 7", v)
	}
}

func TestAggregateFetchSum(t *testing.T) {
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		return `{"data":{"ordersAggregate":{"aggregate":{"sum":{"amount":60}}}}}`, 200
	})
	s := NewAggregateSource(AggregateConfig{Endpoint: srv.URL, Query: "ordersAggregate", Func: AggSum, Column: "amount"})
	v, err := fetchAgg(t, s)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if v != 60 {
		t.Errorf("sum = %v, want 60", v)
	}
}

func TestAggregateSumOverZeroRowsIsZero(t *testing.T) {
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		// The engine's nullable sum object is null when no rows match.
		return `{"data":{"ordersAggregate":{"aggregate":{"sum":null}}}}`, 200
	})
	s := NewAggregateSource(AggregateConfig{Endpoint: srv.URL, Query: "ordersAggregate", Func: AggSum, Column: "amount"})
	v, err := fetchAgg(t, s)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if v != 0 {
		t.Errorf("sum over zero rows = %v, want 0", v)
	}
}

func TestAggregateSetFilterReFetches(t *testing.T) {
	var queries []string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		queries = append(queries, req.Query)
		return `{"data":{"ticketsAggregate":{"aggregate":{"count":3}}}}`, 200
	})
	s := NewAggregateSource(AggregateConfig{Endpoint: srv.URL, Query: "ticketsAggregate", Func: AggCount})

	reloads := 0
	s.Changes().Subscribe(func(data.Change[float64]) { reloads++ })

	if _, err := fetchAgg(t, s); err != nil {
		t.Fatalf("initial fetch: %v", err)
	}
	s.SetFilter(map[string]any{"status": "open"})
	if reloads != 1 {
		t.Fatalf("SetFilter fired %d reloads, want 1", reloads)
	}
	if _, err := fetchAgg(t, s); err != nil {
		t.Fatalf("post-filter fetch: %v", err)
	}
	if len(queries) < 2 || !strings.Contains(queries[len(queries)-1], `status: "open"`) {
		t.Errorf("last query did not carry the new filter: %v", queries)
	}
}

func TestAggregateSetFilterEqualIsNoOp(t *testing.T) {
	s := NewAggregateSource(AggregateConfig{Endpoint: "http://srv", Query: "ticketsAggregate", Func: AggCount})
	reloads := 0
	s.Changes().Subscribe(func(data.Change[float64]) { reloads++ })
	s.SetFilter(map[string]any{"status": "open"})
	s.SetFilter(map[string]any{"status": "open"})
	if reloads != 1 {
		t.Errorf("equal SetFilter fired %d reloads, want 1", reloads)
	}
}

func TestAggregateSubQuery(t *testing.T) {
	if got := aggregateSubQuery("ticketsAggregate"); got != "subscription { ticketsEvents { eventType } }" {
		t.Errorf("aggregateSubQuery = %q", got)
	}
}
