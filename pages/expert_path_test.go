package pages

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/garnish/app/appsettings"
)

func TestSearchPluginSendsPinnedURLs(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[],"summary":"ok"}`))
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}
	_, err := searchPlugin(context.Background(), cfg, "kanban", 5, searchOptions{
		Summary: true, Sources: true,
		PinnedURLs: []string{"https://m3.material.io", "https://developer.apple.com/design"},
	})
	if err != nil {
		t.Fatal(err)
	}
	urls, _ := got["urls"].([]any)
	if len(urls) != 2 {
		t.Fatalf("urls = %v, want 2 pinned", got["urls"])
	}
}

func TestSearchPluginOmitsURLsWhenEmpty(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer srv.Close()
	cfg := appsettings.Settings{ServerURL: srv.URL + "/query"}
	if _, err := searchPlugin(context.Background(), cfg, "kanban", 5, searchOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["urls"]; ok {
		t.Fatalf("urls must be absent for corpus search, got %v", got["urls"])
	}
}
