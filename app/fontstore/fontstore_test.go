package fontstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestCatalogRequestHasTimeoutAndHeaderKey(t *testing.T) {
	const key = "test-secret-api-key-12345"

	origBase := apiBase
	origClient := catalogClient
	t.Cleanup(func() {
		apiBase = origBase
		catalogClient = origClient
	})

	t.Run("header carries key and URL omits it", func(t *testing.T) {
		type observed struct {
			header, keyQuery, query string
		}
		got := make(chan observed, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got <- observed{
				header:   r.Header.Get("X-Goog-Api-Key"),
				keyQuery: r.URL.Query().Get("key"),
				query:    r.URL.RawQuery,
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"items":[]}`)
		}))
		t.Cleanup(srv.Close)
		apiBase = srv.URL
		catalogClient = &http.Client{Timeout: 5 * time.Second}

		cat, err := Load(context.Background(), key)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cat.Len() != 0 {
			t.Errorf("Len() = %d, want 0", cat.Len())
		}
		o := <-got
		if o.header != key {
			t.Errorf("X-Goog-Api-Key = %q, want %q", o.header, key)
		}
		if o.keyQuery != "" || strings.Contains(o.query, "key") || strings.Contains(o.query, key) {
			t.Errorf("URL query %q carries key", o.query)
		}
		if !strings.Contains(o.query, "capability=VF") || !strings.Contains(o.query, "sort=popularity") {
			t.Errorf("URL query %q lost catalog parameters", o.query)
		}
	})

	t.Run("server that never answers times out", func(t *testing.T) {
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-release:
			case <-r.Context().Done():
			}
		}))
		t.Cleanup(func() {
			close(release)
			srv.Close()
		})
		apiBase = srv.URL
		catalogClient = &http.Client{Timeout: 100 * time.Millisecond}

		start := time.Now()
		_, err := Load(context.Background(), key)
		if err == nil {
			t.Fatal("Load against silent server returned nil error")
		}
		if !errors.Is(err, context.DeadlineExceeded) && !strings.Contains(strings.ToLower(err.Error()), "timeout") {
			t.Errorf("timeout error = %v, want timeout or deadline exceeded", err)
		}
		if elapsed := time.Since(start); elapsed > 5*time.Second {
			t.Errorf("Load took %v, want a prompt timeout", elapsed)
		}
		if strings.Contains(err.Error(), key) {
			t.Errorf("timeout error contains API key: %v", err)
		}
	})

	t.Run("oversized body is an error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			chunk := make([]byte, 64<<10)
			for written := int64(0); written <= maxCatalogBody; written += int64(len(chunk)) {
				if _, err := w.Write(chunk); err != nil {
					return
				}
			}
		}))
		t.Cleanup(srv.Close)
		apiBase = srv.URL
		catalogClient = &http.Client{Timeout: 10 * time.Second}

		_, err := Load(context.Background(), key)
		if err == nil {
			t.Fatal("Load with oversized body returned nil error")
		}
		if !strings.Contains(err.Error(), "exceeds") && !strings.Contains(err.Error(), "limit") {
			t.Errorf("oversized-body error = %v, want size-limit error", err)
		}
		if strings.Contains(err.Error(), key) {
			t.Errorf("oversized-body error contains API key: %v", err)
		}
	})

	t.Run("transport error omits key", func(t *testing.T) {
		catalogClient = &http.Client{
			Timeout: 2 * time.Second,
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, fmt.Errorf("transport failed while sending %s", key)
			}),
		}

		_, err := Load(context.Background(), key)
		if err == nil {
			t.Fatal("Load with failing transport returned nil error")
		}
		if strings.Contains(err.Error(), key) {
			t.Errorf("transport error contains API key: %v", err)
		}
	})
}
