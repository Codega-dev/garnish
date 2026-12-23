package ticketboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/tickets"
)

// extrasFake is an httptest GraphQL server answering the extras request:
// it records every document and its variables, can hold answers behind a
// gate, counts how many requests overlap, and can answer an error.
type extrasFake struct {
	*httptest.Server

	mu       sync.Mutex
	reqs     []extrasReq
	active   int
	maxAct   int
	gate     chan struct{}
	fail     bool
	tiers    map[string]string
	children []map[string]any
}

type extrasReq struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables"`
}

func newExtrasFake(t *testing.T) *extrasFake {
	t.Helper()
	f := &extrasFake{tiers: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req extrasReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		f.reqs = append(f.reqs, req)
		f.active++
		if f.active > f.maxAct {
			f.maxAct = f.active
		}
		gate := f.gate
		f.mu.Unlock()
		if gate != nil {
			<-gate
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.active--
		w.Header().Set("Content-Type", "application/json")
		if f.fail {
			_ = json.NewEncoder(w).Encode(map[string]any{"errors": []any{map[string]any{"message": "query budget spent"}}})
			return
		}
		out := map[string]any{}
		for _, k := range tieredKinds {
			ids, ok := req.Variables[k.Field].([]any)
			if !ok {
				continue
			}
			rows := []any{}
			for _, id := range ids {
				rows = append(rows, map[string]any{"id": id, "execTier": nilIfEmpty(f.tiers[id.(string)])})
			}
			out[k.Field] = rows
		}
		out["children"] = f.children
		_ = json.NewEncoder(w).Encode(map[string]any{"data": out})
	}))
	t.Cleanup(f.Server.Close)
	return f
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (f *extrasFake) requests() []extrasReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]extrasReq(nil), f.reqs...)
}

func child(parent, category string) map[string]any {
	return map[string]any{"parentId": parent, "state": map[string]any{"category": category}}
}

