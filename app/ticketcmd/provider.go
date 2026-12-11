package ticketcmd

import (
	"sync"
)

// Context carries a verb's ambient operands: who acts and on what.
// ActorID is the current user's id ("" = unknown: actor-gated verbs
// disable). TicketIDs is the queue selection and/or active ticket, in
// selection order (empty = nothing selected).
//
// **invariant:** TicketIDs never contains ""; ActorID is "" or a user id.
type Context struct {
	ActorID   string
	TicketIDs []string
}

// Provider holds the ambient command context: the actor and the ticket
// selection. Pages feed it (queue selection, ticket detail); verbs and
// the palette read it through Context. One instance lives on MainPage
// and is shared by every ticket surface, so "select, then act" works
// the same from queues, boards, and detail views.
//
// **invariant:** Context never carries a "" ticket id; SetTickets drops
// blanks. ActorID is "" until SetActor names the user.
type Provider struct {
	mu      sync.Mutex
	actor   string
	tickets []string
}

// NewProvider returns an empty Provider.
func NewProvider() *Provider {
	return &Provider{}
}

// SetActor names the current user ("" = unknown: actor verbs disable).
func (p *Provider) SetActor(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.actor = id
}

// SetTickets replaces the selection (copied; blanks dropped).
func (p *Provider) SetTickets(ids []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tickets = p.tickets[:0]
	for _, id := range ids {
		if id != "" {
			p.tickets = append(p.tickets, id)
		}
	}
}

// Context snapshots the ambient operands for verbs.
func (p *Provider) Context() Context {
	p.mu.Lock()
	defer p.mu.Unlock()
	return Context{
		ActorID:   p.actor,
		TicketIDs: append([]string(nil), p.tickets...),
	}
}
