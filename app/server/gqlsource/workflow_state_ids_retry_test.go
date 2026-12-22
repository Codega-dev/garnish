package gqlsource

import (
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"
)

// TestWorkflowStatesRetryAfterFailure: a failed fetch is not remembered as
// "no states". The cache stays unloaded, lookups keep answering nil, nothing
// refetches before the back-off, a retry after it succeeds and resolves, and
// a later failure keeps serving the rows of the earlier success. The fetch
// and the clock are injected so the back-off is exercised without waiting.
func TestWorkflowStatesRetryAfterFailure(t *testing.T) {
	var clockMu sync.Mutex
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	now := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return clock
	}
	advance := func(d time.Duration) {
		clockMu.Lock()
		clock = clock.Add(d)
		clockMu.Unlock()
	}

	var fetchMu sync.Mutex
	calls := 0
	failing := true
	fetch := func(_ *http.Client, _, _ string, _ []string) ([]workflowStateRow, error) {
		fetchMu.Lock()
		defer fetchMu.Unlock()
		calls++
		if failing {
			return nil, errors.New("workflow states unavailable")
		}
		return []workflowStateRow{{id: "s-done", category: "done"}}, nil
	}
	setFailing := func(f bool) {
		fetchMu.Lock()
		failing = f
		fetchMu.Unlock()
	}
	fetchCalls := func() int {
		fetchMu.Lock()
		defer fetchMu.Unlock()
		return calls
	}

	w := NewWorkflowStateIDs("http://states.invalid", "", "bugs", nil)
	w.now = now
	w.fetchFn = fetch

	waitDrain := func() bool {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if w.Drain() {
				return true
			}
			time.Sleep(time.Millisecond)
		}
		return false
	}

	// The first fetch fails: the object is not loaded and lookups stay nil.
	if got := w.Matching("category", "done"); got != nil {
		t.Fatalf("before any fetch Matching = %v, want nil", got)
	}
	if !waitDrain() {
		t.Fatal("failed fetch never reported through Drain")
	}
	if w.loaded {
		t.Fatal("failed fetch marked the cache loaded")
	}
	if got := w.Matching("category", "done"); got != nil {
		t.Errorf("after failed fetch Matching = %v, want nil (not loaded)", got)
	}

	// No refetch before the back-off elapses.
	advance(500 * time.Millisecond)
	w.Matching("category", "done")
	if got := fetchCalls(); got != 1 {
		t.Fatalf("fetches during the back-off = %d, want 1", got)
	}

	// After the back-off a lookup retries, and this time the fetch succeeds.
	advance(600 * time.Millisecond)
	setFailing(false)
	w.Matching("category", "done")
	if !waitDrain() {
		t.Fatal("retry fetch never reported through Drain")
	}
	if got := fetchCalls(); got != 2 {
		t.Fatalf("fetches after the back-off = %d, want 2", got)
	}
	if got := w.Matching("category", "done"); len(got) != 1 || got[0] != "s-done" {
		t.Fatalf("after the successful retry Matching = %v, want [s-done]", got)
	}

	// A failure after a success keeps serving the earlier rows.
	setFailing(true)
	w.fetch()
	if !w.loaded {
		t.Error("a failed refetch cleared loaded")
	}
	if got := w.Matching("category", "done"); len(got) != 1 || got[0] != "s-done" {
		t.Errorf("after a failed refetch Matching = %v, want the earlier [s-done]", got)
	}
}
