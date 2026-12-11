package ticketcmd

import (
	"context"
	"errors"
)

// FuncExecutor adapts three host closures to Executor. Each nil hook
// reports itself instead of panicking, so verbs registered before their
// live sources bind degrade to status notes ("Not connected.",
// "Transitions aren't wired yet.") rather than crashing the palette.
//
// Hosts bind Update to a field-update path (gqlsource field writes),
// Transit to a workflow owner call, and Comment to the thread writer as
// each becomes available — independently, in any order.
type FuncExecutor struct {
	Update  func(ctx context.Context, id string, fields map[string]any) error
	Transit func(ctx context.Context, id, name string) error
	Comment func(ctx context.Context, id, body string) error
}

// UpdateTicket writes fields or reports the update path missing.
func (f FuncExecutor) UpdateTicket(ctx context.Context, id string, fields map[string]any) error {
	if f.Update == nil {
		return errors.New("ticket updates aren't wired to a source yet")
	}
	return f.Update(ctx, id, fields)
}

// FireTransition asks for the state move or reports the owner missing.
func (f FuncExecutor) FireTransition(ctx context.Context, id, name string) error {
	if f.Transit == nil {
		return errors.New("transitions aren't wired to a workflow owner yet")
	}
	return f.Transit(ctx, id, name)
}

// PostComment posts the body or reports the thread writer missing.
func (f FuncExecutor) PostComment(ctx context.Context, id, body string) error {
	if f.Comment == nil {
		return errors.New("comments aren't wired to a thread writer yet")
	}
	return f.Comment(ctx, id, body)
}
