package gqlsource

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// movesJSON is the transitions out of s-open: two human edges and one the
// reconciler drives alone.
const movesJSON = `{"data":{"workflowTransitions":[
	{"toStateId":"s-done","name":"Finish","roles":["kind:human"],
	 "toState":{"name":"done","description":"merged"}},
	{"toStateId":"s-review","name":"Request review","roles":["kind:human"],
	 "toState":{"name":"needs_review","description":"a person looks"}},
	{"toStateId":"s-auto","name":"Auto close","roles":["kind:plugin"],
	 "toState":{"name":"auto_closed","description":"the reconciler closed"}}
]}}`

// movesFixture builds transition moves over two held cards in s-open.
func movesFixture(t *testing.T, update func(ctx context.Context, id string, fields map[string]any) error) (*KanbanTransitionMoves, *TransitionOptions) {
	t.Helper()
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		return outOfEach(req, movesJSON), 200
	})
	tr := NewTransitionOptions(srv.URL, "", srv.Client())
	fake := newKanbanFakeSource([]data.Row{
		kanbanTestRow("c1", "One", "open", "s-open", "bugs"),
		kanbanTestRow("c2", "Two", "open", "s-open", "tasks"),
	})
	a := NewKanbanAdapter(fake, boardMapping())
	t.Cleanup(a.Close)
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 2 })
	m := NewKanbanTransitionMoves(a, tr, update)
	// Let the first fetch land so targets resolve.
	pumpAdapter(t, a, func() bool { return len(m.MoveTargets("c1")) == 2 })
	return m, tr
}

// TestTransitionOptions_TargetsAndForAgree: Targets carries the same edges
// For returns — id, raw name and verb — and a plugin-only edge is in
// neither.
func TestTransitionOptions_TargetsAndForAgree(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		return outOfEach(req, movesJSON), 200
	})
	tr := NewTransitionOptions(srv.URL, "", srv.Client())
	deadline := time.Now().Add(5 * time.Second)
	for {
		if got := tr.Targets("s-open"); len(got) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("targets never loaded")
		}
		time.Sleep(10 * time.Millisecond)
	}
	targets := tr.Targets("s-open")
	if targets[0].StateID != "s-done" || targets[0].StateName != "done" || targets[0].Verb != "Finish" {
		t.Errorf("target 0 = %+v, want the done id, raw name and verb", targets[0])
	}
	if targets[1].StateID != "s-review" || targets[1].StateName != "needs_review" || targets[1].Verb != "Request review" {
		t.Errorf("target 1 = %+v, want the review id, raw name and verb", targets[1])
	}
	opts := tr.For("s-open")
	if len(opts) != 2 {
		t.Fatalf("For = %+v, want the same two human edges", opts)
	}
	for i, tg := range targets {
		if opts[i].Value != tg.StateID {
			t.Errorf("option %d value = %q, want target id %q", i, opts[i].Value, tg.StateID)
		}
	}
	if got := tr.Targets(""); got != nil {
		t.Errorf("Targets(\"\") = %v, want nil", got)
	}
}

// TestKanbanTransitionMoves_Targets: a card's targets carry the target
// state's id, name and a label of verb and state label; a card whose
// transitions still load gets nil.
func TestKanbanTransitionMoves_Targets(t *testing.T) {
	m, _ := movesFixture(t, func(context.Context, string, map[string]any) error { return nil })
	targets := m.MoveTargets("c1")
	if len(targets) != 2 {
		t.Fatalf("targets = %+v, want 2", targets)
	}
	if targets[0].ID != "s-done" || targets[0].Value != "done" {
		t.Errorf("target 0 = %+v, want id s-done value done", targets[0])
	}
	if targets[0].Label != "Finish → Done" {
		t.Errorf("target 0 label = %q, want verb, arrow and state label", targets[0].Label)
	}
	if targets[1].Label != "Request review → Needs Review" {
		t.Errorf("target 1 label = %q, want verb, arrow and state label", targets[1].Label)
	}
	if got := m.MoveTargets("unknown"); got != nil {
		t.Errorf("unknown card targets = %v, want nil", got)
	}

	// A card in a state whose transitions never load gets nil: the guide
	// does not know yet, so nothing accepts the drag.
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		<-release
		return outOfEach(req, movesJSON), 200
	})
	tr := NewTransitionOptions(srv.URL, "", srv.Client())
	fake := newKanbanFakeSource([]data.Row{kanbanTestRow("c9", "Nine", "open", "s-open", "bugs")})
	a := NewKanbanAdapter(fake, boardMapping())
	t.Cleanup(a.Close)
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 1 })
	slow := NewKanbanTransitionMoves(a, tr, func(context.Context, string, map[string]any) error { return nil })
	if got := slow.MoveTargets("c9"); got != nil {
		t.Errorf("loading card targets = %v, want nil while transitions load", got)
	}
}

