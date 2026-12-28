package pages

import (
	"strings"
	"time"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/tickets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// doubleClickGuard is how long after opening the dialog a press outside it
// is ignored: a person who double-clicks a card opens it with the first
// click, and the second one lands on the backdrop.
const doubleClickGuard = 400 * time.Millisecond

// BoardTicket is the Board's ticket dialog: the Tickets page's detail column
// over the board. Its chrome is board_ticket.glimmer.go (Build). The Board
// builds it on the first open and reuses it, so a kind's view is built once.
//
// **invariant:** a closed dialog holds no ticket: dismissing it clears the
// selection, which also closes the comments thread's connection.
type BoardTicket struct {
	*core.BaseWidget
	ticketDetail
	board    *Board
	dlg      *dialogs.Dialog
	openedAt time.Time
}

// release lets the shown ticket go once the dialog is dismissed.
func (t *BoardTicket) release() { t.selectTicket("") }

// close dismisses the dialog.
func (t *BoardTicket) close() { t.dlg.Close() }

// openInTickets closes the dialog and hands its ticket to the Board's OnOpen.
func (t *BoardTicket) openInTickets() {
	id := t.currentID
	kind := t.board.ticketKind(id)
	t.dlg.Close()
	if t.board.OnOpen != nil {
		t.board.OnOpen(id, kind)
	}
}

// openTicket shows the ticket id over the board. It closes on a click
// outside it, Esc or Close; Open in Tickets hands the ticket to OnOpen.
func (board *Board) openTicket(id string) {
	if board == nil || id == "" {
		return
	}
	t := board.ticketDialog()
	if t.dlg.IsOpen() && t.currentID == id {
		return
	}
	kind := board.ticketKind(id)
	t.ticketDetail.openTicket(id, kind)
	t.refreshDetailHeader()
	t.dlg.Title = tickets.KindLabel(kind)
	t.syncTitle()
	if open := core.FindByID(t.dlg, "board-ticket-open"); open != nil {
		open.Base().SetVisible(board.OnOpen != nil)
	}
	t.openedAt = time.Now()
	t.dlg.OpenIn(board)
}

// syncTitle puts the shown ticket's title in the dialog's title bar, and
// follows a rename. The kind stands in until a title is known.
func (t *BoardTicket) syncTitle() {
	title := strings.TrimSpace(databinding.AsString(gqlsource.RecordValue(t.headerRowNow(), "title")))
	if title == "" || title == t.dlg.Title {
		return
	}
	t.dlg.Title = title
	t.dlg.Repaint()
}

// ticketKind is the kind of a ticket the board holds, "" for any other.
func (board *Board) ticketKind(id string) string {
	if row := board.ticketRow(id); row != nil {
		return tickets.NormalizeKind(row)
	}
	return ""
}

// ticketRow is the row the board's adapter holds for id, or nil.
func (board *Board) ticketRow(id string) map[string]any {
	if board.adapter == nil {
		return nil
	}
	row, ok := board.adapter.Record(data.Key(id))
	if !ok {
		return nil
	}
	return row
}

// ticketDialog builds the dialog once.
func (board *Board) ticketDialog() *BoardTicket {
	if board.ticket == nil {
		board.ticket = newBoardTicket(board)
	}
	return board.ticket
}

// newBoardTicket builds board's ticket dialog, closed. It reads the board's
// held rows and its state and transition caches, so opening a card asks the
// server for nothing the board already knows.
func newBoardTicket(board *Board) *BoardTicket {
	t := &BoardTicket{BaseWidget: core.NewBaseWidget("board-ticket-host"), board: board}
	t.Build()
	t.dlg, _ = core.FindByID(t, "board-ticket").(*dialogs.Dialog)
	// The designer has no slot for a dialog's footer, so Build declares the
	// buttons beside the dialog and they are seated in it here. This host is
	// never laid out or drawn, so only the dialog shows them.
	for _, id := range []string{"board-ticket-open", "board-ticket-close"} {
		t.dlg.AddAction(core.FindByID(t, id))
	}
	column, _ := core.FindByID(t, "board-ticket-column").(*TicketColumn)
	// The dialog is the surface; a filled column would be a card in a card.
	if body, _ := core.FindByID(column, "Container1").(*inputs.Container); body != nil {
		body.SetVariant(theme.ContainerPlain)
	}
	t.host, t.owner, t.rowOf = column, board, board.ticketRow
	t.ticketTransitions, t.stateIDs = board.transitions, board.states
	t.reportHeaderError = func(e databinding.RecordWriteError) {
		board.reportBoardWriteError("", e.Err)
	}
	t.startDetail()
	// The dialog's own title is the ticket's.
	column.SetTitleShown(false)
	column.OnUpdate = func() {
		t.drain()
		t.syncTitle()
	}
	press := t.dlg.OnMouseDown
	t.dlg.OnMouseDown = func(ev *core.MouseEvent) {
		since := ev.When.Sub(t.openedAt)
		if since >= 0 && since < doubleClickGuard && !t.dlg.Bounds().ContainsPoint(ev.ScreenPos) {
			ev.Handled = true
			return
		}
		press(ev)
	}
	return t
}
