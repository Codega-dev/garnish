package gqlsource

import (
	"context"

	"example.com/garnish/internal/testwait"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// The record source had tests for the QUERY TEXT it builds and nothing for what
// it does with a response. Everything a running detail form depends on lives on
// that side: which id a fetch is for, whether a row lands, whether Changes fires
// so bound fields re-apply, and what happens when the answer is "no such row" or
// "the server said no". This file covers the fetch→Poll→Changes path against a
// real HTTP server.

// recordJSON builds the by-id response shape fetchRecord expects.
func recordJSON(queryField, row string) string {
	return fmt.Sprintf(`{"data":{"%sByID":%s}}`, queryField, row)
}

// drainOnce Polls until n changes have been published or the deadline passes.
// Fetches land on a background goroutine and are applied by Poll (the UI
// goroutine), so a test has to pump exactly as a bound container does.
func drainOnce(t *testing.T, s *RecordSource, changes *int, want int) {
	t.Helper()
	testwait.UntilDo(t, 2*time.Second, "changes to be published", s.Poll, func() bool {
		return *changes >= want
	})
	s.Poll()
}

// recordServer is gqlServer plus an answer for the `_access` probe the
// source now runs before its first fetch: these fakes have no `_access`
// field, so the probe reports a row type without one and the fetch stays the
// plain query the tests were written against.
func recordServer(t *testing.T, respond func(*http.Request, gqlRequest) (string, int)) *httptest.Server {
	t.Helper()
	return gqlServer(t, func(r *http.Request, req gqlRequest) (string, int) {
		if strings.Contains(req.Query, "__type") {
			return `{"data":{"__type":{"fields":[]}}}`, 200
		}
		return respond(r, req)
	})
}

// countChanges subscribes a counter to the source's Changes publisher.
func countChanges(s *RecordSource) *int {
	n := 0
	s.Changes().Subscribe(func(struct{}) { n++ })
	return &n
}

// The happy path end to end: point the source at an id, and after a Poll the
// row is readable and one change has fired so the bound fields re-apply.
func TestRecordSource_FetchesTheRowAndPublishesOneChange(t *testing.T) {
	srv := recordServer(t, func(r *http.Request, req gqlRequest) (string, int) {
		if got := req.Variables["id"]; got != "t-1" {
			t.Errorf("query ran for id %v, want t-1", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer key-1" {
			t.Errorf("Authorization = %q, want the configured bearer token", got)
		}
		return recordJSON("tickets", `{"id":"t-1","title":"Dropdown hangs"}`), 200
	})
	s := NewRecord(RecordConfig{Endpoint: srv.URL, APIKey: "key-1", Query: "tickets", Fields: []string{"title"}})
	changes := countChanges(s)

	s.SetID("t-1")
	drainOnce(t, s, changes, 1)

	if got := s.Row()["title"]; got != "Dropdown hangs" {
		t.Errorf("Row()[title] = %v, want the fetched value", got)
	}
	if s.ID() != "t-1" {
		t.Errorf("ID() = %q, want t-1", s.ID())
	}
}

// SetAPIKeyFn is how a page survives a token refresh: the key is resolved per
// request, not captured once at construction.
func TestRecordSource_ResolvesTheAPIKeyPerRequest(t *testing.T) {
	var seen []string
	var mu sync.Mutex
	srv := recordServer(t, func(r *http.Request, req gqlRequest) (string, int) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Authorization"))
		mu.Unlock()
		return recordJSON("tickets", `{"id":"t-1"}`), 200
	})
	key := "first"
	s := NewRecord(RecordConfig{Endpoint: srv.URL, APIKey: "stale", Query: "tickets"})
	s.SetAPIKeyFn(func() string { return key })
	changes := countChanges(s)

	s.SetID("t-1")
	drainOnce(t, s, changes, 1)
	key = "second"
	s.Reload()
	drainOnce(t, s, changes, 2)

	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || seen[0] != "Bearer first" || seen[1] != "Bearer second" {
		t.Errorf("keys sent = %q, want the resolver's value at each request", seen)
	}
}

// A deleted (or never-existing) id resolves to null, which is not an error. The
// row has to clear AND publish, or the form goes on showing the row before it —
// the worst possible outcome, since it looks like live data.
func TestRecordSource_MissingRowClearsAndPublishes(t *testing.T) {
	body := recordJSON("tickets", `{"id":"t-1","title":"Dropdown hangs"}`)
	srv := recordServer(t, func(*http.Request, gqlRequest) (string, int) { return body, 200 })
	s := NewRecord(RecordConfig{Endpoint: srv.URL, Query: "tickets", Fields: []string{"title"}})
	changes := countChanges(s)

	s.SetID("t-1")
	drainOnce(t, s, changes, 1)

	body = recordJSON("tickets", `null`)
	s.SetID("gone")
	drainOnce(t, s, changes, 2)

	if row := s.Row(); row != nil {
		t.Errorf("Row() = %v after the id resolved to null, want nil so the fields blank", row)
	}
}

// A failed fetch must not be mistaken for an empty record: leaving the last good
// row in place and publishing nothing keeps the form showing what it last knew,
// rather than blanking every field because the network blipped.
func TestRecordSource_FailedFetchKeepsTheLastRow(t *testing.T) {
	fail := false
	srv := recordServer(t, func(*http.Request, gqlRequest) (string, int) {
		if fail {
			return `{"errors":[{"message":"boom"}]}`, 200
		}
		return recordJSON("tickets", `{"id":"t-1","title":"Dropdown hangs"}`), 200
	})
	s := NewRecord(RecordConfig{Endpoint: srv.URL, Query: "tickets", Fields: []string{"title"}})
	changes := countChanges(s)

	s.SetID("t-1")
	drainOnce(t, s, changes, 1)

	fail = true
	errc := make(chan error, 1)
	s.Fetch(func(err error) { errc <- err })
	var got error
	testwait.UntilDo(t, 2*time.Second, "the failing fetch's done callback", s.Poll, func() bool {
		select {
		case got = <-errc:
			return true
		default:
			return false
		}
	})
	if got == nil {
		t.Error("done was called with a nil error for a failed fetch")
	}
	if *changes != 1 {
		t.Errorf("a failed fetch published %d changes, want 0 more than the successful one", *changes-1)
	}
	if v := s.Row()["title"]; v != "Dropdown hangs" {
		t.Errorf("Row()[title] = %v after a failed fetch, want the last good value", v)
	}
}

// Two fetches in flight, the FIRST one slower. Nothing orders the responses —
// each fetch runs on its own goroutine and appends to the same pending queue —
// so the stale answer can arrive last and win. The visible symptom is a detail
// form that shows the previously selected row: it looks like an off-by-one in
// the selection, and the actual cause is in neither the selection nor the form.
//
// The source is pointed at "b", so "b" is what it must end up showing however
// the responses interleave.
func TestRecordSource_LateResponseForAnAbandonedIDIsDropped(t *testing.T) {
	release := make(chan struct{})
	var once sync.Once
	srv := recordServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		if req.Variables["id"] == "a" {
			<-release // hold the first request open until "b" has landed
			return recordJSON("tickets", `{"id":"a","title":"the row we left"}`), 200
		}
		return recordJSON("tickets", `{"id":"b","title":"the row we are on"}`), 200
	})
	s := NewRecord(RecordConfig{Endpoint: srv.URL, Query: "tickets", Fields: []string{"title"}})
	changes := countChanges(s)

	s.SetID("a")
	s.SetID("b")
	drainOnce(t, s, changes, 1) // "b" answers first

	once.Do(func() { close(release) })
	// Give the abandoned fetch time to land and be drained.
	testwait.Stays(t, time.Second, "an abandoned response to be ignored", func() bool {
		s.Poll()
		return s.ID() == "b" && s.Row()["title"] == "the row we are on"
	})

	if s.ID() != "b" {
		t.Fatalf("ID() = %q, want b", s.ID())
	}
	if v := s.Row()["title"]; v != "the row we are on" {
		t.Errorf("Row()[title] = %v — a response for the abandoned id overwrote the current row", v)
	}
}

