package gqlsource

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/inputs"
)

// Twenty rows changed one by one, as marking twenty notifications read does,
// ran twenty equal list queries at once and locked the user out of every page.
func TestWatchEvents_ShareOneReload(t *testing.T) {
	var mu sync.Mutex
	pages, running, most := 0, 0, 0
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "__type") {
			_, _ = w.Write([]byte(`{"data":{"__type":{"fields":[{"name":"id"}]}}}`))
			return
		}
		mu.Lock()
		pages++
		running++
		most = max(most, running)
		mu.Unlock()
		<-release
		mu.Lock()
		running--
		mu.Unlock()
		_, _ = w.Write([]byte(`{"data":{"notifications":[{"id":"n1"}]}}`))
	}))
	defer srv.Close()
	count := func() int { mu.Lock(); defer mu.Unlock(); return pages }

	src := New(Config{Endpoint: srv.URL, Query: "notifications", Fields: FieldsFromNames([]string{"id"}), PageSize: 20})
	answers := 0
	load := func() {
		src.Page("", 0, 20, func(_ inputs.Page, err error) {
			if err != nil {
				t.Errorf("page: %v", err)
			}
			answers++
		})
	}
	defer src.Changes().Subscribe(func(inputs.Change) { load() })()

	src.Activate()
	testwait.UntilDo(t, 5*time.Second, "the first request", src.Poll, func() bool { return count() == 1 })
	for range 20 {
		src.publishReload()
		src.Poll()
	}
	close(release)
	testwait.UntilDo(t, 5*time.Second, "the reload after the events", src.Poll, func() bool { return answers == 2 })
	testwait.StaysDo(t, 100*time.Millisecond, "one reload for all of them", src.Poll, func() bool { return count() == 2 })
	if most != 1 {
		t.Errorf("%d requests ran at once, want 1", most)
	}

	// Events between two frames, with nothing running, are one reload too.
	src.publishReload()
	src.publishReload()
	testwait.UntilDo(t, 5*time.Second, "the next reload", src.Poll, func() bool { return answers == 3 })
	testwait.StaysDo(t, 100*time.Millisecond, "one reload for both", src.Poll, func() bool { return count() == 3 })
}
