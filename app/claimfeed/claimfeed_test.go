package claimfeed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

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
