package gql

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// fakeSleep records the waits instead of sleeping.
func fakeSleep(t *testing.T) *[]time.Duration {
	t.Helper()
	var waits []time.Duration
	prev := sleepFor
	sleepFor = func(ctx context.Context, d time.Duration) error {
		waits = append(waits, d)
		return ctx.Err()
	}
	t.Cleanup(func() { sleepFor = prev })
	return &waits
}

// limitedServer answers 429 with the given Retry-After for the first n
// requests, then answers ok. It records every body it received.
func limitedServer(t *testing.T, n int32, retryAfter string, ok string) (*httptest.Server, *[]string) {
	t.Helper()
	var calls int32
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if atomic.AddInt32(&calls, 1) <= n {
			if retryAfter != "" {
				w.Header().Set("Retry-After", retryAfter)
			}
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, ok)
	}))
	t.Cleanup(srv.Close)
	return srv, &bodies
}

// TestExecute_WaitsOutRateLimit is the regression test for the designer
// chat failing a turn with "append tool row: transport: HTTP 429 with
// unreadable body: rate limit exceeded": a 429 is refused before omni runs
// the handler, so the mutation is resent, whole, after Retry-After.
func TestExecute_WaitsOutRateLimit(t *testing.T) {
	waits := fakeSleep(t)
	srv, bodies := limitedServer(t, 2, "3", `{"data":{"createChatMessages":{"id":"m1"}}}`)
	c := New(srv.URL, "k")
	raw, err := c.Execute(context.Background(), `mutation { createChatMessages(input: {}) { id } }`, nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if string(raw) != `{"createChatMessages":{"id":"m1"}}` {
		t.Errorf("data = %s", raw)
	}
	if len(*waits) != 2 || (*waits)[0] != 3*time.Second || (*waits)[1] != 3*time.Second {
		t.Errorf("waits = %v, want [3s 3s]", *waits)
	}
	if len(*bodies) != 3 || (*bodies)[2] != (*bodies)[0] || (*bodies)[0] == "" {
		t.Errorf("bodies = %q, want the same non-empty body three times", *bodies)
	}
}

func TestDoRateLimited_GivesUpPastMaxWait(t *testing.T) {
	waits := fakeSleep(t)
	srv, _ := limitedServer(t, 1000, "25", `{}`)
	_, err := DoRateLimited(context.Background(), srv.Client(), func() (*http.Request, error) {
		return http.NewRequest(http.MethodPost, srv.URL, nil)
	})
	var rl *RateLimitedError
	if !errors.As(err, &rl) {
		t.Fatalf("err = %v, want *RateLimitedError", err)
	}
	if rl.RetryAfter != 25*time.Second || rl.Body != "rate limit exceeded" {
		t.Errorf("RateLimitedError = %+v", rl)
	}
	// 25s + 25s fits in 60s; a third 25s would not.
	if len(*waits) != 2 {
		t.Errorf("waits = %v, want two", *waits)
	}
}

func TestDoRateLimited_NoRetryAfterUsesFallback(t *testing.T) {
	waits := fakeSleep(t)
	srv, _ := limitedServer(t, 1, "", `{}`)
	resp, err := DoRateLimited(context.Background(), srv.Client(), func() (*http.Request, error) {
		return http.NewRequest(http.MethodPost, srv.URL, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(*waits) != 1 || (*waits)[0] != rateLimitFallbackWait {
		t.Errorf("waits = %v, want [%s]", *waits, rateLimitFallbackWait)
	}
}

func TestPluginCall_WaitsOutRateLimit(t *testing.T) {
	fakeSleep(t)
	srv, _ := limitedServer(t, 1, "1", `{"message_id":"m-1"}`)
	c := New(srv.URL+"/query", "k")
	raw, err := c.PluginCall(context.Background(), "chat.turn.start", map[string]any{"x": 1})
	if err != nil {
		t.Fatalf("PluginCall: %v", err)
	}
	if string(raw) != `{"message_id":"m-1"}` {
		t.Errorf("raw = %s", raw)
	}
}
