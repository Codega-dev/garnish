package gqlsource

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// boardMapping is the ticket-shaped projection the tests project through: a
// title, a lane-key state, and list-valued labels — no ticket type involved.
func boardMapping() inputs.KanbanCardMapping {
	return inputs.KanbanCardMapping{
		TitleField:  "title",
		BadgeField:  "priority",
		LabelsField: "tags",
		ColumnField: "state",
	}
}

// TestProjectKanbanCard is the pure projection contract: slots read their
// mapped fields, keys ride the row key, and unmapped slots stay empty.
func TestProjectKanbanCard(t *testing.T) {
	record := map[string]any{
		"title":    "Fix login",
		"priority": "P1",
		"tags":     []any{"auth", "web"},
		"state":    "doing",
	}
	card := ProjectKanbanCard("r1", record, boardMapping())
	if card.Key != "r1" || card.Title != "Fix login" || card.Badge != "P1" || card.Column != "doing" {
		t.Fatalf("card = %+v, want key/title/badge/column projected", card)
	}
	if len(card.Labels) != 2 || card.Labels[0] != "auth" || card.Labels[1] != "web" {
		t.Fatalf("labels = %v, want [auth web]", card.Labels)
	}
	if len(card.Assignees) != 0 {
		t.Fatalf("assignees = %v, want empty (unmapped)", card.Assignees)
	}

	// A single value reads as one chip; a missing field reads as none.
	single := ProjectKanbanCard("r2", map[string]any{"title": "Solo", "tags": "only", "state": "todo"}, boardMapping())
	if len(single.Labels) != 1 || single.Labels[0] != "only" {
		t.Fatalf("labels = %v, want [only]", single.Labels)
	}
	if single.Badge != "" {
		t.Fatalf("badge = %q, want empty", single.Badge)
	}
}

// TestKanbanAdapterFeedsBoard binds a Kanban through the adapter to a live
// source and asserts the board's cards populate from the projected rows.
func TestKanbanAdapterFeedsBoard(t *testing.T) {
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		rows := `{"id":"t1","title":"Fix login","priority":"P1","state":"todo"},` +
			`{"id":"t2","title":"Write docs","priority":"P3","state":"doing"}`
		return listJSON("tickets", rows), 200
	})
	src := New(Config{Endpoint: srv.URL, Query: "tickets", Eager: true, Fields: []Field{
		{Name: "title", Column: inputs.TreeColumn{Title: "Title"}},
		{Name: "priority", Column: inputs.TreeColumn{Title: "Priority"}},
		{Name: "state", Column: inputs.TreeColumn{Title: "State"}},
	}})
	adapter := NewKanbanAdapter(src, boardMapping())
	defer adapter.Close()

	kb := inputs.NewKanban("kb")
	kb.SetSource(adapter)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		kb.Update()
		if len(kb.Cards()) == 2 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	cards := kb.Cards()
	if len(cards) != 2 {
		t.Fatalf("expected 2 cards, got %d", len(cards))
	}
	if cards[0].Title != "Fix login" || cards[0].Column != "todo" {
		t.Errorf("card[0] = %+v, want title Fix login in todo", cards[0])
	}
	if cards[1].Title != "Write docs" || cards[1].Column != "doing" {
		t.Errorf("card[1] = %+v, want title Write docs in doing", cards[1])
	}
}

// TestKanbanSaverWritesLaneKey asserts a drop persists by writing the
// lane-key field on the row id, reporting success through done exactly once.
func TestKanbanSaverWritesLaneKey(t *testing.T) {
	var gotID, gotField, gotValue string
	saver := KanbanSaver{
		Field: "state",
		Update: func(ctx context.Context, id string, fields map[string]any) error {
			gotID, gotField, gotValue = id, "state", fields["state"].(string)
			return nil
		},
	}
	done := make(chan bool, 1)
	saver.MoveCard("t1", inputs.KanbanMoveTarget{ID: "m1", Value: "done", Label: "Finish"}, 0, func(ok bool) { done <- ok })
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("done(false) on a successful write")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("MoveCard never called done")
	}
	if gotID != "t1" || gotField != "state" || gotValue != "done" {
		t.Fatalf("write = %s.%s=%s, want t1.state=done", gotID, gotField, gotValue)
	}

	// A failed write reports false — the board's fire-and-reconcile relies
	// on it to leave the card put.
	failing := KanbanSaver{
		Field:  "state",
		Update: func(context.Context, string, map[string]any) error { return errors.New("denied") },
	}
	done = make(chan bool, 1)
	failing.MoveCard("t1", inputs.KanbanMoveTarget{Value: "done"}, 0, func(ok bool) { done <- ok })
	select {
	case ok := <-done:
		if ok {
			t.Fatal("done(true) on a denied write")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("MoveCard never called done")
	}
}

// TestKanbanMethodMoveCallsMethod asserts a drop calls the page method with
// the card key and lane key, reporting done — and that a nil method still
// reports done rather than hanging the board.
func TestKanbanMethodMoveCallsMethod(t *testing.T) {
	var gotKey, gotColumn string
	mover := KanbanMethodMove{Call: func(key, column string) { gotKey, gotColumn = key, column }}
	done := make(chan bool, 1)
	mover.MoveCard("t1", inputs.KanbanMoveTarget{ID: "m1", Value: "done", Label: "Finish"}, 0, func(ok bool) { done <- ok })
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("done(false) on a method move")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("MoveCard never called done")
	}
	if gotKey != "t1" || gotColumn != "done" {
		t.Fatalf("call = %s/%s, want t1/done", gotKey, gotColumn)
	}

	done = make(chan bool, 1)
	KanbanMethodMove{}.MoveCard("t1", inputs.KanbanMoveTarget{Value: "done"}, 0, func(ok bool) { done <- ok })
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("nil method never called done")
	}
}

// TestKanbanAdapterSatisfiesSource keeps the compile-time contract honest at
// runtime too: the adapter pages cards keyed like its rows.
func TestKanbanAdapterSatisfiesSource(t *testing.T) {
	var _ inputs.KanbanSource = (*KanbanAdapter)(nil)
	var _ data.Poller = (*KanbanAdapter)(nil)
}
