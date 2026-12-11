package pages

import (
	"testing"

	"example.com/garnish/cards"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// countRunsPanels walks the page's widget tree and counts the widgets with
// id "ticket-runs".
func countRunsPanels(page core.Widget) int {
	n := 0
	if page.ID() == "ticket-runs" {
		n++
	}
	for _, c := range page.Children() {
		n += countRunsPanels(c)
	}
	return n
}

// TestTicketsDeclaresRunsPanel: the detail body's Build declares the runs
// panel as its first child, wireDetail finds it by id, and selection
// changes never add or remove a second one.
func TestTicketsDeclaresRunsPanel(t *testing.T) {
	page := newTicketsForLayout(t)

	body, _ := core.FindByID(page, "ticket-detail-body").(*inputs.Container)
	if body == nil {
		t.Fatal("no ticket-detail-body on the page")
	}
	kids := body.Children()
	if len(kids) == 0 {
		t.Fatal("ticket-detail-body has no children")
	}
	panel, _ := kids[0].(*cards.TicketRunsPanel)
	if panel == nil {
		t.Fatalf("first child of ticket-detail-body is %T, want *cards.TicketRunsPanel", kids[0])
	}
	if panel.ID() != "ticket-runs" {
		t.Errorf("panel id = %q, want %q", panel.ID(), "ticket-runs")
	}
	if page.runs != panel {
		t.Error("page.runs is not the panel declared in the body")
	}
	if n := countRunsPanels(page); n != 1 {
		t.Errorf("widgets with id ticket-runs: %d, want 1", n)
	}

	page.selectTicket("t1")
	if n := countRunsPanels(page); n != 1 {
		t.Errorf("after selecting a ticket, widgets with id ticket-runs: %d, want 1", n)
	}
	page.selectTicket("")
	if n := countRunsPanels(page); n != 1 {
		t.Errorf("after clearing the selection, widgets with id ticket-runs: %d, want 1", n)
	}
	if page.runs != panel {
		t.Error("page.runs changed across selection changes")
	}
}
