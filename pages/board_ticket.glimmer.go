// Edit this file visually:
//
//	GARNISH_OPEN=pages/board_ticket.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (boardTicket *BoardTicket) Build() {
	boardTicket.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	board_ticket := dialogs.NewDialog("board-ticket")
	board_ticket.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	board_ticket.Title = "Ticket"
	board_ticket.MaxWidthVariant = dialogs.DialogMaxWidthMD
	board_ticket.FullWidth = true
	board_ticket_column := NewTicketColumn("board-ticket-column")
	board_ticket_column.SetStretch(1, 0)
	board_ticket.AddChild(board_ticket_column)
	boardTicket.AddChild(board_ticket)
	board_ticket_open := inputs.NewButton("board-ticket-open", "Open in Tickets")
	catalog.ApplyVariant(board_ticket_open, "Button", "Text")
	boardTicket.AddChild(board_ticket_open)
	board_ticket_close := inputs.NewButton("board-ticket-close", "Close")
	catalog.ApplyVariant(board_ticket_close, "Button", "Text")
	boardTicket.AddChild(board_ticket_close)

	// Wires
	board_ticket.SubscribeDismissed(func() { boardTicket.release() })
	board_ticket_open.SubscribeClicked(func() { boardTicket.openInTickets() })
	board_ticket_close.SubscribeClicked(func() { boardTicket.close() })
}
