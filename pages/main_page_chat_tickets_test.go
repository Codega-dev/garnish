package pages

import (
	"testing"

	"example.com/garnish/app/chattickets"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// A ticket title in either chat (the designer's Chat1, the Designer's
// New design tab's designs-chat) raises the Tickets page with that ticket open —
// MainPage wires each panel's open requests.
func TestMainPage_ChatDrawerLinkOpensTicket(t *testing.T) {
	s := newTestShell(t)
	tp, _ := core.FindByID(s, "tickets").(*Tickets)
	if tp == nil {
		t.Fatal("no Tickets page in the shell")
	}
	want := ShellPageIndex(s.shell, func(w core.Widget) bool { return core.FindByID(w, "tickets") == core.Widget(tp) })
	if want < 0 {
		t.Fatal("no rail page holds the Tickets page")
	}
	// The shell boot starts both panels over the live session store, so
	// their first tab lands off the UI thread; pump until it is in place.
	waitChatTabsReady(t, s)
	for _, panelID := range []string{"Chat1", "designs-chat"} {
		tabs, ok := core.FindByID(s, panelID).(*cards.ChatTabsPanel)
		if !ok || tabs == nil {
			t.Fatalf("chat panel %s not found", panelID)
		}
		s.shell.Select((want + 1) % s.shell.PageCount())
		if s.shell.Active() == want {
			t.Fatal("Tickets page already active; the test cannot tell a raise apart")
		}

		ticketID := "tk-" + panelID
		panel := tabs.Panels()[0]
		panel.Tickets().SetTickets(chattickets.Set{Roots: []chattickets.Ticket{
			{ID: ticketID, Kind: "tasks", Title: "Composer focus ring", State: "open", Category: chattickets.CategoryOpen},
		}})
		rows := linkRows(panel)
		if len(rows) == 0 {
			t.Fatalf("%s: strip has no rows", panelID)
		}
		tree, _ := core.FindByID(panel.Tickets(), panel.Tickets().ID()+".list").(*inputs.Tree)
		if tree == nil {
			t.Fatalf("%s: strip tree not found", panelID)
		}
		// Column 1 is the title link; its RowAction opens the ticket.
		tree.FireRowAction(1, rows[0])

		if got := s.shell.Active(); got != want {
			t.Errorf("%s: active page = %d, want the Tickets page %d", panelID, got, want)
		}
		if tp.currentID != ticketID {
			t.Errorf("%s: Tickets page shows %q, want %s", panelID, tp.currentID, ticketID)
		}
	}
}

// linkRows is the strip's top-level rows, read through its tree.
func linkRows(p *cards.TicketChatPanel) []*inputs.TreeNode {
	tree, _ := core.FindByID(p.Tickets(), p.Tickets().ID()+".list").(*inputs.Tree)
	if tree == nil || tree.Root() == nil {
		return nil
	}
	return tree.Root().Children
}
