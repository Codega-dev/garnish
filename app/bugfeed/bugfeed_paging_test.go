package bugfeed

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/server/gql"
)

// pagedFake is a GraphQL server that serves a workflowStates lookup and one
// paged table read, honouring the stateId filter, limit and offset it is
// sent — the way the real server does — and records every request.
type pagedFake struct {
	t     *testing.T
	url   string
	field string
	// states is the workflowStates reply; rows is the whole table.
	states []map[string]any
	rows   []map[string]any

	mu  chan struct{}
	log []pagedRequest
	// pageSize is the largest limit any request asked for.
	pageSize int
}

type pagedRequest struct {
	query string
	vars  map[string]any
}

func newPagedFake(t *testing.T, field string, states []map[string]any, rows []map[string]any) *pagedFake {
	t.Helper()
	f := &pagedFake{t: t, field: field, states: states, rows: rows, mu: make(chan struct{}, 1)}
	f.mu <- struct{}{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		<-f.mu
		f.log = append(f.log, pagedRequest{query: req.Query, vars: req.Variables})
		if lim, ok := req.Variables["lim"].(float64); ok && int(lim) > f.pageSize {
			f.pageSize = int(lim)
		}
		f.mu <- struct{}{}

		var data map[string]any
		switch {
		case strings.Contains(req.Query, "workflowStates"):
			data = map[string]any{"workflowStates": f.states}
		default:
			data = map[string]any{f.field: f.page(req.Query, req.Variables)}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

// page serves one page of the table: the state filter, the stable order
// (createdAt, then id), limit and offset.
func (f *pagedFake) page(query string, vars map[string]any) []map[string]any {
	<-f.mu
	rows := make([]map[string]any, len(f.rows))
	copy(rows, f.rows)
	f.mu <- struct{}{}
	if ids, ok := vars["ids"].([]any); ok && len(ids) > 0 {
		want := map[string]bool{}
		for _, id := range ids {
			if s, ok := id.(string); ok {
				want[s] = true
			}
		}
		kept := rows[:0]
		for _, r := range rows {
			if sid, _ := r["stateId"].(string); want[sid] {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	sort.SliceStable(rows, func(i, j int) bool {
		ca, _ := rows[i]["createdAt"].(string)
		cb, _ := rows[j]["createdAt"].(string)
		if ca != cb {
			return ca < cb
		}
		ia, _ := rows[i]["id"].(string)
		ib, _ := rows[j]["id"].(string)
		return ia < ib
	})
	off, _ := vars["off"].(float64)
	if int(off) > len(rows) {
		return nil
	}
	rows = rows[int(off):]
	if lim, ok := vars["lim"].(float64); ok && int(lim) < len(rows) {
		rows = rows[:int(lim)]
	}
	return rows
}

func (f *pagedFake) client() *gql.Client { return gql.New(f.url, "") }

func (f *pagedFake) snapshot() []pagedRequest {
	<-f.mu
	out := append([]pagedRequest(nil), f.log...)
	f.mu <- struct{}{}
	return out
}

func (f *pagedFake) maxLimit() int {
	<-f.mu
	n := f.pageSize
	f.mu <- struct{}{}
	return n
}

// The bug feed pages through everything the server holds: 2,500 rows spread
// over several states, of which the feed shows the three a person's turn.
// Every matching row must arrive — the old unfiltered 1000-row bugs read dropped
// the rest silently.
func TestFeedReadsEveryRowWanted(t *testing.T) {
	const total = 2500
	all := states()
	showing := map[string]bool{"s-needs": true, "s-proposed": true, "s-applied": true}
	rows := make([]map[string]any, 0, total)
	for i := 0; i < total; i++ {
		sid := all[i%len(all)]["id"].(string)
		rows = append(rows, map[string]any{
			"id": fmt.Sprintf("bug-%04d", i), "stateId": sid, "title": fmt.Sprintf("bug %d", i),
		})
	}
	srv := newPagedFake(t, "bugs", all, rows)
	feed := Feed{C: srv.client()}

	want := 0
	for _, r := range rows {
		if showing[r["stateId"].(string)] {
			want++
		}
	}
	got, err := feed.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != want {
		t.Fatalf("Open returned %d bugs, want every one of the %d in the shown states", len(got), want)
	}
	seen := map[string]bool{}
	for _, b := range got {
		seen[b.ID] = true
	}
	for _, r := range rows {
		if showing[r["stateId"].(string)] && !seen[r["id"].(string)] {
			t.Fatalf("bug %s in a shown state never arrived", r["id"])
		}
	}
	if len(srv.snapshot()) < 3 {
		t.Errorf("the read made %d request(s) for %d matching rows; it must page", len(srv.snapshot()), want)
	}
}

// Every request the feed makes carries the state filter, and no request asks
// for more rows than the page size.
func TestFeedAsksServerForStates(t *testing.T) {
	const total = 2500
	all := states()
	rows := make([]map[string]any, 0, total)
	for i := 0; i < total; i++ {
		sid := all[i%len(all)]["id"].(string)
		rows = append(rows, map[string]any{"id": fmt.Sprintf("bug-%04d", i), "stateId": sid})
	}
	srv := newPagedFake(t, "bugs", all, rows)
	feed := Feed{C: srv.client()}

	if _, err := feed.Open(context.Background()); err != nil {
		t.Fatal(err)
	}
	wanted := map[string]bool{"s-needs": true, "s-proposed": true, "s-applied": true}
	bugs := 0
	for _, req := range srv.snapshot() {
		if !strings.Contains(req.query, "bugs(") {
			continue
		}
		bugs++
		if !strings.Contains(req.query, "stateId: {_in: $ids}") {
			t.Errorf("a bugs request carries no state filter: %s", req.query)
		}
		ids, ok := req.vars["ids"].([]any)
		if !ok || len(ids) == 0 {
			t.Fatalf("a bugs request sent no state ids: %v", req.vars)
		}
		for _, id := range ids {
			s, _ := id.(string)
			if !wanted[s] {
				t.Errorf("the state filter asks for %v, which is not a state a person's turn", s)
			}
		}
		if lim, ok := req.vars["lim"].(float64); !ok || lim > 200 {
			t.Errorf("a bugs request asks for limit %v, more than the page size", req.vars["lim"])
		}
	}
	if bugs == 0 {
		t.Fatal("no bugs request was sent")
	}
	if srv.maxLimit() > 200 {
		t.Errorf("the feed asked for a page of %d, more than the page size", srv.maxLimit())
	}
}
