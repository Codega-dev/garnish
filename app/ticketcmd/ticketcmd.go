package ticketcmd

import (
	"context"
	"fmt"
	"strings"

	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/action"
)

// Executor performs ticket mutations for verbs. Pages bind it to live
// sources (gqlsource field updates, plugin workflow transitions, comment
// threads); tests substitute FakeExecutor.
//
// Field names are the GraphQL input names the source layer takes
// ("assigneeId", "priority"); the executor owns that vocabulary, verbs
// only name slots.
type Executor interface {
	UpdateTicket(ctx context.Context, id string, fields map[string]any) error
	FireTransition(ctx context.Context, id, name string) error
	PostComment(ctx context.Context, id, body string) error
}

// Deps wires verbs to the world: Exec performs mutations, Context reads
// the ambient selection, OpenTicket/OpenQueue navigate, Notify reports
// outcomes to the shell as toasts.
type Deps struct {
	Exec       Executor
	Context    func() Context
	OpenTicket func(id string)
	OpenQueue  func(id string)
	Notify     notify.Func
}

func (d Deps) ctx() Context {
	if d.Context == nil {
		return Context{}
	}
	return d.Context()
}

// Ambient snapshots the current operands, tolerating a nil reader.
func (d Deps) Ambient() Context { return d.ctx() }

// Report delivers a Note through the Notify hook, tolerating a nil sink.
func (d Deps) Report(n notify.Note) {
	if d.Notify != nil {
		d.Notify(n)
	}
}

// each runs fn over the context tickets, reporting "verb N ticket(s)"
// on full success or the first error otherwise. Empty selection notes
// itself instead of failing: a fired verb with nothing selected is a
// context problem, not a mutation failure. A nil Exec (no live source
// bound yet) reports "not connected" instead of panicking.
func (d Deps) each(verb string, fn func(ctx context.Context, id string) error) {
	ids := d.ctx().TicketIDs
	if len(ids) == 0 {
		d.Notify.Info("ticket", "Nothing selected.")
		return
	}
	if d.Exec == nil {
		d.Notify.Info("ticket", "Not connected.")
		return
	}
	ctx := context.Background()
	for _, id := range ids {
		if err := fn(ctx, id); err != nil {
			d.Notify.Error(verb, verb+" failed on "+id+": "+err.Error())
			return
		}
	}
	if len(ids) == 1 {
		d.Notify.Success(verb, verb+" 1 ticket.")
		return
	}
	d.Notify.Success(verb, fmt.Sprintf("%s %d tickets.", verb, len(ids)))
}

// RegisterMVP declares and handles the eight ticket verbs, application-wide.
// IDs live under "ticket." (selection verbs) and "queue." (navigation).
// NeedsTickets/NeedsActor become Enabled closures reading the same
// selection and actor the Context provides.
func RegisterMVP(reg *action.Registry, d Deps) {
	needsTickets := func() bool { return len(d.ctx().TicketIDs) > 0 }
	needsActor := func() bool { return d.ctx().ActorID != "" }
	needsBoth := func() bool { return len(d.ctx().TicketIDs) > 0 && d.ctx().ActorID != "" }
	bind := func(id, label string, enabled func() bool, run func()) {
		_ = reg.Declare(action.Action{ID: id, Label: label})
		_, _ = reg.Handle(nil, id, action.Handler{
			Enabled: enabled,
			Run: func(context.Context, action.Args) (action.Result, error) {
				run()
				return action.Result{}, nil
			},
		})
	}
	bind("ticket.assign-me", "Assign to me", needsBoth, func() {
		actor := d.ctx().ActorID
		d.each("Assigned", func(ctx context.Context, id string) error {
			return d.Exec.UpdateTicket(ctx, id, map[string]any{"assigneeId": actor})
		})
	})
	bind("ticket.unassign", "Unassign", needsTickets, func() {
		d.each("Unassigned", func(ctx context.Context, id string) error {
			return d.Exec.UpdateTicket(ctx, id, map[string]any{"assigneeId": nil})
		})
	})
	bind("ticket.priority-urgent", "Set priority: urgent", needsTickets, func() {
		d.each("Prioritized", func(ctx context.Context, id string) error {
			return d.Exec.UpdateTicket(ctx, id, map[string]any{"priority": "urgent"})
		})
	})
	bind("ticket.priority-high", "Set priority: high", needsTickets, func() {
		d.each("Prioritized", func(ctx context.Context, id string) error {
			return d.Exec.UpdateTicket(ctx, id, map[string]any{"priority": "high"})
		})
	})
	bind("ticket.mark-done", "Mark done", needsTickets, func() {
		d.each("Marked done", func(ctx context.Context, id string) error {
			return d.Exec.FireTransition(ctx, id, "Done")
		})
	})
	bind("ticket.reopen", "Reopen", needsTickets, func() {
		d.each("Reopened", func(ctx context.Context, id string) error {
			return d.Exec.FireTransition(ctx, id, "Reopen")
		})
	})
	bind("ticket.open", "Open ticket", needsTickets, func() {
		ids := d.ctx().TicketIDs
		if len(ids) != 1 {
			d.Notify.Info("ticket.open", "Select a single ticket to open.")
			return
		}
		if d.OpenTicket != nil {
			d.OpenTicket(ids[0])
		}
	})
	bind("queue.my-work", "Open my work queue", needsActor, func() {
		if d.OpenQueue != nil {
			d.OpenQueue(d.ctx().ActorID)
		}
	})
}

// transitionRemovers tracks the remove funcs for dynamic per-state verbs,
// per registry, so SyncTransitions can drop stale ids. The registry has no
// Undeclare: removing the handler hides the action from Available.
var transitionRemovers = map[*action.Registry]map[string]func(){}

// TransitionTo builds one per-state verb ("ticket.transition-to-<slug>")
// for a legal target state. Hosts refresh these from WorkflowTransitions
// via SyncTransitions so the palette only offers fireable moves.
func TransitionTo(d Deps, name string) (string, action.Handler) {
	slug := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(name), " ", "-"))
	id := "ticket.transition-to-" + slug
	h := action.Handler{
		Enabled: func() bool { return len(d.ctx().TicketIDs) > 0 },
		Run: func(ctx context.Context, _ action.Args) (action.Result, error) {
			d.each("Moved to "+name, func(ctx context.Context, id string) error {
				return d.Exec.FireTransition(ctx, id, name)
			})
			return action.Result{}, nil
		},
	}
	return id, h
}

// SyncTransitions converges the registry's per-state verbs onto names:// stale transition verbs drop via their remove funcs, missing ones declare
// and bind. Static verbs (including ticket.mark-done) are untouched — only
// the "ticket.transition-to-" prefix is managed here.
func SyncTransitions(reg *action.Registry, d Deps, names []string) {
	const prefix = "ticket.transition-to-"
	want := map[string]bool{}
	if transitionRemovers[reg] == nil {
		transitionRemovers[reg] = map[string]func(){}
	}
	for _, n := range names {
		id, h := TransitionTo(d, n)
		want[id] = true
		_ = reg.Declare(action.Action{ID: id, Label: "Move to " + n})
		if rm, ok := transitionRemovers[reg][id]; ok && rm != nil {
			// Re-binding overwrites, but drop the old remover first so a
			// stale closure never lingers.
			rm()
		}
		rm, _ := reg.Handle(nil, id, h)
		transitionRemovers[reg][id] = rm
	}
	for id, rm := range transitionRemovers[reg] {
		if strings.HasPrefix(id, prefix) && !want[id] {
			if rm != nil {
				rm()
			}
			delete(transitionRemovers[reg], id)
		}
	}
}
