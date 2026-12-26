package gqlsource

import (
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// holdFirstSource wraps a kanbanFakeSource and holds its first Page answer
// until released, so a test can Page before the first walk has landed.
type holdFirstSource struct {
	*kanbanFakeSource
	mu       sync.Mutex
	held     []func(data.Page[data.Row], error)
	released bool
}

func (h *holdFirstSource) Page(parent data.Key, offset, limit int, done func(data.Page[data.Row], error)) {
	h.mu.Lock()
	if !h.released {
		h.held = append(h.held, done)
		h.mu.Unlock()
		return
	}
	h.mu.Unlock()
	h.kanbanFakeSource.Page(parent, offset, limit, done)
}

func (h *holdFirstSource) release() {
	h.mu.Lock()
	h.released = true
	held := h.held
	h.held = nil
	h.mu.Unlock()
	for _, done := range held {
		h.kanbanFakeSource.Page("", 0, 500, done)
	}
}

// TestKanbanAdapterPageWaitsForFirstLoad: over an awake wrapped source
// that holds its first page, Page does not call done until Poll runs
// after the source answers; then it is called exactly once, with the
// two cards and a nil error, and a further Page answers before it
// returns.
func TestKanbanAdapterPageWaitsForFirstLoad(t *testing.T) {
	fake := newKanbanFakeSource([]data.Row{
		kanbanTestRow("r1", "One", "todo", "s1", "bugs"),
		kanbanTestRow("r2", "Two", "doing", "s2", "bugs"),
	})
	src := &holdFirstSource{kanbanFakeSource: fake}
	a := NewKanbanAdapter(src, boardMapping())
	defer a.Close()

	calls := 0
	var got []inputs.KanbanCard
	var gotErr error
	a.Page("", 0, 0, func(p data.Page[inputs.KanbanCard], err error) {
		calls++
		got, gotErr = p.Items, err
	})
	for i := 0; i < 5; i++ {
		a.Poll()
	}
	if calls != 0 {
		t.Fatalf("done called %d times before the first walk landed, want 0", calls)
	}

	src.release()
	testwait.UntilDo(t, 5*time.Second, "the kept request to be answered", a.Poll, func() bool {
		return calls == 1
	})
	if gotErr != nil {
		t.Fatalf("done error = %v, want nil", gotErr)
	}
	if len(got) != 2 || got[0].Title != "One" || got[1].Title != "Two" {
		t.Fatalf("done cards = %+v, want the two held rows", got)
	}

	sync := false
	a.Page("", 0, 0, func(data.Page[inputs.KanbanCard], error) { sync = true })
	if !sync {
		t.Fatal("a Page after the first load did not call done before returning")
	}
}

// TestKanbanAdapterPageIgnoresDormantWalk: over a *Source that is still
// dormant, a Page request made after NewKanbanAdapter is not answered by
// any number of Poll calls; after Activate, the server's reply and Poll,
// it is answered exactly once with the server's rows as cards.
func TestKanbanAdapterPageIgnoresDormantWalk(t *testing.T) {
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		rows := `{"id":"t1","title":"Fix login","state":"todo"},` +
			`{"id":"t2","title":"Write docs","state":"doing"}`
		return listJSON("tickets", rows), 200
	})
	src := New(Config{Endpoint: srv.URL, Query: "tickets", Fields: []Field{
		{Name: "title", Column: inputs.TreeColumn{Title: "Title"}},
		{Name: "state", Column: inputs.TreeColumn{Title: "State"}},
	}})
	a := NewKanbanAdapter(src, boardMapping())
	defer a.Close()

	calls := 0
	var got []inputs.KanbanCard
	var gotErr error
	a.Page("", 0, 0, func(p data.Page[inputs.KanbanCard], err error) {
		calls++
		got, gotErr = p.Items, err
	})
	for i := 0; i < 20; i++ {
		a.Poll()
	}
	if calls != 0 {
		t.Fatalf("done called %d times while the source was dormant, want 0", calls)
	}

	src.Activate()
	testwait.UntilDo(t, 5*time.Second, "the kept request to be answered", a.Poll, func() bool {
		return calls == 1
	})
	if gotErr != nil {
		t.Fatalf("done error = %v, want nil", gotErr)
	}
	if len(got) != 2 || got[0].Title != "Fix login" || got[1].Title != "Write docs" {
		t.Fatalf("done cards = %+v, want the server's two rows", got)
	}
}

// TestKanbanAdapterPageAnswersErrorOfFirstLoad: when the first counted
// walk fails, a kept request is answered exactly once with a non-nil
// error and no cards, and a later Page call answers before it returns.
func TestKanbanAdapterPageAnswersErrorOfFirstLoad(t *testing.T) {
	fake := newKanbanFakeSource([]data.Row{kanbanTestRow("r1", "One", "todo", "s1", "bugs")})
	fake.fetchErr = errors.New("boom")
	a := NewKanbanAdapter(fake, boardMapping())
	defer a.Close()

	calls := 0
	var got []inputs.KanbanCard
	var gotErr error
	a.Page("", 0, 0, func(p data.Page[inputs.KanbanCard], err error) {
		calls++
		got, gotErr = p.Items, err
	})
	testwait.UntilDo(t, 5*time.Second, "the kept request to be answered with the error", a.Poll, func() bool {
		return calls == 1
	})
	if gotErr == nil {
		t.Fatal("done error = nil, want the first walk's error")
	}
	if len(got) != 0 {
		t.Fatalf("done cards = %+v, want none on a failed first load", got)
	}

	sync := false
	a.Page("", 0, 0, func(data.Page[inputs.KanbanCard], error) { sync = true })
	if !sync {
		t.Fatal("a Page after a failed first load did not call done before returning")
	}
}
