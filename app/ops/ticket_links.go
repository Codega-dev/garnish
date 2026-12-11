package ops

import (
	"fmt"

	"example.com/omni/workflow"
)

// CreateTicketLinkResult decodes a createTicketLinks mutation response.
type CreateTicketLinkResult struct {
	CreateTicketLinks NodeResult `json:"createTicketLinks"`
}

// CreateTicketLink creates a row in the ticketLinks table. Kind is the
// lowercase DSL enum value; it is sent as the enum literal (uppercased on
// the wire, as mci inlines it) — never as a String variable.
type CreateTicketLink struct {
	GroupID      string
	FromTicketID string
	ToTicketID   string
	Kind         string
	Note         string // empty → null on the server
}

// Validate rejects unknown kinds and self links.
func (op CreateTicketLink) Validate() error {
	if _, ok := workflow.Lookup(op.Kind); !ok {
		return fmt.Errorf("ops: unknown link kind %q", op.Kind)
	}
	if op.FromTicketID != "" && op.FromTicketID == op.ToTicketID {
		return fmt.Errorf("ops: cannot link a ticket to itself")
	}
	return nil
}

func (op CreateTicketLink) GraphQL() string {
	return fmt.Sprintf(`mutation($g:ID!,$f:ID!,$t:ID!,$n:String){
        createTicketLinks(input:{
          groupId:$g, fromTicketId:$f, toTicketId:$t, kind:%s, note:$n
        }){ id }
    }`, op.Kind)
}
func (op CreateTicketLink) Vars() map[string]any {
	return map[string]any{
		"g": op.GroupID,
		"f": op.FromTicketID,
		"t": op.ToTicketID,
		"n": nilIfEmpty(op.Note),
	}
}
