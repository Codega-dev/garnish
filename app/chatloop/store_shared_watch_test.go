package chatloop

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/server/gql"
)

type fakeQueryCall struct {
	Query string
	Vars  map[string]any
}

type fakeTurnRow struct {
	ID        string
	CommentID string
	TicketID  string
	Body      string
	Draft     string
	Status    string
}

type fakeTurnExec struct {
	mu    sync.Mutex
	calls []fakeQueryCall
	turns map[string]fakeTurnRow
}

func (f *fakeTurnExec) Execute(ctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	copied := make(map[string]any, len(vars))
	ids := stringSlice(vars["ids"])
	for k, v := range vars {
		copied[k] = v
	}
	copied["ids"] = ids
	f.mu.Lock()
	f.calls = append(f.calls, fakeQueryCall{Query: doc, Vars: copied})
	f.mu.Unlock()

	turns := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		tr, ok := f.turns[id]
		if !ok {
			continue
		}
		turns = append(turns, map[string]any{
			"id":         tr.ID,
			"commentId":  tr.CommentID,
			"ticketId":   tr.TicketID,
			"turn":       1,
			"role":       "assistant",
			"status":     tr.Status,
			"draftBody":  tr.Draft,
			"thinking":   "",
			"toolCalls":  nil,
			"toolCallId": nil,
			"error":      nil,
			"comment": map[string]any{
				"id":        tr.CommentID,
				"ticketId":  tr.TicketID,
				"body":      tr.Body,
				"createdAt": "2026-01-01T00:00:00Z",
			},
		})
	}
	raw, err := json.Marshal(map[string]any{
		"ticketCommentTurns": turns,
		"ticketAttachments":  []any{},
	})
	return raw, err
}

func (f *fakeTurnExec) snapshot() []fakeQueryCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := make([]fakeQueryCall, len(f.calls))
	for i, c := range f.calls {
		cp[i] = fakeQueryCall{Query: c.Query, Vars: map[string]any{}}
		for k, v := range c.Vars {
			cp[i].Vars[k] = v
		}
	}
	return cp
}

func (f *fakeTurnExec) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func stringSlice(v any) []string {
	switch x := v.(type) {
	case []string:
		return append([]string(nil), x...)
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

type fakePayloadWatch struct {
	mu           sync.Mutex
	turnOpens    int
	turnCloses   int
	streamOpens  int
	streamCloses int
	turnCallback []func(json.RawMessage)
	nextID       int
}

func (f *fakePayloadWatch) watch(ctx context.Context, wsURL, apiKey, subQuery string, onNext func(json.RawMessage), onConnect, onDrop func()) {
	isTurn := strings.Contains(subQuery, "ticketCommentTurnsEvents")
	if onConnect != nil {
		onConnect()
	}
	f.mu.Lock()
	id := f.nextID
	f.nextID++
	if isTurn {
		f.turnOpens++
		f.turnCallback = append(f.turnCallback, onNext)
	} else {
		f.streamOpens++
	}
	f.mu.Unlock()

	<-ctx.Done()
	if onDrop != nil {
		onDrop()
	}

	f.mu.Lock()
	if isTurn {
		f.turnCloses++
	} else {
		f.streamCloses++
	}
	_ = id
	f.mu.Unlock()
}

func (f *fakePayloadWatch) emitTurn(t *testing.T, raw json.RawMessage) {
	t.Helper()
	f.mu.Lock()
	cbs := append([]func(json.RawMessage){}, f.turnCallback...)
	f.mu.Unlock()
	for _, cb := range cbs {
		cb(raw)
	}
}

func (f *fakePayloadWatch) turnOpenCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.turnOpens
}

func (f *fakePayloadWatch) turnCloseCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.turnCloses
}

func turnEventFrame(t *testing.T, turnID string) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"ticketCommentTurnsEvents": map[string]any{
				"eventType":    "UPDATE",
				"resourceType": "ticketcommentturns",
				"resourceID":   turnID,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func waitUntil(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func recvRow(t *testing.T, ch <-chan Row, what string, timeout time.Duration) Row {
	t.Helper()
	select {
	case row, ok := <-ch:
		if !ok {
			t.Fatalf("%s: channel closed", what)
		}
		return row
	case <-time.After(timeout):
		t.Fatalf("timed out waiting for %s", what)
	}
	return Row{}
}

func waitClosed(t *testing.T, ch <-chan Row, what string) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case row, ok := <-ch:
			if !ok {
				return
			}
			t.Fatalf("%s: received unexpected row %+v before close", what, row)
		case <-deadline:
			t.Fatalf("timed out waiting for %s to close", what)
		}
	}
}

