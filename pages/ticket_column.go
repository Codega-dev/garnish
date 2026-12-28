package pages

import (
	"github.com/ricochet2200/glimmer/core"

	"example.com/garnish/cards"
)

// TicketColumn shows one ticket top to bottom: its title, state and
// people, its runs, the view for its kind, and its comments and history. It declares the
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

// SetTitleShown hides (false) or shows (true) the ticket's title in the
// column. A host that shows the title itself, as the Board's dialog does,
// hides it here.
func (c *TicketColumn) SetTitleShown(shown bool) {
	if title := core.FindByID(c, headerTitle); title != nil {
		title.Base().SetVisible(shown)
	}
}
