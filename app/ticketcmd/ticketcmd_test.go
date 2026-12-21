package ticketcmd

import (
	"context"
	"errors"
	"testing"

	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/action"
)

func testDeps(exec *FakeExecutor, ctx Context) (Deps, *[]string) {
	var texts []string
	return Deps{
		Exec:       exec,
		Context:    func() Context { return ctx },
		OpenTicket: func(id string) { texts = append(texts, "open:"+id) },
		OpenQueue:  func(id string) { texts = append(texts, "queue:"+id) },
		Notify:     notify.Func(func(n notify.Note) { texts = append(texts, n.Text) }),
	}, &texts
}

func runID(t *testing.T, reg *action.Registry, id string) {
	t.Helper()
	if _, err := reg.Run(context.Background(), nil, id, action.EmptyArgs()); err != nil {
		t.Fatalf("%s did not run: %v", id, err)
	}
}

func TestAssignMeBulk(t *testing.T) {
	exec := &FakeExecutor{}
	d, statuses := testDeps(exec, Context{ActorID: "u1", TicketIDs: []string{"a", "b"}})
	reg := action.New()
	RegisterMVP(reg, d)
	runID(t, reg, "ticket.assign-me")
	if len(exec.Updates) != 2 || exec.Updates[0].Fields["assigneeId"] != "u1" {
		t.Fatalf("updates = %+v, want assignee u1 on both", exec.Updates)
	}
	if (*statuses)[len(*statuses)-1] != "Assigned 2 tickets." {
		t.Fatalf("status = %q", (*statuses)[len(*statuses)-1])
	}
}

func TestAssignMeGatedWithoutActor(t *testing.T) {
	exec := &FakeExecutor{}
	d, _ := testDeps(exec, Context{TicketIDs: []string{"a"}})
	reg := action.New()
	RegisterMVP(reg, d)
	if len(reg.Available(nil)) != 6 {
		t.Fatalf("available = %d, want 6 (actor verbs gated)", len(reg.Available(nil)))
	}
}

func TestVerbErrorSurfacesStatus(t *testing.T) {
	exec := &FakeExecutor{FireErr: errors.New("guard denied: needs approval")}
	d, statuses := testDeps(exec, Context{ActorID: "u1", TicketIDs: []string{"a"}})
	reg := action.New()
	RegisterMVP(reg, d)
	runID(t, reg, "ticket.mark-done")
	if len(exec.Transitions) != 1 || exec.Transitions[0].Name != "Done" {
		t.Fatalf("transitions = %+v", exec.Transitions)
	}
	got := (*statuses)[len(*statuses)-1]
	if got != "Marked done failed on a: guard denied: needs approval" {
		t.Fatalf("status = %q, want the denial surfaced", got)
	}
}

func TestOpenNeedsSingleTicket(t *testing.T) {
	exec := &FakeExecutor{}
	d, statuses := testDeps(exec, Context{ActorID: "u1", TicketIDs: []string{"a", "b"}})
	reg := action.New()
	RegisterMVP(reg, d)
	runID(t, reg, "ticket.open")
	if (*statuses)[len(*statuses)-1] != "Select a single ticket to open." {
		t.Fatalf("status = %q", (*statuses)[len(*statuses)-1])
	}
	d2, statuses2 := testDeps(exec, Context{ActorID: "u1", TicketIDs: []string{"a"}})
	reg2 := action.New()
	RegisterMVP(reg2, d2)
	runID(t, reg2, "ticket.open")
	if (*statuses2)[len(*statuses2)-1] != "open:a" {
		t.Fatalf("status = %q, want open:a", (*statuses2)[len(*statuses2)-1])
	}
}

func TestSyncTransitionsConverges(t *testing.T) {
	exec := &FakeExecutor{}
	d, _ := testDeps(exec, Context{ActorID: "u1", TicketIDs: []string{"a"}})
	reg := action.New()
	RegisterMVP(reg, d)
	SyncTransitions(reg, d, []string{"In Progress", "Done"})
	if _, ok := reg.Resolve(nil, "ticket.transition-to-in-progress"); !ok {
		t.Fatal("in-progress verb missing")
	}
	if _, ok := reg.Resolve(nil, "ticket.transition-to-done"); !ok {
		t.Fatal("done verb missing")
	}
	SyncTransitions(reg, d, []string{"Done"})
	if _, ok := reg.Resolve(nil, "ticket.transition-to-in-progress"); ok {
		t.Fatal("stale verb survived re-sync")
	}
	if _, ok := reg.Resolve(nil, "ticket.mark-done"); !ok {
		t.Fatal("static verb removed by sync")
	}
	runID(t, reg, "ticket.transition-to-done")
	if len(exec.Transitions) != 1 || exec.Transitions[0].Name != "Done" {
		t.Fatalf("transitions = %+v", exec.Transitions)
	}
}