func TestChatsShareOneTurnSubscription(t *testing.T) {
	exec := &fakeTurnExec{turns: map[string]fakeTurnRow{
		"turn-1":       {ID: "turn-1", CommentID: "c-1", TicketID: "sess-1", Draft: "hello", Status: "streaming"},
		"turn-2":       {ID: "turn-2", CommentID: "c-2", TicketID: "sess-2", Draft: "world", Status: "streaming"},
		"turn-5":       {ID: "turn-5", CommentID: "c-5", TicketID: "sess-5", Draft: "fifth", Status: "streaming"},
		"turn-foreign": {ID: "turn-foreign", CommentID: "c-foreign", TicketID: "sess-foreign", Draft: "other", Status: "streaming"},
	}}
	watch := &fakePayloadWatch{}
	store := NewStore(gql.New("http://garnish.invalid", "tok"))
	store.exec = exec
	store.payloadWatch = watch.watch

	sessions := []string{"sess-1", "sess-2", "sess-3", "sess-4", "sess-5"}
	cancels := make([]context.CancelFunc, 5)
	chs := make([]<-chan Row, 5)
	for i := range chs {
		ctx, cancel := context.WithCancel(context.Background())
		cancels[i] = cancel
		defer cancel()
		chs[i] = store.Watch(ctx, sessions[i])
	}
	waitUntil(t, 2*time.Second, "one shared turn subscription", func() bool {
		return watch.turnOpenCount() == 1
	})

	// A burst of events for one session's row produces one batched
	// query with the row id deduplicated, and only that watcher sees it.
	frame1 := turnEventFrame(t, "turn-1")
	for i := 0; i < 20; i++ {
		watch.emitTurn(t, frame1)
	}
	row1 := recvRow(t, chs[0], "watcher 1 row", 2*time.Second)
	if row1.ID != "c-1" || row1.SessionID != "sess-1" || row1.Content != "hello" {
		t.Fatalf("watcher 1 row = %+v, want c-1/sess-1/hello", row1)
	}
	waitUntil(t, 2*time.Second, "one batched query", func() bool {
		return exec.callCount() == 1
	})
	calls := exec.snapshot()
	if !strings.Contains(calls[0].Query, "{_in:") {
		t.Fatalf("batched query has no _in filter: %s", calls[0].Query)
	}
	if ids := stringSlice(calls[0].Vars["ids"]); len(ids) != 1 || ids[0] != "turn-1" {
		t.Fatalf("batched query ids = %v, want [turn-1]", ids)
	}
	time.Sleep(30 * time.Millisecond)
	for i := 1; i < 5; i++ {
		select {
		case got := <-chs[i]:
			t.Fatalf("watcher %d received %+v, want only its own rows", i+1, got)
		default:
		}
	}

	// Another session's row reaches only its own watcher.
	frame2 := turnEventFrame(t, "turn-2")
	watch.emitTurn(t, frame2)
	watch.emitTurn(t, frame2)
	row2 := recvRow(t, chs[1], "watcher 2 row", 2*time.Second)
	if row2.ID != "c-2" || row2.SessionID != "sess-2" || row2.Content != "world" {
		t.Fatalf("watcher 2 row = %+v, want c-2/sess-2/world", row2)
	}
	waitUntil(t, 2*time.Second, "second batched query", func() bool {
		return exec.callCount() == 2
	})
	time.Sleep(30 * time.Millisecond)
	for i := 0; i < 5; i++ {
		if i == 1 {
			continue
		}
		select {
		case got := <-chs[i]:
			t.Fatalf("watcher %d received %+v, want only its own rows", i+1, got)
		default:
		}
	}

	// A foreign row is fetched once; repeated rewrites within the bounded
	// window do not refetch it.
	foreign := turnEventFrame(t, "turn-foreign")
	watch.emitTurn(t, foreign)
	waitUntil(t, 2*time.Second, "foreign row batch query", func() bool {
		return exec.callCount() == 3
	})
	time.Sleep(60 * time.Millisecond)
	for i := 0; i < 5; i++ {
		select {
		case got := <-chs[i]:
			t.Fatalf("watcher %d received foreign row %+v", i+1, got)
		default:
		}
	}
	watch.emitTurn(t, foreign)
	time.Sleep(80 * time.Millisecond)
	if got := exec.callCount(); got != 3 {
		t.Fatalf("repeated foreign event refetched: calls = %d, want 3", got)
	}

	// Cancelling four watchers leaves the shared subscription open and
	// the fifth watcher working.
	for i := 0; i < 4; i++ {
		cancels[i]()
	}
	for i := 0; i < 4; i++ {
		waitClosed(t, chs[i], "cancelled watcher channel")
	}
	if watch.turnOpenCount() != 1 || watch.turnCloseCount() != 0 {
		t.Fatalf("turn subscription after cancelling four = opens %d closes %d, want 1/0",
			watch.turnOpenCount(), watch.turnCloseCount())
	}
	frame5 := turnEventFrame(t, "turn-5")
	watch.emitTurn(t, frame5)
	row5 := recvRow(t, chs[4], "watcher 5 row", 2*time.Second)
	if row5.ID != "c-5" || row5.SessionID != "sess-5" || row5.Content != "fifth" {
		t.Fatalf("watcher 5 row = %+v, want c-5/sess-5/fifth", row5)
	}
	waitUntil(t, 2*time.Second, "fifth watcher batched query", func() bool {
		return exec.callCount() == 4
	})

	// Cancelling the last watcher closes the shared subscription.
	cancels[4]()
	waitClosed(t, chs[4], "watcher 5 channel")
	waitUntil(t, 2*time.Second, "shared turn subscription close", func() bool {
		return watch.turnCloseCount() == 1
	})
	if watch.turnOpenCount() != 1 {
		t.Fatalf("turn subscription reopened: opens = %d, want 1", watch.turnOpenCount())
	}
}
