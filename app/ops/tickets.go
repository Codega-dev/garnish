package ops

import (
	"errors"
)

var errEmptyTicket = errors.New("ops: ticket title and group are both required")

// CreateTicketResult decodes a createTickets mutation response.
type CreateTicketResult struct {
	CreateTickets NodeResult `json:"createTickets"`
}

// CreateTicket creates a row in the tickets table. The server auto-manages
// the ltree path from parentId — callers never send path.
//
// Deprecated for new ticket makers: prefer app/ticketintake (validated
// title+description plus before/after evidence keys) with app/bugintake or
// app/taskintake. This op stays for the generic tickets-table shape its
// callers need, but it validates the same floor: a title-less ticket renders
// as "Untitled" and an evidence-free one stages the facts face.
type CreateTicket struct {
	Title    string
	GroupID  string
	ParentID string // empty = no parent
}

// Validate rejects tickets that cannot render.
func (op CreateTicket) Validate() error {
	if len(op.Title) == 0 || len(op.GroupID) == 0 {
		return errEmptyTicket
	}
	return nil
}

func (op CreateTicket) GraphQL() string {
	return `mutation($t:String!,$g:String!,$p:ID){
        createTickets(input:{title:$t,groupId:$g,parentId:$p}){ id }
    }`
}
func (op CreateTicket) Vars() map[string]any {
	return map[string]any{
		"t": op.Title,
		"g": op.GroupID,
		"p": nilIfEmpty(op.ParentID),
	}
}

// UpdateTicketParentResult decodes an updateTickets mutation response.
type UpdateTicketParentResult struct {
	UpdateTickets NodeResult `json:"updateTickets"`
}

// UpdateTicketParent moves a ticket under a new parent (any kind under any
// kind); empty ParentID moves to root. The server rewrites the subtree's
// paths atomically with a cycle check.
type UpdateTicketParent struct {
	ID       string
	ParentID string
}

func (op UpdateTicketParent) GraphQL() string {
	return `mutation($id:ID!,$p:ID){ updateTickets(id:$id, input:{parentId:$p}){ id } }`
}
func (op UpdateTicketParent) Vars() map[string]any {
	return map[string]any{"id": op.ID, "p": nilIfEmpty(op.ParentID)}
}

// DeleteTicket removes a row from the tickets table.
type DeleteTicket struct {
	ID string
}

func (op DeleteTicket) GraphQL() string {
	return `mutation($id:ID!){ deleteTickets(id:$id) }`
}
func (op DeleteTicket) Vars() map[string]any { return map[string]any{"id": op.ID} }

// ListTickets is the list-query Op for the tickets table.
type ListTickets struct{}

func (ListTickets) GraphQL() string      { return "" }
func (ListTickets) Vars() map[string]any { return nil }
func (ListTickets) QueryField() string   { return "tickets" }

// nilIfEmpty returns nil when s is empty, otherwise s. Used for nullable
// GraphQL ID variables where an empty string should transmit as null.
func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