// Clearing is the "no record" state a create form and a deselected master both
// land in. It must publish, so the fields blank rather than keeping the last
// row's values.
func TestRecordSource_ClearingPublishesTheBlankState(t *testing.T) {
	srv := recordServer(t, func(*http.Request, gqlRequest) (string, int) {
		return recordJSON("tickets", `{"id":"t-1","title":"Dropdown hangs"}`), 200
	})
	s := NewRecord(RecordConfig{Endpoint: srv.URL, Query: "tickets", Fields: []string{"title"}})
	changes := countChanges(s)

	s.SetID("t-1")
	drainOnce(t, s, changes, 1)
	s.SetID("")
	drainOnce(t, s, changes, 2)

	if row := s.Row(); row != nil {
		t.Errorf("Row() = %v after SetID(\"\"), want nil", row)
	}
	if s.ID() != "" {
		t.Errorf("ID() = %q after clearing, want empty", s.ID())
	}
}

// Re-selecting the row already shown must not re-query — a master widget
// re-publishing its selection on every repaint would otherwise put the source
// in a fetch loop. Reload is the explicit "I know, fetch it again" door.
func TestRecordSource_SameIDDoesNotRefetchButReloadDoes(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	srv := recordServer(t, func(*http.Request, gqlRequest) (string, int) {
		mu.Lock()
		requests++
		mu.Unlock()
		return recordJSON("tickets", `{"id":"t-1","title":"Dropdown hangs"}`), 200
	})
	s := NewRecord(RecordConfig{Endpoint: srv.URL, Query: "tickets", Fields: []string{"title"}})
	changes := countChanges(s)

	s.SetID("t-1")
	drainOnce(t, s, changes, 1)
	s.SetID("t-1")
	s.SetID("t-1")
	testwait.Stays(t, 20*time.Millisecond, "no duplicate request for the same id", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return requests == 1
	})
	s.Poll()

	mu.Lock()
	n := requests
	mu.Unlock()
	if n != 1 {
		t.Errorf("%d requests for the same id, want 1", n)
	}

	s.Reload()
	drainOnce(t, s, changes, 2)
	mu.Lock()
	n = requests
	mu.Unlock()
	if n != 2 {
		t.Errorf("%d requests after Reload, want 2", n)
	}
}

