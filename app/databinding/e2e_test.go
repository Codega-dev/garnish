package databinding_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/inputs"
)

// ticket is one row in the fake backend's tickets table.
type ticket struct {
	id      string
	groupID string
	status  string
}

var e2eTickets = []ticket{
	{"t1", "g-1", "open"},
	{"t2", "g-1", "closed"},
	{"t3", "g-2", "open"},
	{"t4", "g-2", "open"},
}

// matchTickets returns the rows whose groupId/status match the inline filter
// literal baked into the GraphQL query text (gqlsource emits
// `filter: {groupId: "g-1", status: "open"}`). An absent key is a wildcard.
func matchTickets(query string) []ticket {
	wantGroup := extractFilter(query, "groupId")
	wantStatus := extractFilter(query, "status")
	var out []ticket
	for _, tk := range e2eTickets {
		if wantGroup != "" && tk.groupID != wantGroup {
			continue
		}
		if wantStatus != "" && tk.status != wantStatus {
			continue
		}
		out = append(out, tk)
	}
	return out
}

// extractFilter pulls a clause's value out of a query string, tolerating the
// nested operator shape gqlsource emits, e.g. `groupId: {_eq: "g-1"}` — it
// finds the key, then the first quoted string after it.
func extractFilter(query, key string) string {
	i := strings.Index(query, key+":")
	if i < 0 {
		return ""
	}
	rest := query[i+len(key)+1:]
	q := strings.IndexByte(rest, '"')
	if q < 0 {
		return ""
	}
	rest = rest[q+1:]
	j := strings.IndexByte(rest, '"')
	if j < 0 {
		return ""
	}
	return rest[:j]
}

// e2eServer answers both the tickets list query and the ticketsAggregate
// count query from the same in-memory table, honouring the inline filter.
func e2eServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		rows := matchTickets(req.Query)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.Query, "ticketsAggregate") {
			fmt.Fprintf(w, `{"data":{"ticketsAggregate":{"aggregate":{"count":%d}}}}`, len(rows))
			return
		}
		var b strings.Builder
		for i, tk := range rows {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `{"id":%q,"groupId":%q,"status":%q}`, tk.id, tk.groupID, tk.status)
		}
		fmt.Fprintf(w, `{"data":{"tickets":[%s]}}`, b.String())
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// observable is a fake widget value with a change publisher — stands in for an
// Autocomplete (status) or a Tree selection (master row).
type observable struct {
	val  string
	subs []func()
}

func (o *observable) read() any                  { return o.val }
func (o *observable) subscribe(fn func()) func() { o.subs = append(o.subs, fn); return func() {} }
func (o *observable) set(v string) {
	o.val = v
	for _, fn := range o.subs {
		fn()
	}
}

// pollTickets pages the rows source and returns the row keys, polling the
// source's UI-thread drain like a Tree would.
func pollTickets(t *testing.T, s *gqlsource.Source) []string {
	t.Helper()
	ch := make(chan []string, 1)
	s.Page("", 0, 0, func(p inputs.Page, err error) {
		keys := make([]string, len(p.Items))
		for i, r := range p.Items {
			keys[i] = string(r.Key)
		}
		ch <- keys
	})
	deadline := time.After(5 * time.Second)
	tick := time.NewTicker(2 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case keys := <-ch:
			return keys
		case <-tick.C:
			s.Poll()
		case <-deadline:
			t.Fatal("tickets page did not resolve in 5s")
			return nil
		}
	}
}

// waitCount polls the value binding until count reads want, or fails.
func waitCount(t *testing.T, b *databinding.Binding, count *float64, want float64) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	tick := time.NewTicker(2 * time.Millisecond)
	defer tick.Stop()
	for {
		if *count == want {
			return
		}
		select {
		case <-tick.C:
			b.Poll()
		case <-deadline:
			t.Fatalf("count never reached %v (last %v)", want, *count)
		}
	}
}

