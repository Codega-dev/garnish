package claimfeed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
)

// The client speaks claimlet's wire shapes: sets list, items envelope,
// decide post. A stub stands in for the server; the live shape was read
// off 127.0.0.1:8420.
func TestSetsAndItems(t *testing.T) {
	var decideBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/sets":
			json.NewEncoder(w).Encode([]SetInfo{{Name: "s", Queued: 3, Reviewed: 1}})
		case "/api/items":
			if r.URL.Query().Get("mode") != "misfits" {
				t.Errorf("mode = %q", r.URL.Query().Get("mode"))
			}
			json.NewEncoder(w).Encode(map[string]any{
				"items": []Claim{{
					Key: "k1", Premise: "the sky is blue", Hypothesis: "the sky is always blue",
					Label: 0, Pred: 1, Probs: []float64{0.2, 0.7, 0.1}, Conf: 0.7,
				}},
				"reviewed": 1, "total": 4, "name": "s",
			})
		case "/api/decide":
			json.NewDecoder(r.Body).Decode(&decideBody)
			w.Write([]byte(`{"ok":true,"reviewed":2}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	useClaimlet(t, srv.URL)

	sets, err := Sets(context.Background(), 0.9)
	if err != nil {
		t.Fatalf("Sets: %v", err)
	}
	if len(sets) != 1 || sets[0].Queued != 3 {
		t.Errorf("sets = %+v", sets)
	}
	q, err := Items(context.Background(), "s", 0.9, ModeMisfits, false, "evidence")
	if err != nil {
		t.Fatalf("Items: %v", err)
	}
	if len(q.Items) != 1 || q.Items[0].Hypothesis == "" || q.Total != 4 {
		t.Errorf("queue = %+v", q)
	}
	if err := Decide(context.Background(), "s", 0.9, "k1", "relabel", 1); err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if decideBody["key"] != "k1" || decideBody["action"] != "relabel" {
		t.Errorf("decide body = %v", decideBody)
	}
}

// A silent claimlet reads as an error, never an empty queue: an empty
// queue is a judgment ("nothing to review"), unreachable is a failure.
func TestSilentServerIsError(t *testing.T) {
	useClaimlet(t, "http://127.0.0.1:1")
	if _, err := Sets(context.Background(), 0); err == nil {
		t.Error("silent server should error")
	}
}

// NewWords finds the inserted qualifier: the judgment usually turns on
// one word the evidence does not have.
func TestNewWords(t *testing.T) {
	got := NewWords("the sky is always blue", "the sky is blue")
	if len(got) != 1 || got[0] != "always" {
		t.Errorf("new words = %v", got)
	}
	if got := NewWords("same words here", "here same words"); len(got) != 0 {
		t.Errorf("identical vocab should yield nothing, got %v", got)
	}
}

// useClaimlet points the client at url through the settings file and
// restores the previous settings when the test ends.
func useClaimlet(t *testing.T, url string) {
	t.Helper()
	prev := appsettings.Load()
	t.Cleanup(func() {
		if err := appsettings.Save(prev); err != nil {
			t.Errorf("restore settings: %v", err)
		}
	})
	s := prev
	s.ClaimletURL = url
	if err := appsettings.Save(s); err != nil {
		t.Fatalf("save settings: %v", err)
	}
}

// The address comes from the settings file: empty falls back to the local
// default, and a trailing '/' is trimmed.
func TestBaseFromSettings(t *testing.T) {
	useClaimlet(t, "")
	if got := base(); got != "http://127.0.0.1:8420" {
		t.Errorf("empty ClaimletURL base = %q, want http://127.0.0.1:8420", got)
	}
	useClaimlet(t, "http://claimlet.example:9000/")
	if got := base(); got != "http://claimlet.example:9000" {
		t.Errorf("trailing-slash base = %q, want http://claimlet.example:9000", got)
	}
}

// TestQueueAndClaimFeed401SignsOut: a 401 calls the injected auth-fail hook
// once and stops retrying the same key; a fresh key retries. A server that
// never answers returns a timeout error within the test's bound.
func TestQueueAndClaimFeed401SignsOut(t *testing.T) {
	prevFail, prevClient := authFail, httpClient
	prevSettings := appsettings.Load()
	t.Cleanup(func() {
		authFail, httpClient = prevFail, prevClient
		authGuard.mu.Lock()
		authGuard.failed, authGuard.scope = false, ""
		authGuard.mu.Unlock()
		if err := appsettings.Save(prevSettings); err != nil {
			t.Errorf("restore settings: %v", err)
		}
	})

	var requests atomic.Int32
	var status atomic.Int32
	status.Store(http.StatusUnauthorized)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if status.Load() == http.StatusOK {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[]`))
			return
		}
		http.Error(w, "expired key", http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	set := func(url, key string) {
		s := prevSettings
		s.ClaimletURL = url
		s.APIKey = key
		if err := appsettings.Save(s); err != nil {
			t.Fatalf("save settings: %v", err)
		}
	}
	var hookCalls atomic.Int32
	authFail = func() { hookCalls.Add(1) }
	set(srv.URL, "expired")
	if _, err := Sets(context.Background(), 0); err == nil {
		t.Fatal("Sets with HTTP 401 returned nil error")
	}
	if got := hookCalls.Load(); got != 1 {
		t.Fatalf("auth-fail hook called %d times after 401, want 1", got)
	}
	if _, err := Sets(context.Background(), 0); err == nil {
		t.Fatal("Sets under the same expired key returned nil error")
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("same key retried the server: %d requests, want 1", got)
	}
	if got := hookCalls.Load(); got != 1 {
		t.Fatalf("auth-fail hook called %d times under same key, want 1", got)
	}
	status.Store(http.StatusOK)
	set(srv.URL, "fresh")
	if _, err := Sets(context.Background(), 0); err != nil {
		t.Fatalf("Sets with a fresh key after 401: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("fresh key made %d total requests, want 2", got)
	}

	unblock := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-unblock:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		close(unblock)
		slow.Close()
	})
	httpClient = &http.Client{Timeout: 150 * time.Millisecond}
	set(slow.URL, "fresh")
	start := time.Now()
	_, err := Sets(context.Background(), 0)
	if err == nil {
		t.Fatal("Sets against a silent server returned nil error")
	}
	if msg := strings.ToLower(err.Error()); !strings.Contains(msg, "timeout") && !strings.Contains(msg, "deadline") {
		t.Fatalf("silent server error = %v, want a timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("silent server took %s, want within 2s", elapsed)
	}
}