// Fetch with no id set is the state a keyless scope sits in before its host
// calls SetRecordID. It must answer the caller and stay off the network — the
// by-id query with an empty id is a guaranteed server error, and a scope waiting
// for an id is a normal state, not a failure.
func TestRecordSource_FetchWithNoIDNeverHitsTheServer(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	srv := recordServer(t, func(*http.Request, gqlRequest) (string, int) {
		mu.Lock()
		requests++
		mu.Unlock()
		return recordJSON("tickets", `null`), 200
	})
	s := NewRecord(RecordConfig{Endpoint: srv.URL, Query: "tickets"})

	done := make(chan error, 1)
	s.Fetch(func(err error) { done <- err })
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("done err = %v, want nil for a no-op fetch", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Fetch with no id never invoked done — a caller waiting on it would hang")
	}
	mu.Lock()
	defer mu.Unlock()
	if requests != 0 {
		t.Errorf("%d requests with no id set, want 0", requests)
	}
}

// Row hands out a copy. A caller that mutates what it reads — an Apply closure
// stashing the row, a write-back patch — must not be editing the source's own
// state behind its back.
func TestRecordSource_RowIsACopy(t *testing.T) {
	srv := recordServer(t, func(*http.Request, gqlRequest) (string, int) {
		return recordJSON("tickets", `{"id":"t-1","title":"Dropdown hangs"}`), 200
	})
	s := NewRecord(RecordConfig{Endpoint: srv.URL, Query: "tickets", Fields: []string{"title"}})
	changes := countChanges(s)
	s.SetID("t-1")
	drainOnce(t, s, changes, 1)

	s.Row()["title"] = "clobbered"
	if v := s.Row()["title"]; v != "Dropdown hangs" {
		t.Errorf("Row()[title] = %v — the caller mutated the source's row", v)
	}
}

