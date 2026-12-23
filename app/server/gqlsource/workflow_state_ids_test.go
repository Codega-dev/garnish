package gqlsource

import (
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// kindSelectionRe matches a GraphQL field selection naming kind: kind
// in field position, so ticketKind filters never trip it while
// a bare kind selection always does.
var kindSelectionRe = regexp.MustCompile(`[\s{,]kind[\s,}]`)

// TestWorkflowStatesQueries_NameNoKind is the kind-retirement guard: it
// fails if a workflowStates selection in this package names the retired
// kind column again, and pins the replacement vocabulary (stateType,
// turn) so the guard cannot pass on an empty selection.
func TestWorkflowStatesQueries_NameNoKind(t *testing.T) {
	for name, doc := range map[string]string{
		"all":    workflowStatesAllQuery,
		"scoped": workflowStatesScopedQuery,
	} {
		if kindSelectionRe.MatchString(doc) {
			t.Errorf("%s query selects kind, retired with plan 39: %s", name, doc)
		}
		for _, want := range []string{"stateType", "turn"} {
			if !strings.Contains(doc, want) {
				t.Errorf("%s query is missing %q: %s", name, want, doc)
			}
		}
	}
}

// TestWorkflowStateIDs_Matching resolves each predicate to its state ids,
// case-insensitively, and reports the fetch through Drain exactly once.
// The server speaks the post-kind vocabulary (stateType, turn); the
// retired kind column still resolves through its backfill equivalent
// (plugin→computer turn, human→human turn).
func TestWorkflowStateIDs_Matching(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, _ gqlRequest) (string, int) {
		return `{"data":{"workflowStates":[
			{"id":"s-done","category":"done","stateType":"done","turn":"human"},
			{"id":"s-review","category":"in_progress","stateType":"in_progress","turn":"computer"},
			{"id":"s-open","category":"open","stateType":"todo","turn":"human"}]}}`, 200
	})
	defer srv.Close()

	w := NewWorkflowStateIDs(srv.URL, "", "bugs", nil)
	if got := w.Matching("category", "done"); got != nil {
		t.Fatalf("before load Matching = %v, want nil (no constraint yet)", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !w.Drain() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !w.loaded {
		t.Fatal("fetch did not complete")
	}
	if got := w.Matching("category", "done"); len(got) != 1 || got[0] != "s-done" {
		t.Errorf("category=done = %v, want [s-done]", got)
	}
	if got := w.Matching("kind", "plugin"); len(got) != 1 || got[0] != "s-review" {
		t.Errorf("kind=plugin = %v, want [s-review] (computer turn)", got)
	}
	if got := w.Matching("turn", "computer"); len(got) != 1 || got[0] != "s-review" {
		t.Errorf("turn=computer = %v, want [s-review]", got)
	}
	if got := w.Matching("kind", "human"); len(got) != 2 || got[0] != "s-done" || got[1] != "s-open" {
		t.Errorf("kind=human = %v, want [s-done s-open] (human turns)", got)
	}
	if got := w.Matching("stateType", "todo"); len(got) != 1 || got[0] != "s-open" {
		t.Errorf("stateType=todo = %v, want [s-open]", got)
	}
	if got := w.Matching("category", "open"); len(got) != 1 || got[0] != "s-open" {
		t.Errorf("category=open = %v, want [s-open]", got)
	}
	if got := w.Matching("kind", "bogus"); got != nil {
		t.Errorf("unknown legacy kind = %v, want nil", got)
	}
	if got := w.Matching("bogus", "x"); got != nil {
		t.Errorf("unknown field = %v, want nil", got)
	}
	if w.Drain() {
		t.Error("second Drain should be false — the fetch reports once")
	}
}

// TestWorkflowStateIDs_LegacyKindMapping pins the retired kind values to
// their backfill arms: initial matches human-turn todos, terminal
// matches done states.
func TestWorkflowStateIDs_LegacyKindMapping(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, _ gqlRequest) (string, int) {
		return `{"data":{"workflowStates":[
			{"id":"s-entry","category":"open","stateType":"todo","turn":"human"},
			{"id":"s-auto","category":"in_progress","stateType":"in_progress","turn":"computer"},
			{"id":"s-done","category":"done","stateType":"done","turn":"human"},
			{"id":"s-resolved","category":"done","stateType":"done","turn":"computer"}]}}`, 200
	})
	defer srv.Close()

	w := NewWorkflowStateIDs(srv.URL, "", "bugs", nil)
	w.Matching("kind", "plugin") // kick the fetch
	deadline := time.Now().Add(5 * time.Second)
	for !w.Drain() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := w.Matching("kind", "initial"); len(got) != 1 || got[0] != "s-entry" {
		t.Errorf("kind=initial = %v, want [s-entry] (human todo)", got)
	}
	if got := w.Matching("kind", "terminal"); len(got) != 2 || got[0] != "s-done" || got[1] != "s-resolved" {
		t.Errorf("kind=terminal = %v, want [s-done s-resolved] (done states)", got)
	}
}

