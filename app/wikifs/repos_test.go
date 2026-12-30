package wikifs

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
)

// Every call of a WikiFS with a repository names it, and one without does not say so.
func TestSetRepo_EveryCallNamesIt(t *testing.T) {
	var mu sync.Mutex
	bodies := map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := map[string]any{}
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		bodies[r.URL.Path] = body
		mu.Unlock()
		_, _ = w.Write([]byte(`{"repos":[{"repo":"","title":"First"},{"repo":"yard","title":"The yard","group_id":"g1","access":{"read":true}}],"drafts":[]}`))
	}))
	defer srv.Close()
	for _, name := range []string{"", "yard"} {
		clear(bodies)
		w := New(srv.URL+"/query", "tok")
		w.SetRepo(name)
		var repos []Repo
		answers := 0
		w.Repos(func(l []Repo, err error) {
			if err != nil {
				t.Error(err)
			}
			repos = l
			answers++
		})
		w.Access(func(Access, error) { answers++ })
		w.Drafts(func([]Draft, error) { answers++ })
		w.LoadPages("d1", func([]Page, error) { answers++ })
		testwait.UntilDo(t, 10*time.Second, "the answers", w.Poll, func() bool { return answers == 4 })
		mu.Lock()
		if len(bodies) < 4 {
			t.Errorf("calls: %v", bodies)
		}
		for path, body := range bodies {
			if got, there := body["repo"]; there != (name != "") || there && got != name {
				t.Errorf("%s names %v, want %q", path, got, name)
			}
		}
		mu.Unlock()
		want := []Repo{{Title: "First"}, {Name: "yard", Title: "The yard", GroupID: "g1", Access: Access{Read: true}}}
		if !slices.Equal(repos, want) {
			t.Errorf("repositories %+v", repos)
		}
	}
}

func TestDecodeChange_OfARepository(t *testing.T) {
	c, ok := DecodeChange(json.RawMessage(`{"data":{"events":{"eventType":"wiki.repo.changed","payload":{"repo":"yard","draft":"d1","paths":["a.md"]}}}}`))
	if !ok || c.Repo != "yard" || c.Draft != "d1" || !slices.Equal(c.Paths, []string{"/a.md"}) {
		t.Errorf("%+v, %v", c, ok)
	}
	if _, ok := DecodeChange(json.RawMessage(`{"data":{"events":{"eventType":"wiki.repo.other","payload":{"draft":""}}}}`)); ok {
		t.Error("another event is taken for a change")
	}
}
