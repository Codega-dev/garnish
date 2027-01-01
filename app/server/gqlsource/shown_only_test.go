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

func TestAShownOnlySourceAsksForNoAccess(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		asked = append(asked, string(b))
		mu.Unlock()
		if strings.Contains(string(b), "__type") {
			_, _ = w.Write([]byte(`{"data":{"__type":{"fields":[{"name":"_access"}]}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"shownOnlies":[]}}`))
	}))
	t.Cleanup(srv.Close)
	src := New(Config{Endpoint: srv.URL, Query: "shownOnlies", Fields: FieldsFromNames([]string{"id"}), Eager: true, ShownOnly: true})
	done := false
	src.Page("", 0, 0, func(inputs.Page, error) { done = true })
	testwait.UntilDo(t, 5*time.Second, "the page", src.Poll, func() bool { return done })
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || strings.Contains(asked[0], "_access") {
		t.Fatalf("requests = %q, want one list request without _access", asked)
	}
}
