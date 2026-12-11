package ticketcmd

import (
	"context"
)

// FakeExecutor records calls and replays scripted errors. Tests assert
// what verbs asked for, not what any server did. Shared (non-test file)
// so other packages' tests — macros applies, palette picks — drive verbs
// through the same fake.
type FakeExecutor struct {
	Updates     []UpdateCall
	Transitions []TransitionCall
	Comments    []CommentCall
	UpdateErr   error
	FireErr     error
	CommentErr  error
}

// UpdateCall records one UpdateTicket invocation.
type UpdateCall struct {
	ID     string
	Fields map[string]any
}

// TransitionCall records one FireTransition invocation.
type TransitionCall struct {
	ID   string
	Name string
}

// CommentCall records one PostComment invocation.
type CommentCall struct {
	ID   string
	Body string
}

// UpdateTicket records the field write and replays UpdateErr.
func (f *FakeExecutor) UpdateTicket(_ context.Context, id string, fields map[string]any) error {
	f.Updates = append(f.Updates, UpdateCall{ID: id, Fields: fields})
	return f.UpdateErr
}

// FireTransition records the transition ask and replays FireErr.
func (f *FakeExecutor) FireTransition(_ context.Context, id, name string) error {
	f.Transitions = append(f.Transitions, TransitionCall{ID: id, Name: name})
	return f.FireErr
}

// PostComment records the comment and replays CommentErr.
func (f *FakeExecutor) PostComment(_ context.Context, id, body string) error {
	f.Comments = append(f.Comments, CommentCall{ID: id, Body: body})
	return f.CommentErr
}