// A relation path travels the whole way: the projection nests it into a
// sub-selection, the server answers with a nested object, and RecordValue reads
// it back out. Asserted against a real request/response rather than a
// hand-built map, because the two halves are emitted and parsed by different
// code and only agree by convention.
func TestRecordSource_RelationPathNestsInTheQueryAndReadsBackOut(t *testing.T) {
	var mu sync.Mutex
	var query string
	srv := recordServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		mu.Lock()
		query = req.Query
		mu.Unlock()
		return recordJSON("tickets", `{"id":"t-1","title":"Dropdown hangs","owner":{"name":"Ada"}}`), 200
	})
	s := NewRecord(RecordConfig{Endpoint: srv.URL, Query: "tickets", Fields: []string{"title", "owner.name"}})
	changes := countChanges(s)
	s.SetID("t-1")
	drainOnce(t, s, changes, 1)

	mu.Lock()
	got := query
	mu.Unlock()
	if want := "owner { name }"; !strings.Contains(got, want) {
		t.Errorf("query %q does not nest the relation as %q", got, want)
	}
	if v := RecordValue(s.Row(), "owner.name"); v != "Ada" {
		t.Errorf("RecordValue(owner.name) = %v, want Ada", v)
	}
}

// A row type carrying `_access` is selected with it; one without stays the
// plain query. The probe answer is remembered per source.
func TestRecordSource_SelectsAccessOnlyWhenRowTypeHasIt(t *testing.T) {
	var mu sync.Mutex
	var queries []string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		mu.Lock()
		queries = append(queries, req.Query)
		mu.Unlock()
		if strings.Contains(req.Query, "__type") {
			return `{"data":{"__type":{"fields":[{"name":"_access"}]}}}`, 200
		}
		return recordJSON("tickets", `{"id":"t-1","title":"T","_access":{"writable":["title"],"delete":true,"moves":[]}}`), 200
	})
	s := NewRecord(RecordConfig{Endpoint: srv.URL, Query: "tickets", Fields: []string{"title"}})
	changes := countChanges(s)
	s.SetID("t-1")
	drainOnce(t, s, changes, 1)
	s.Reload()
	drainOnce(t, s, changes, 2)

	mu.Lock()
	defer mu.Unlock()
	if len(queries) != 3 {
		t.Fatalf("%d requests = %v, want probe + 2 fetches", len(queries), queries)
	}
	for _, q := range queries[1:] {
		if !strings.Contains(q, "_access { writable delete moves }") {
			t.Errorf("fetch query %q does not select _access", q)
		}
	}
	if acc, ok := AccessOf(s.Row()); !ok || len(acc.Writable) != 1 || acc.Writable[0] != "title" || !acc.Delete {
		t.Errorf("Row _access decoded as %+v, ok=%v", acc, ok)
	}
}

// Update sends the generic update<T> mutation with the caller's fields.
func TestRecordSource_UpdateSendsUpdateMutation(t *testing.T) {
	var gotQuery string
	var gotVars map[string]any
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		gotQuery, gotVars = req.Query, req.Variables
		return `{"data":{"updateTickets":{"id":"t-1"}}}`, 200
	})
	s := NewRecord(RecordConfig{Endpoint: srv.URL, Query: "tickets"})
	if err := s.Update(context.Background(), "t-1", map[string]any{"assigneeId": "u-9"}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !strings.Contains(gotQuery, "mutation($id: ID!, $input: TicketsUpdateInput!){ updateTickets(id: $id, input: $input){ id } }") {
		t.Errorf("mutation = %q", gotQuery)
	}
	if gotVars["id"] != "t-1" {
		t.Errorf("id var = %v, want t-1", gotVars["id"])
	}
	in, _ := gotVars["input"].(map[string]any)
	if in["assigneeId"] != "u-9" || len(in) != 1 {
		t.Errorf("input = %v, want only assigneeId", gotVars["input"])
	}
}
