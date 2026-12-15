package pages

import "github.com/ricochet2200/glimmer/core"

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
	return c
}