// TestWorkflowStateIDs_MatchingName resolves per-state queues: a helpdesk
// "waiting on customer" tab names its state, never its id.
func TestWorkflowStateIDs_MatchingName(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, _ gqlRequest) (string, int) {
		return `{"data":{"workflowStates":[
			{"id":"s-wc","category":"in_progress","stateType":"in_progress","turn":"human","name":"Waiting for Customer"},
			{"id":"s-open","category":"open","stateType":"todo","turn":"human","name":"Open"}]}}`, 200
	})
	defer srv.Close()

	w := NewWorkflowStateIDs(srv.URL, "", "helpdesk", nil)
	w.Matching("name", "waiting for customer") // kick the fetch
	deadline := time.Now().Add(5 * time.Second)
	for !w.Drain() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := w.Matching("name", "waiting for customer"); len(got) != 1 || got[0] != "s-wc" {
		t.Errorf("name match = %v, want [s-wc]", got)
	}
}

// TestWorkflowStateIDsForKinds_UnionForm: the tickets queue passes no kinds
// and gets every workflow state — including template-owned states, which carry
// template_id instead of ticket_kind and a kind-scoped _eq/_in filter would
// miss. A kind list restricts to those kinds via _in.
func TestWorkflowStateIDsForKinds_UnionForm(t *testing.T) {
	const payload = `{"data":{"workflowStates":[
		{"id":"s-done","category":"done","stateType":"done","turn":"human"},
		{"id":"s-review","category":"in_progress","stateType":"in_progress","turn":"computer"}]}}`
	var mu sync.Mutex
	var queries []string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		mu.Lock()
		queries = append(queries, req.Query)
		mu.Unlock()
		return payload, 200
	})
	defer srv.Close()

	all := NewWorkflowStateIDsForKinds(srv.URL, "", nil, nil)
	all.Matching("category", "done") // kick the fetch
	deadline := time.Now().Add(5 * time.Second)
	for !all.Drain() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := all.Matching("category", "done"); len(got) != 1 || got[0] != "s-done" {
		t.Errorf("union category=done = %v, want [s-done]", got)
	}
	mu.Lock()
	unionQuery := strings.Join(queries, "\n")
	mu.Unlock()
	if strings.Contains(unionQuery, "ticketKind:") {
		t.Errorf("union fetch filters on ticketKind, which misses template-owned states: %s", unionQuery)
	}

	queries = nil
	scoped := NewWorkflowStateIDsForKinds(srv.URL, "", []string{"bugs", "requirements"}, nil)
	scoped.Matching("kind", "plugin")
	deadline = time.Now().Add(5 * time.Second)
	for !scoped.Drain() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := scoped.Matching("kind", "plugin"); len(got) != 1 || got[0] != "s-review" {
		t.Errorf("scoped kind=plugin = %v, want [s-review]", got)
	}
	mu.Lock()
	scopedQuery := strings.Join(queries, "\n")
	mu.Unlock()
	if !strings.Contains(scopedQuery, "_in") {
		t.Errorf("scoped fetch should restrict with ticketKind _in: %s", scopedQuery)
	}
}

// TestWorkflowStateIDs_FailureNotLoaded: an unreachable server is not
// remembered as "no states" — the cache stays unloaded (so a later lookup
// retries after the back-off) and Matching keeps answering nil meanwhile.
func TestWorkflowStateIDs_FailureNotLoaded(t *testing.T) {
	w := NewWorkflowStateIDs("http://127.0.0.1:1", "", "bugs", &http.Client{Timeout: time.Second})
	w.Matching("category", "done")
	deadline := time.Now().Add(10 * time.Second)
	for !w.Drain() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if w.loaded {
		t.Fatal("failed fetch marked the cache loaded")
	}
	if got := w.Matching("category", "done"); got != nil {
		t.Errorf("after failed load Matching = %v, want nil", got)
	}
}
