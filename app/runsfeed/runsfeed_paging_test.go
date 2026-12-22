package runsfeed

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

// runFake is a GraphQL server that serves the sft workflow lookup and one
// paged table read, honouring the stateId filter, limit and offset it is
// sent — the way the real server does — and records every request.
type runFake struct {
	t     *testing.T
	url   string
	field string
	// states is the workflowStates reply; rows is the whole table.
	states []map[string]any
	rows   []map[string]any

	mu       chan struct{}
	log      []runRequest
	pageSize int // the largest limit any request asked for
}

type runRequest struct {
	query string
	vars  map[string]any
}

func newRunFake(t *testing.T, field string, states []map[string]any, rows []map[string]any) *runFake {
	t.Helper()
	f := &runFake{t: t, field: field, states: states, rows: rows, mu: make(chan struct{}, 1)}
	f.mu <- struct{}{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		<-f.mu
		f.log = append(f.log, runRequest{query: req.Query, vars: req.Variables})
		if lim, ok := req.Variables["lim"].(float64); ok && int(lim) > f.pageSize {
			f.pageSize = int(lim)
		}
		f.mu <- struct{}{}

		var data map[string]any
		switch {
		case strings.Contains(req.Query, "workflowStates"):
			data = map[string]any{"workflowStates": f.states}
		default:
			data = map[string]any{f.field: f.page(req.Variables)}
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
func (f *runFake) page(vars map[string]any) []map[string]any {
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

func (f *runFake) client() *gql.Client { return gql.New(f.url, "") }

func (f *runFake) snapshot() []runRequest {
	<-f.mu
	out := append([]runRequest(nil), f.log...)
	f.mu <- struct{}{}
	return out
}

func (f *runFake) maxLimit() int {
	<-f.mu
	n := f.pageSize
	f.mu <- struct{}{}
	return n
}

// runStates is the sft workflow the fake serves.
func runStates() []map[string]any {
	return []map[string]any{
		{"id": "s-spec", "name": "spec", "turn": "human", "category": "open"},
		{"id": "s-planning", "name": "planning", "turn": "computer", "category": "in_progress"},
		{"id": "s-training", "name": "training", "turn": "computer", "category": "in_progress"},
		{"id": "s-misfits", "name": "misfits", "turn": "human", "category": "open"},
		{"id": "s-done", "name": "done", "turn": "human", "category": "done"},
		{"id": "s-withdrawn", "name": "withdrawn", "turn": "human", "category": "dropped"},
	}
}

// The run feed pages through everything the server holds: 2,500 rows spread
// over several states. Every row must arrive — the old
// unfiltered 1000-row sftTrainings read dropped the rest silently.
func TestFeedReadsEveryRowWanted(t *testing.T) {
	const total = 2500
	states := runStates()
	rows := make([]map[string]any, 0, total)
	for i := 0; i < total; i++ {
		sid := states[i%len(states)]["id"].(string)
		rows = append(rows, map[string]any{
			"id": fmt.Sprintf("run-%04d", i), "stateId": sid,
			"title": fmt.Sprintf("run %d", i), "createdAt": fmt.Sprintf("2026-01-%02dT00:00:00Z", 1+i%28),
		})
	}
	srv := newRunFake(t, "sftTrainings", states, rows)
	feed := Feed{C: srv.client()}

	got, err := feed.Runs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != total {
		t.Fatalf("Runs returned %d runs, want all %d", len(got), total)
	}
	seen := map[string]bool{}
	for _, r := range got {
		seen[r.ID] = true
	}
	for _, row := range rows {
		if !seen[row["id"].(string)] {
			t.Fatalf("run %s never arrived", row["id"])
		}
	}
	if len(srv.snapshot()) < 3 {
		t.Errorf("the read made %d request(s) for %d rows; it must page", len(srv.snapshot()), total)
	}
}

// Every request the feed makes carries the state filter, and no request asks
// for more rows than the page size. The feed reads every state, so the
// filter covers the whole workflow.
func TestFeedAsksServerForStates(t *testing.T) {
	const total = 2500
	states := runStates()
	rows := make([]map[string]any, 0, total)
	for i := 0; i < total; i++ {
		sid := states[i%len(states)]["id"].(string)
		rows = append(rows, map[string]any{"id": fmt.Sprintf("run-%04d", i), "stateId": sid})
	}
	srv := newRunFake(t, "sftTrainings", states, rows)
	feed := Feed{C: srv.client()}

	if _, err := feed.Runs(context.Background()); err != nil {
		t.Fatal(err)
	}
	wanted := map[string]bool{}
	for _, s := range states {
		wanted[s["id"].(string)] = true
	}
	runs := 0
	for _, req := range srv.snapshot() {
		if !strings.Contains(req.query, "sftTrainings(") {
			continue
		}
		runs++
		if !strings.Contains(req.query, "stateId: {_in: $ids}") {
			t.Errorf("an sftTrainings request carries no state filter: %s", req.query)
		}
		ids, ok := req.vars["ids"].([]any)
		if !ok || len(ids) == 0 {
			t.Fatalf("an sftTrainings request sent no state ids: %v", req.vars)
		}
		for _, id := range ids {
			s, _ := id.(string)
			if !wanted[s] {
				t.Errorf("the state filter asks for %v, which is not an sft state", s)
			}
		}
		if lim, ok := req.vars["lim"].(float64); !ok || lim > 200 {
			t.Errorf("an sftTrainings request asks for limit %v, more than the page size", req.vars["lim"])
		}
	}
	if runs == 0 {
		t.Fatal("no sftTrainings request was sent")
	}
	if srv.maxLimit() > 200 {
		t.Errorf("the feed asked for a page of %d, more than the page size", srv.maxLimit())
	}
}