// TestKanbanTransitionMoves_MoveCardWritesStateID: MoveCard writes stateId
// and reports done(true).
func TestKanbanTransitionMoves_MoveCardWritesStateID(t *testing.T) {
	var mu sync.Mutex
	var gotID string
	var gotFields map[string]any
	m, _ := movesFixture(t, func(_ context.Context, id string, fields map[string]any) error {
		mu.Lock()
		gotID, gotFields = id, fields
		mu.Unlock()
		return nil
	})
	done := make(chan bool, 1)
	m.MoveCard("c1", inputs.KanbanMoveTarget{ID: "s-done", Value: "done", Label: "Finish → Done"}, 0, func(ok bool) { done <- ok })
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("done(false) on a successful write")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("MoveCard never called done")
	}
	mu.Lock()
	defer mu.Unlock()
	if gotID != "c1" {
		t.Errorf("write id = %q, want c1", gotID)
	}
	if gotFields["stateId"] != "s-done" {
		t.Errorf("write fields = %v, want stateId s-done", gotFields)
	}
}

// TestKanbanTransitionMoves_RefusedWriteReportsOnce: a refused write
// reports done(false) exactly once and one KanbanMoveError arrives on
// Poll.
func TestKanbanTransitionMoves_RefusedWriteReportsOnce(t *testing.T) {
	refused := errors.New("transition refused: needs review first")
	m, _ := movesFixture(t, func(context.Context, string, map[string]any) error { return refused })
	var errs []KanbanMoveError
	unsub := m.SubscribeMoveError(func(e KanbanMoveError) { errs = append(errs, e) })
	defer unsub()

	done := make(chan bool, 2)
	m.MoveCard("c1", inputs.KanbanMoveTarget{ID: "s-done", Value: "done"}, 0, func(ok bool) { done <- ok })
	select {
	case ok := <-done:
		if ok {
			t.Fatal("done(true) on a refused write")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("MoveCard never called done")
	}
	select {
	case <-done:
		t.Fatal("done called more than once")
	case <-time.After(200 * time.Millisecond):
	}
	m.Poll()
	if len(errs) != 1 {
		t.Fatalf("errors = %+v, want exactly one", errs)
	}
	if errs[0].Card != "c1" || errs[0].Title != "One" || !errors.Is(errs[0].Err, refused) {
		t.Errorf("error = %+v, want the card, its title and the refusal", errs[0])
	}
	m.Poll()
	if len(errs) != 1 {
		t.Errorf("errors = %+v after a second Poll, want no redelivery", errs)
	}
}

// TestKanbanTransitionMoves_WarmLoadsDistinctStates: Warm asks once per
// distinct state among the held rows.
func TestKanbanTransitionMoves_WarmLoadsDistinctStates(t *testing.T) {
	var mu sync.Mutex
	var requested []string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		mu.Lock()
		requested = append(requested, askedStates(req)...)
		mu.Unlock()
		return outOfEach(req, `{"data":{"workflowTransitions":[]}}`), 200
	})
	tr := NewTransitionOptions(srv.URL, "", srv.Client())
	fake := newKanbanFakeSource([]data.Row{
		kanbanTestRow("c1", "One", "open", "s-open", "bugs"),
		kanbanTestRow("c2", "Two", "open", "s-open", "tasks"),
		kanbanTestRow("c3", "Three", "todo", "s-todo", "bugs"),
		kanbanTestRow("c4", "Four", "todo", "", "bugs"),
	})
	a := NewKanbanAdapter(fake, boardMapping())
	t.Cleanup(a.Close)
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 4 })
	m := NewKanbanTransitionMoves(a, tr, func(context.Context, string, map[string]any) error { return nil })
	// The constructor's reload subscription already warmed once; warm
	// again explicitly and count distinct states.
	m.Warm()
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(requested)
		mu.Unlock()
		if n >= 2 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	seen := map[string]bool{}
	for _, s := range requested {
		seen[s] = true
	}
	if len(seen) != 2 || !seen["s-open"] || !seen["s-todo"] {
		t.Errorf("requested states = %v, want exactly s-open and s-todo", requested)
	}
}

// Compile-time proof is in kanban_moves.go; this keeps the guide honest at
// runtime too.
func TestKanbanTransitionMoves_SatisfiesGuide(t *testing.T) {
	var _ inputs.KanbanMoveGuide = (*KanbanTransitionMoves)(nil)
}
