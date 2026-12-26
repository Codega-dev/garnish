package pages

import (
	"github.com/ricochet2200/glimmer/core"

	"example.com/garnish/cards"
)

// TicketColumn shows one ticket top to bottom: its state and what it waits
// for, its runs, the view for its kind, and its comments. It declares the
// layout only; a ticketDetail fills it. With no ticket it shows a hint.
type TicketColumn struct {
	*core.BaseWidget
}

// NewTicketColumn builds an empty column.
func NewTicketColumn(id string) *TicketColumn {
	c := &TicketColumn{BaseWidget: core.NewBaseWidget(id)}
	c.SetSelf(c)
	c.Build()
	// The column's header owns the title, Assignee and Owner, so the kind
	// view's default card leaves its own head out. Set here, not in Build: the
	// card is opaque to the glimmer file, which keeps only SetVisible on it.
	if td, ok := core.FindByID(c, "ticket-details").(*cards.TicketDetails); ok {
		td.SetHeadShown(false)
	}
	return c
}
