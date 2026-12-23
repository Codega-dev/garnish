package gqlpage_test

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"

	"example.com/garnish/app/server/gqlpage"
)

// FakeServer is the shared paging fake the feeds' tests build on: it answers
// a gqlpage paged read from a fixed table of rows, honouring the stateId
// filter, limit and offset it is sent, and records every request so a test
// can check what the feed actually asked the server for.
type FakeServer struct {
	mu       sync.Mutex
	states   map[string]string // state id → name; the workflow the feed resolves
	rows     []map[string]any  // the whole table, in any order
	queries  []string
	vars     []map[string]any
	pageSize int // the page size the read asked for; 0 when DefaultPageSize
}

// NewFake serves the given states and rows.
func NewFake(states map[string]string, rows []map[string]any) *FakeServer {
	return &FakeServer{states: states, rows: rows}
}

var _ gqlpage.Executor = (*FakeServer)(nil)

// Execute implements gqlpage.Executor: it filters, orders and pages the
// table the way the read asked, and records the request.
func (f *FakeServer) Execute(_ context.Context, document string, vars map[string]any) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, document)
	f.vars = append(f.vars, vars)
	field := f.field(document)
	if lim, ok := vars["lim"].(int); ok && (f.pageSize == 0 || lim > f.pageSize) {
		f.pageSize = lim
	}
	off, _ := vars["off"].(int)
	rows := f.match(vars["ids"])
	sort.SliceStable(rows, func(i, j int) bool { return less(rows[i], rows[j]) })
	if off > len(rows) {
		rows = nil
	} else {
		rows = rows[off:]
	}
	if lim, ok := vars["lim"].(int); ok && lim < len(rows) {
		rows = rows[:lim]
	}
	data, err := json.Marshal(map[string]any{field: rows})
	if err != nil {
		return nil, err
	}
	return data, nil
}

// field pulls the root field name out of the recorded query.
func (f *FakeServer) field(document string) string {
	i := strings.Index(document, "{ ")
	if i < 0 {
		return ""
	}
	rest := document[i+2:]
	j := strings.IndexAny(rest, " (")
	if j < 0 {
		return ""
	}
	return rest[:j]
}

// match keeps the rows whose stateId is in ids (an empty or missing ids
// filter keeps everything, as an unfiltered read would). Every row in the
// fake's table belongs to the one table the feeds' reads ask about, so the
// field name only picks the response envelope.
func (f *FakeServer) match(ids any) []map[string]any {
	want := map[string]bool{}
	if list, ok := ids.([]string); ok {
		for _, id := range list {
			want[id] = true
		}
	} else if list, ok := ids.([]any); ok {
		for _, id := range list {
			if s, ok := id.(string); ok {
				want[s] = true
			}
		}
	}
	var out []map[string]any
	for _, r := range f.rows {
		if len(want) > 0 {
			sid, _ := r["stateId"].(string)
			if !want[sid] {
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

// Requests returns the queries and variable sets the feed sent, in order.
func (f *FakeServer) Requests() ([]string, []map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.queries...), append([]map[string]any(nil), f.vars...)
}

// Page size records the largest limit a request asked for.
func (f *FakeServer) Page() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pageSize
}

// less orders rows the way the read's stable order does: createdAt, then id.
func less(a, b map[string]any) bool {
	ca, _ := a["createdAt"].(string)
	cb, _ := b["createdAt"].(string)
	if ca != cb {
		return ca < cb
	}
	ia, _ := a["id"].(string)
	ib, _ := b["id"].(string)
	return ia < ib
}

// IDs returns every row's id in table order.
func IDs(rows []map[string]any) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		id, _ := r["id"].(string)
		out = append(out, id)
	}
	return out
}
