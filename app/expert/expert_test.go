package expert

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeK3(t *testing.T, content string, status int, hits *int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			*hits++
		}
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			t.Errorf("path = %q, want */chat/completions", r.URL.Path)
		}
		var req struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if req.Model != DefaultModel {
			t.Errorf("model = %q, want %q", req.Model, DefaultModel)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": content}}},
		})
	}))
}

func TestNominateParsesFencedJSON(t *testing.T) {
	var hits int
	srv := fakeK3(t, "```json\n{\"features\": [\"columns\", \"WIP limits\"], \"sources\": [\"https://m3.material.io\"]}\n```", 200, &hits)
	defer srv.Close()
	nom, err := Nominate(context.Background(), Config{Endpoint: srv.URL}, &Budget{Max: MaxRequests}, "code me a kanban board")
	if err != nil {
		t.Fatal(err)
	}
	if len(nom.Features) != 2 || len(nom.Sources) != 1 || hits != 1 {
		t.Fatalf("got %+v hits=%d", nom, hits)
	}
}

func TestNominateRejectsNonURLsAndCapsSources(t *testing.T) {
	var hits int
	srv := fakeK3(t, `{"features": ["a"], "sources": ["nota-url", "https://a.io", "https://b.io", "https://c.io", "https://d.io", "https://e.io", "https://f.io"]}`, 200, &hits)
	defer srv.Close()
	nom, err := Nominate(context.Background(), Config{Endpoint: srv.URL}, &Budget{Max: MaxRequests}, "calendar")
	if err != nil {
		t.Fatal(err)
	}
	if len(nom.Sources) != 5 || nom.Sources[0] != "https://a.io" {
		t.Fatalf("sources = %v", nom.Sources)
	}
}

func TestBudgetExhaustedRefusesWithoutRequest(t *testing.T) {
	var hits int
	srv := fakeK3(t, `{"features": ["a"], "sources": []}`, 200, &hits)
	defer srv.Close()
	b := &Budget{Max: 1}
	if _, err := Nominate(context.Background(), Config{Endpoint: srv.URL}, b, "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := Nominate(context.Background(), Config{Endpoint: srv.URL}, b, "two"); err == nil {
		t.Fatal("second call must fail on budget")
	}
	if hits != 1 {
		t.Fatalf("hits = %d, want 1 (no HTTP on exhausted budget)", hits)
	}
}

func TestRenderClarifyEndsWithQuestion(t *testing.T) {
	s := RenderClarify(Nomination{Features: []string{"columns"}, Sources: []string{"https://a.io"}})
	if !strings.Contains(s, "columns") || !strings.Contains(s, "https://a.io") || !strings.Contains(s, "include or exclude") {
		t.Fatalf("clarify text missing parts:\n%s", s)
	}
}
