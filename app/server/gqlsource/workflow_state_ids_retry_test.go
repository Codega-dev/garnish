package gqlsource

import (
	"errors"
	"fmt"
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

// TestWorkflowStatesAuthFailureOn401: a 401 takes the existing auth-failure
// path and is not retried, even once the back-off interval has elapsed. The
// default hook is authstate.Fail; a test may override it.
func TestWorkflowStatesAuthFailureOn401(t *testing.T) {
	w := NewWorkflowStateIDs("http://states.invalid", "", "bugs", nil)
	if w.authFail == nil {
		t.Fatal("default auth-failure hook is not installed")
	}

	var clockMu sync.Mutex
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	w.now = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return clock
	}

	var fetchMu sync.Mutex
	calls := 0
	w.fetchFn = func(_ *http.Client, _, _ string, _ []string) ([]workflowStateRow, error) {
		fetchMu.Lock()
		calls++
		fetchMu.Unlock()
		// Wrapped, to ensure errors.As detects a 401 through wrapping.
		return nil, fmt.Errorf("expired token: %w", AuthError("unauthorized"))
	}
	fetchCalls := func() int {
		fetchMu.Lock()
		defer fetchMu.Unlock()
		return calls
	}

	authFailed := 0
	w.SetAuthFailFn(func() { authFailed++ })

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

	if got := w.Matching("category", "done"); got != nil {
		t.Fatalf("before any fetch Matching = %v, want nil", got)
	}
	if !waitDrain() {
		t.Fatal("401 fetch never reported through Drain")
	}
	if got := fetchCalls(); got != 1 {
		t.Fatalf("fetches on 401 = %d, want 1", got)
	}
	if authFailed != 1 {
		t.Fatalf("auth-failure callback calls = %d, want 1", authFailed)
	}
	if w.loaded {
		t.Fatal("401 fetch marked the cache loaded")
	}

	// Advancing well past the back-off must not retry a 401.
	clockMu.Lock()
	clock = clock.Add(time.Hour)
	clockMu.Unlock()
	if got := w.Matching("category", "done"); got != nil {
		t.Fatalf("after 401 Matching = %v, want nil", got)
	}
	if got := fetchCalls(); got != 1 {
		t.Fatalf("fetches after 401 back-off = %d, want 1", got)
	}
	if authFailed != 1 {
		t.Fatalf("auth-failure callback calls after back-off = %d, want 1", authFailed)
	}
}

// TestWorkflowStatesBackoffDoublesAndCaps: each failure doubles the wait
// from one second up to a one-minute cap, and lookups during the wait do not
// refetch.
func TestWorkflowStatesBackoffDoublesAndCaps(t *testing.T) {
	var clockMu sync.Mutex
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	advance := func(d time.Duration) {
		clockMu.Lock()
		clock = clock.Add(d)
		clockMu.Unlock()
	}

	var fetchMu sync.Mutex
	calls := 0
	w := NewWorkflowStateIDs("http://states.invalid", "", "bugs", nil)
	w.now = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return clock
	}
	w.fetchFn = func(_ *http.Client, _, _ string, _ []string) ([]workflowStateRow, error) {
		fetchMu.Lock()
		calls++
		fetchMu.Unlock()
		return nil, errors.New("workflow states unavailable")
	}
	fetchCalls := func() int {
		fetchMu.Lock()
		defer fetchMu.Unlock()
		return calls
	}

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

	wantWait := func(failure int) time.Duration {
		d := workflowStateRetryBase
		for i := 1; i < failure && d < workflowStateRetryMax; i++ {
			d *= 2
		}
		if d > workflowStateRetryMax {
			d = workflowStateRetryMax
		}
		return d
	}

	// Eight failures walk 1s, 2s, 4s, 8s, 16s, 32s, 60s, 60s.
	for failure := 1; failure <= 8; failure++ {
		before := fetchCalls()
		w.Matching("category", "done")
		if !waitDrain() {
			t.Fatalf("failure %d: fetch never reported through Drain", failure)
		}
		if got := fetchCalls(); got != before+1 {
			t.Fatalf("failure %d: fetches = %d, want %d", failure, got, before+1)
		}
		if w.loaded {
			t.Fatalf("failure %d marked the cache loaded", failure)
		}
		wait := wantWait(failure)
		// No refetch just short of the wait.
		advance(wait - time.Millisecond)
		w.Matching("category", "done")
		if got := fetchCalls(); got != before+1 {
			t.Fatalf("failure %d: fetches %v before retry = %d, want %d",
				failure, wait, got, before+1)
		}
		// At the wait boundary the next lookup is allowed to retry.
		advance(time.Millisecond)
	}
}
