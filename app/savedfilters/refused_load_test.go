package savedfilters

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Refused for longer than one request may last, a board kept its default
// lanes in place of the person's own until the page was opened anew.
func TestBoardLayout_LoadWaitsOutARefusal(t *testing.T) {
	var waits []time.Duration
	prev := loadSleep
	loadSleep = func(d time.Duration) { waits = append(waits, d) }
	defer func() { loadSleep = prev }()
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked++; asked <= 2 {
			w.Header().Set("Retry-After", "200")
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		writeData(w, map[string]any{"savedBoardLayouts": []any{}})
	}))
	defer srv.Close()
	s := newBoardLayoutStore(srv.URL, func() string { return "k" }, "pages.Board/Board1")
	if _, _, err := s.load(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(waits) != 2 || waits[0] != 200*time.Second {
		t.Errorf("waits = %v, want two of 200s", waits)
	}

	asked = -100
	if _, _, err := s.load(); err == nil {
		t.Error("a refusal that never ends must end in an error")
	}
}
