package ticketcmd

import (
	"context"
	"testing"

	"github.com/ricochet2200/glimmer/action"
)

func TestProviderFeedsContext(t *testing.T) {
	p := NewProvider()
	if got := p.Context(); got.ActorID != "" || len(got.TicketIDs) != 0 {
		t.Fatalf("empty provider = %+v", got)
	}
	p.SetActor("u1")
	p.SetTickets([]string{"a", "", "b"})
	got := p.Context()
	if got.ActorID != "u1" || len(got.TicketIDs) != 2 {
		t.Fatalf("context = %+v, want actor u1 + 2 tickets (blank dropped)", got)
	}
	got.TicketIDs[0] = "mut"
	if p.Context().TicketIDs[0] != "a" {
		t.Fatal("Context must snapshot, not alias")
	}
	p.SetActor("")
	if len((Deps{Context: p.Context}.ctx().TicketIDs)) != 2 {
		t.Fatal("clearing the actor must keep tickets")
	}
}

func TestVerbsTolerateNilDeps(t *testing.T) {
	reg := action.New()
	RegisterMVP(reg, Deps{})
	_, _ = reg.Run(context.Background(), nil, "ticket.assign-me", action.EmptyArgs())
	_, _ = reg.Run(context.Background(), nil, "ticket.open", action.EmptyArgs())
}