// waitDrain waits until the cache reports new answers.
func waitDrain(t *testing.T, e *Extras, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !e.Drain() {
		if time.Now().After(deadline) {
			t.Fatalf("extras did not %s in time", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// waitRequests waits until the fake has seen n requests.
func waitRequests(t *testing.T, f *extrasFake, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(f.requests()) < n {
		if time.Now().After(deadline) {
			t.Fatalf("fake saw %d extras request(s), want %d", len(f.requests()), n)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// settle lets any stray request arrive before a count is checked.
func settle() { time.Sleep(60 * time.Millisecond) }

func varIDs(req extrasReq, name string) []string {
	raw, _ := req.Variables[name].([]any)
	var out []string
	for _, v := range raw {
		out = append(out, v.(string))
	}
	sort.Strings(out)
	return out
}

// boardIDs is a board holding tasks, epic tasks and other kinds.
func boardIDs() map[string][]string {
	return map[string][]string{
		"tasks":     {"k2", "k1"},
		"epictasks": {"pt1"},
		"plans":     {"p1", "p2"},
		"bugs":      {"b1"},
	}
}

// TestExtras_OneRequestWithThreeAliases: a board with tasks, epic tasks
// and other kinds sends one request with the tasks, epicTasks and
// children aliases: the typed ids per tiered kind, every id as a parent.
// The answers land: tiers by id, children counted.
func TestExtras_OneRequestWithThreeAliases(t *testing.T) {
	f := newExtrasFake(t)
	f.tiers["pt1"] = "mid"
	f.tiers["k1"] = "high"
	f.children = []map[string]any{child("p1", "done"), child("p1", "open"), child("p1", "in_progress")}
	e := NewExtras(f.URL, func() string { return "tok" }, nil, f.Client())
	if !e.Want(boardIDs()) {
		t.Fatal("Want with a new set reported no request")
	}
	waitDrain(t, e, "answer")
	settle()
	reqs := f.requests()
	if len(reqs) != 1 {
		t.Fatalf("one board made %d extras requests, want 1", len(reqs))
	}
	q := reqs[0].Query
	for _, alias := range []string{
		"tasks: tasks(filter: {id: {_in: $tasks}}) { id execTier }",
		"epicTasks: epicTasks(filter: {id: {_in: $epicTasks}}) { id execTier }",
		"children: tickets(filter: {parentId: {_in: $parents}}) { parentId state { category } }",
	} {
		if !strings.Contains(q, alias) {
			t.Errorf("document %q lacks %q", q, alias)
		}
	}
	if got := strings.Join(varIDs(reqs[0], "tasks"), ","); got != "k1,k2" {
		t.Errorf("tasks ids = %s, want k1,k2", got)
	}
	if got := strings.Join(varIDs(reqs[0], "epicTasks"), ","); got != "pt1" {
		t.Errorf("epicTasks ids = %s, want pt1", got)
	}
	if got := strings.Join(varIDs(reqs[0], "parents"), ","); got != "b1,k1,k2,p1,p2,pt1" {
		t.Errorf("parent ids = %s, want every card's id", got)
	}
	if e.Tier("pt1") != "mid" || e.Tier("k1") != "high" || e.Tier("k2") != "" || e.Tier("p1") != "" {
		t.Errorf("tiers = pt1 %q k1 %q k2 %q p1 %q, want mid, high, none, none", e.Tier("pt1"), e.Tier("k1"), e.Tier("k2"), e.Tier("p1"))
	}
	if done, total, ok := e.Children("p1"); !ok || done != 1 || total != 3 {
		t.Errorf("Children(p1) = %d, %d, %v, want 1 of 3", done, total, ok)
	}
	if _, _, ok := e.Children("p2"); ok {
		t.Error("Children(p2) ok for a ticket with no children")
	}
}

// TestExtras_KindWithNoIDsHasNoAlias: a board with no tiered kinds asks
// for children alone; an empty board sends nothing.
func TestExtras_KindWithNoIDsHasNoAlias(t *testing.T) {
	f := newExtrasFake(t)
	e := NewExtras(f.URL, nil, nil, f.Client())
	if e.Want(map[string][]string{}) {
		t.Error("Want with no ids reported a request")
	}
	settle()
	if n := len(f.requests()); n != 0 {
		t.Fatalf("an empty board made %d extras requests, want none", n)
	}
	e.Want(map[string][]string{"plans": {"p1"}})
	waitDrain(t, e, "answer")
	q := f.requests()[0].Query
	if strings.Contains(q, "execTier") || strings.Contains(q, "$tasks") || strings.Contains(q, "$epicTasks") {
		t.Errorf("a board with no tiered kinds sent tier aliases: %s", q)
	}
	if !strings.Contains(q, "children: tickets(") {
		t.Errorf("document lacks the children alias: %s", q)
	}
}

// TestExtras_UnchangedIDsSendNothingRefreshSendsOne: the same set again
// (in another order) sends nothing; Refresh sends exactly one more.
func TestExtras_UnchangedIDsSendNothingRefreshSendsOne(t *testing.T) {
	f := newExtrasFake(t)
	e := NewExtras(f.URL, nil, nil, f.Client())
	e.Want(boardIDs())
	waitDrain(t, e, "answer")
	same := boardIDs()
	same["tasks"] = []string{"k1", "k2", "k1"}
	if e.Want(same) {
		t.Error("Want with the same set reported a request")
	}
	settle()
	if n := len(f.requests()); n != 1 {
		t.Fatalf("an unchanged set made %d requests in all, want 1", n)
	}
	e.Refresh()
	waitDrain(t, e, "answer the refresh")
	settle()
	if n := len(f.requests()); n != 2 {
		t.Fatalf("Refresh made %d requests in all, want 2", n)
	}
}

// TestExtras_NeverTwoAtOnce: changes during a request (a new set, a
// Refresh) wait for it and cause exactly one more, for the latest set.
func TestExtras_NeverTwoAtOnce(t *testing.T) {
	f := newExtrasFake(t)
	f.gate = make(chan struct{})
	e := NewExtras(f.URL, nil, nil, f.Client())
	e.Want(map[string][]string{"plans": {"p1"}})
	waitRequests(t, f, 1)
	e.Want(map[string][]string{"plans": {"p1", "p2"}})
	e.Refresh()
	e.Want(map[string][]string{"plans": {"p1", "p3"}})
	settle()
	if n := len(f.requests()); n != 1 {
		t.Fatalf("%d requests started while one was in flight, want 1", n)
	}
	f.mu.Lock()
	gate := f.gate
	f.gate = nil
	f.mu.Unlock()
	close(gate)
	waitRequests(t, f, 2)
	deadline := time.Now().Add(5 * time.Second)
	for {
		e.mu.Lock()
		busy := e.inflight
		e.mu.Unlock()
		if !busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the follow-up request never landed")
		}
		time.Sleep(2 * time.Millisecond)
	}
	settle()
	reqs := f.requests()
	if len(reqs) != 2 {
		t.Fatalf("changes during a request caused %d more, want 1", len(reqs)-1)
	}
	if got := strings.Join(varIDs(reqs[1], "parents"), ","); got != "p1,p3" {
		t.Errorf("follow-up asked after %s, want the latest set p1,p3", got)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.maxAct != 1 {
		t.Errorf("%d requests overlapped, want never more than 1", f.maxAct)
	}
}

// TestExtras_DroppedChildrenNotCounted: total counts children not in
// category dropped, done those in category done; a ticket whose only
// children are dropped has no counted children.
func TestExtras_DroppedChildrenNotCounted(t *testing.T) {
	f := newExtrasFake(t)
	f.children = []map[string]any{
		child("p1", "done"), child("p1", "dropped"), child("p1", "open"), child("p1", "done"), child("p1", "in_progress"),
		child("p2", "dropped"),
		child("p3", "done"), child("p3", "done"),
	}
	e := NewExtras(f.URL, nil, nil, f.Client())
	e.Want(map[string][]string{"plans": {"p1", "p2", "p3"}})
	waitDrain(t, e, "answer")
	if done, total, ok := e.Children("p1"); !ok || done != 2 || total != 4 {
		t.Errorf("Children(p1) = %d, %d, %v, want 2 of 4 (the dropped child not counted)", done, total, ok)
	}
	if _, _, ok := e.Children("p2"); ok {
		t.Error("Children(p2) ok for a ticket whose only child is dropped")
	}
	if done, total, ok := e.Children("p3"); !ok || done != 2 || total != 2 {
		t.Errorf("Children(p3) = %d, %d, %v, want 2 of 2", done, total, ok)
	}
}

// TestExtras_FailureKeepsAnswersAndDoesNotLoop: a failed request keeps
// the previous answers, reports nothing new and is not retried on its
// own; the next Want, even with the same set, sends again.
func TestExtras_FailureKeepsAnswersAndDoesNotLoop(t *testing.T) {
	f := newExtrasFake(t)
	f.tiers["pt1"] = "mid"
	f.children = []map[string]any{child("p1", "done")}
	e := NewExtras(f.URL, nil, nil, f.Client())
	ids := map[string][]string{"epictasks": {"pt1"}, "plans": {"p1"}}
	e.Want(ids)
	waitDrain(t, e, "answer")
	f.mu.Lock()
	f.fail = true
	f.mu.Unlock()
	e.Refresh()
	waitRequests(t, f, 2)
	time.Sleep(200 * time.Millisecond)
	if n := len(f.requests()); n != 2 {
		t.Fatalf("a failed request was retried on its own: %d requests, want 2", n)
	}
	if e.Drain() {
		t.Error("a failed request reported new answers")
	}
	if e.Tier("pt1") != "mid" {
		t.Errorf("after a failure Tier(pt1) = %q, want the previous mid", e.Tier("pt1"))
	}
	if done, total, ok := e.Children("p1"); !ok || done != 1 || total != 1 {
		t.Errorf("after a failure Children(p1) = %d, %d, %v, want the previous 1 of 1", done, total, ok)
	}
	f.mu.Lock()
	f.fail = false
	f.mu.Unlock()
	if !e.Want(ids) {
		t.Error("Want after a failure did not retry")
	}
	waitDrain(t, e, "answer the retry")
	if n := len(f.requests()); n != 3 {
		t.Errorf("the retry made %d requests in all, want 3", n)
	}
}

// roundTripFunc adapts a function to http.RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestBoardExtrasWrappedAuthError: a gql.AuthError wrapped with %w still
// reaches the auth-fail hook, exactly once per failed request.
func TestBoardExtrasWrappedAuthError(t *testing.T) {
	wrapped := fmt.Errorf("board extras: %w", gql.AuthError("expired key"))
	var calls atomic.Int32
	fired := make(chan struct{}, 1)
	hc := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, wrapped
	})}
	e := NewExtras("http://example.invalid/query", func() string { return "tok" }, func() {
		if calls.Add(1) == 1 {
			close(fired)
		}
	}, hc)
	if !e.Want(map[string][]string{"plans": {"p1"}}) {
		t.Fatal("Want with ids did not start a request")
	}
	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatal("wrapped auth error did not trigger the auth-fail hook")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		e.mu.Lock()
		inflight := e.inflight
		e.mu.Unlock()
		if !inflight {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("extras request did not finish")
		}
		time.Sleep(2 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("auth-fail hook called %d times, want 1", got)
	}
}

// TestExtras_TieredKindsAreKnownKinds: the kinds that pick typed queries
// are app/tickets' known kinds, the tasks and epic tasks among them.
func TestExtras_TieredKindsAreKnownKinds(t *testing.T) {
	known := map[string]bool{}
	for _, f := range tickets.KindFaces() {
		known[f.Kind] = true
	}
	fields := map[string]bool{}
	for _, k := range tieredKinds {
		if !known[k.Kind] {
			t.Errorf("tiered kind %q is not one of app/tickets' kinds", k.Kind)
		}
		fields[k.Field] = true
	}
	if !fields["tasks"] || !fields["epicTasks"] {
		t.Errorf("tiered kinds read %v, want tasks and epicTasks", fields)
	}
}
