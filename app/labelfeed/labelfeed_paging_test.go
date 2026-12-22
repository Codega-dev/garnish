package labelfeed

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

// labelFake is a GraphQL server that serves the labels workflow lookup and
// one paged table read, honouring the stateId filter, limit and offset it
// is sent — the way the real server does — and records every request.
type labelFake struct {
	t     *testing.T
	url   string
	field string
	// states is the workflowStates reply; rows is the whole table.
	states []map[string]any
	rows   []map[string]any

	mu       chan struct{}
	log      []labelRequest
	pageSize int // the largest limit any request asked for
}

type labelRequest struct {
	query string
	vars  map[string]any
}

func newLabelFake(t *testing.T, field string, states []map[string]any, rows []map[string]any) *labelFake {
	t.Helper()
	f := &labelFake{t: t, field: field, states: states, rows: rows, mu: make(chan struct{}, 1)}
	f.mu <- struct{}{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		<-f.mu
		f.log = append(f.log, labelRequest{query: req.Query, vars: req.Variables})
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
func (f *labelFake) page(vars map[string]any) []map[string]any {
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

func (f *labelFake) client() *gql.Client { return gql.New(f.url, "") }

func (f *labelFake) snapshot() []labelRequest {
	<-f.mu
	out := append([]labelRequest(nil), f.log...)
	f.mu <- struct{}{}
	return out
}

func (f *labelFake) maxLimit() int {
	<-f.mu
	n := f.pageSize
	f.mu <- struct{}{}
	return n
}

// labelStates is the labels workflow the fake serves: the open state the
// queue shows plus the terminal ones.
func labelStates() []map[string]any {
	return []map[string]any{
		{"id": "s-detected", "name": "detected"},
		{"id": "s-confirmed", "name": "confirmed"},
		{"id": "s-dismissed", "name": "dismissed"},
		{"id": "s-malformed", "name": "malformed"},
		{"id": "s-auto", "name": "auto_resolved"},
	}
}

// The label feed pages through everything the server holds: 2,500 rows
// spread over several states, of which the open queue shows detected. Every
// matching row must arrive — the old unfiltered 1000-row labels read dropped the
// rest silently.
func TestFeedReadsEveryRowWanted(t *testing.T) {
	const total = 2500
	states := labelStates()
	rows := make([]map[string]any, 0, total)
	for i := 0; i < total; i++ {
		sid := states[i%len(states)]["id"].(string)
		rows = append(rows, map[string]any{
			"id": fmt.Sprintf("label-%04d", i), "stateId": sid, "title": fmt.Sprintf("label %d", i),
		})
	}
	srv := newLabelFake(t, "labels", states, rows)
	feed := Feed{C: srv.client()}

	want := 0
	for _, r := range rows {
		if r["stateId"] == "s-detected" {
			want++
		}
	}
	got, err := feed.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != want {
		t.Fatalf("Open returned %d labels, want every one of the %d detected rows", len(got), want)
	}
	seen := map[string]bool{}
	for _, l := range got {
		seen[l.ID] = true
	}
	for _, r := range rows {
		if r["stateId"] == "s-detected" && !seen[r["id"].(string)] {
			t.Fatalf("label %s in detected never arrived", r["id"])
		}
	}
	if len(srv.snapshot()) < 3 {
		t.Errorf("the read made %d request(s) for %d matching rows; it must page", len(srv.snapshot()), want)
	}
}

// Every request the feed makes carries the state filter, and no request asks
// for more rows than the page size. Open shows only detected labels, so each
// labels request asks for exactly the detected state's id and no other state
// it would then discard.
func TestFeedAsksServerForStates(t *testing.T) {
	const total = 2500
	states := labelStates()
	rows := make([]map[string]any, 0, total)
	for i := 0; i < total; i++ {
		sid := states[i%len(states)]["id"].(string)
		rows = append(rows, map[string]any{"id": fmt.Sprintf("label-%04d", i), "stateId": sid})
	}
	srv := newLabelFake(t, "labels", states, rows)
	feed := Feed{C: srv.client()}

	if _, err := feed.Open(context.Background()); err != nil {
		t.Fatal(err)
	}
	detected := ""
	for _, s := range states {
		if s["name"] == StateDetected {
			detected, _ = s["id"].(string)
		}
	}
	if detected == "" {
		t.Fatalf("the fake workflow has no %s state", StateDetected)
	}
	labels := 0
	for _, req := range srv.snapshot() {
		if !strings.Contains(req.query, "labels(") {
			continue
		}
		labels++
		if !strings.Contains(req.query, "stateId: {_in: $ids}") {
			t.Errorf("a labels request carries no state filter: %s", req.query)
		}
		ids, ok := req.vars["ids"].([]any)
		if !ok || len(ids) == 0 {
			t.Fatalf("a labels request sent no state ids: %v", req.vars)
		}
		if len(ids) != 1 || ids[0] != detected {
			t.Errorf("the state filter asks for %v, want exactly the detected state %q Open shows", ids, detected)
		}
		if lim, ok := req.vars["lim"].(float64); !ok || lim > 200 {
			t.Errorf("a labels request asks for limit %v, more than the page size", req.vars["lim"])
		}
	}
	if labels == 0 {
		t.Fatal("no labels request was sent")
	}
	if srv.maxLimit() > 200 {
		t.Errorf("the feed asked for a page of %d, more than the page size", srv.maxLimit())
	}
}
