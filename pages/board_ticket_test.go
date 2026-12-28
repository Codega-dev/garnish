package pages

import (
	"testing"

	"example.com/garnish/app/tickets"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The dialog's title is the ticket's title, once: the detail column under it
// does not repeat it, a rename shows, and a ticket with no title yet falls
// back to its kind.
func TestBoardTicket_TitleIsTheTickets(t *testing.T) {
	board := NewBoard()
	bt := board.ticketDialog()
	row := map[string]any{"id": "t-1", "title": "Epic 1269 — Backups"}
	bt.rowOf = func(id string) map[string]any { return row }

	bt.currentID = "t-1"
	bt.syncTitle()
	if bt.dlg.Title != "Epic 1269 — Backups" {
		t.Errorf("dialog title = %q, want the ticket's title", bt.dlg.Title)
	}
	title := core.FindByID(bt.dlg, "ticket-detail-title")
	if title == nil || title.Base().IsVisible() {
		t.Error("the column repeats the title under the dialog's title")
	}
	row["title"] = "Epic 1269 — Restores"
	bt.syncTitle()
	if bt.dlg.Title != "Epic 1269 — Restores" {
		t.Errorf("dialog title after a rename = %q", bt.dlg.Title)
	}
	bt.dlg.Title = tickets.KindLabel("epics")
	row["title"] = ""
	bt.syncTitle()
	if bt.dlg.Title != tickets.KindLabel("epics") {
		t.Errorf("dialog title without a ticket title = %q, want the kind", bt.dlg.Title)
	}
}

// The Tickets page keeps the title in the column, and a link to a comment
// raises the Comments tab.
func TestTickets_ActivityTabs(t *testing.T) {
	page := newTicketsForLayout(t)
	twoTickets(page)
	page.selectTicket("b-1")
	if title := core.FindByID(page, "ticket-detail-title"); title == nil || !title.Base().IsVisible() {
		t.Error("the Tickets page shows no ticket title")
	}
	tabs, _ := core.FindByID(page, "ticket-activity-tabs").(*inputs.TabView)
	if tabs == nil || page.history == nil {
		t.Fatal("the column has no Activity tabs or no history")
	}
	if tabs.Active() != 0 {
		t.Errorf("tab %d is open first, want Comments", tabs.Active())
	}
	tabs.Select(1)
	page.openTicketComment("b-1", "c-1")
	if tabs.Active() != 0 {
		t.Error("a link to a comment leaves the History tab open")
	}
}