// TestEndToEnd_RowsAndValueCascade proves the full round-trip with the real
// gqlsource sources and the databinding runtime: a status dropdown + a master
// group selection drive a detail tickets source (rows-sink) and a count
// Label (value-sink). It exercises legs [1]–[8], the null-operand policy, and
// the cascade when the master selection changes.
func TestEndToEnd_RowsAndValueCascade(t *testing.T) {
	srv, _ := e2eServer(t)

	status := &observable{val: "open"}
	master := &observable{val: ""} // nothing selected yet

	// Shared filter spec for both the rows and the value binding.
	filters := func() []databinding.FilterBinding {
		return []databinding.FilterBinding{
			{Key: "status", Read: status.read, Subscribe: status.subscribe, Op: "_eq", OnEmpty: databinding.DropClause},
			{Key: "groupId", Read: master.read, Subscribe: master.subscribe, Op: "_eq", OnEmpty: databinding.SkipQuery},
		}
	}

	// Rows-sink: the detail tickets source. Activated like a visible Tree
	// would: a dormant source never reloads on SetFilter, so without this
	// the master selection would rebuild the filter and fetch nothing.
	ticketsSrc := gqlsource.New(gqlsource.Config{
		Endpoint: srv.URL, Query: "tickets",
		Fields: []gqlsource.Field{{Name: "status", Column: inputs.TreeColumn{Title: "Status"}}},
	})
	ticketsSrc.Activate()
	rowsBinding := databinding.Bind(databinding.Config{Source: ticketsSrc, Filters: filters(), Debounce: databinding.Immediate})
	defer rowsBinding.Close()

	// Value-sink: the count Label.
	var count float64 = -1
	countSrc := gqlsource.NewAggregateSource(gqlsource.AggregateConfig{
		Endpoint: srv.URL, Query: "ticketsAggregate", Func: gqlsource.AggCount,
	})
	valueBinding := databinding.BindValue(databinding.ValueConfig{
		Source:   countSrc,
		Set:      func(v float64) { count = v },
		Filters:  filters(),
		Debounce: databinding.Immediate,
	})
	defer valueBinding.Close()

	// [null operand] master unselected → SkipQuery: the value sink shows 0
	// and the rows source is suspended, so the detail pages empty.
	waitCount(t, valueBinding, &count, 0)
	if got := pollTickets(t, ticketsSrc); len(got) != 0 {
		t.Fatalf("with no master selected, detail rows = %v, want empty (SkipQuery)", got)
	}

	// [1]→[8] Select a master group. Both bindings rebuild the filter
	// {status: open, groupId: g-1} and push it; the detail refetches filtered
	// (only the open ticket t1), the count Label updates to 1.
	master.set("g-1")
	if got := pollTickets(t, ticketsSrc); len(got) != 1 || got[0] != "t1" {
		t.Fatalf("after selecting g-1, detail rows = %v, want [t1] (g-1 + open)", got)
	}
	waitCount(t, valueBinding, &count, 1)

	// [cascade] Flip the status dropdown to closed: {status: closed, groupId:
	// g-1} → the detail shows t2 and the count tracks it.
	status.set("closed")
	if got := pollTickets(t, ticketsSrc); len(got) != 1 || got[0] != "t2" {
		t.Fatalf("after status=closed, detail rows = %v, want [t2]", got)
	}
	waitCount(t, valueBinding, &count, 1)

	// [DropClause] Clear the status operand: it is dropped from the filter, so
	// the query is {groupId: g-1} and both g-1 tickets (t1, t2) match.
	status.set("")
	if got := pollTickets(t, ticketsSrc); len(got) != 2 {
		t.Fatalf("with status dropped, detail rows = %v, want 2 (t1,t2)", got)
	}
	waitCount(t, valueBinding, &count, 2)

	// Deselect the master again → SkipQuery suspends the detail and zeroes the
	// count, even though status carries no constraint.
	master.set("")
	waitCount(t, valueBinding, &count, 0)
	if got := pollTickets(t, ticketsSrc); len(got) != 0 {
		t.Fatalf("after deselecting master, detail rows = %v, want empty", got)
	}
}
