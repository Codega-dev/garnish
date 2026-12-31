package gqlsource

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// A board whose first load omni refused said "No cards" in every lane, and
// went on saying it after omni answered again: nothing asked a second time.
func TestKanbanAdapter_RefusedFirstLoadWaitsAndRetries(t *testing.T) {
	var refuse atomic.Bool
	var refusals atomic.Int32
	refuse.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "__type") {
			_, _ = w.Write([]byte(`{"data":{"__type":{"fields":[{"name":"id"}]}}}`))
			return
		}
		if refuse.Load() {
			refusals.Add(1)
			w.Header().Set("Retry-After", "1")
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"data":{"tickets":[{"id":"t1","title":"One"}]}}`))
	}))
	defer srv.Close()

	src := New(Config{Endpoint: srv.URL, Query: "tickets", Fields: FieldsFromNames([]string{"id", "title"}), PageSize: 20})
	a := NewKanbanAdapter(src, boardMapping())
	defer a.Close()
	src.Activate()
	answers, cards := 0, 0
	a.Page("", 0, 0, func(p data.Page[inputs.KanbanCard], err error) {
		if err != nil {
			t.Errorf("page: %v", err)
		}
		answers++
		cards = len(p.Items)
	})
	testwait.UntilDo(t, 5*time.Second, "the refusal to arrive", a.Poll, func() bool { return a.Err() != nil })
	testwait.StaysDo(t, 100*time.Millisecond, "the board to go on loading", a.Poll, func() bool { return answers == 0 })
	if n := refusals.Load(); n != 1 {
		t.Errorf("%d requests during the wait, want 1", n)
	}
	refuse.Store(false)
	testwait.UntilDo(t, 5*time.Second, "the cards after the wait", a.Poll, func() bool { return answers == 1 })
	if cards != 1 {
		t.Errorf("cards = %d, want 1", cards)
	}
}
