package adjudication

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"example.com/garnish/app/appsettings"
)

func TestIsRateLimited(t *testing.T) {
	if !IsRateLimited(&RateLimitedError{Handler: "review.item"}) {
		t.Errorf("typed RateLimitedError should be rate-limited")
	}
	if IsRateLimited(errFake("boom")) {
		t.Errorf("generic error should not be rate-limited")
	}
}

type errFake string

func (e errFake) Error() string { return string(e) }

func TestCallRetries429ThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) <= 2 {
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"sets":["default"]}`))
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}
	sets, err := Sets(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Sets after transient 429s: %v", err)
	}
	if len(sets) != 1 || sets[0] != "default" {
		t.Errorf("sets = %v", sets)
	}
	if calls.Load() != 3 {
		t.Errorf("calls = %d, want 3 (2x429 + success)", calls.Load())
	}
}

func TestCallExhausted429IsFriendly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}
	_, err := Sets(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected rate-limit error")
	}
	if !IsRateLimited(err) {
		t.Errorf("err should be rate-limited, got %v", err)
	}
	if got := err.Error(); got == "" || len(got) > 0 && (contains(got, "HTTP 429: rate limit exceeded") && !contains(got, "wait")) {
		t.Errorf("error should be friendly wait-and-retry, got %q", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
