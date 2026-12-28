package pages

import (
	"testing"

	"example.com/garnish/cards"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestTicketsKindViewHost(t *testing.T) {
	page := newTicketsForLayout(t)

	kv, _ := core.FindByID(page, "ticket-kind-view").(*inputs.Container)
	if kv == nil {
		t.Fatal("no ticket-kind-view on the page")
	}
	kids := kv.Children()
	if len(kids) != 1 {
		t.Fatalf("ticket-kind-view has %d children, want 1", len(kids))
	}
	if _, ok := kids[0].(*cards.TicketDetails); !ok {
		t.Fatalf("first child = %T, want *cards.TicketDetails", kids[0])
	}

	thread, _ := core.FindByID(page, "ticket-thread").(*inputs.Container)
	if thread == nil {
		t.Fatal("no ticket-thread on the page")
	}
	threadKids := thread.Children()
	if len(threadKids) < 2 {
		t.Fatalf("ticket-thread has %d children, want at least 2", len(threadKids))
	}
	if threadKids[1].ID() != "ticket-activity-tabs" {
		t.Fatalf("second child of ticket-thread = %q, want ticket-activity-tabs", threadKids[1].ID())
	}
	if page.ticketChat == nil || core.FindByID(thread, "ticket-discussion") != page.ticketChat {
		t.Fatal("ticket-discussion is not page.ticketChat")
	}

	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "a1", Record: map[string]any{"id": "a-1", "kind": "designs", "title": "A1"}},
		{Label: "a2", Record: map[string]any{"id": "a-2", "kind": "designs", "title": "A2"}},
		{Label: "b1", Record: map[string]any{"id": "b-1", "kind": "bugs", "title": "B1"}},
	}})

	page.selectTicket("a-1")
	first := page.view
	page.selectTicket("a-2")
	if page.view != first {
		t.Fatal("second selection of kind A did not reuse the view")
	}
	page.selectTicket("b-1")
	if len(kv.Children()) != 1 {
		t.Fatalf("ticket-kind-view has %d children after switching kinds, want 1", len(kv.Children()))
	}
	if firstView, _ := first.(core.Widget); firstView != nil && firstView.Base().Parent() != nil {
		t.Fatal("kind A view still has a parent after switching kinds")
	}

	page.selectTicket("")
	if len(kv.Children()) > 1 {
		t.Fatalf("ticket-kind-view has %d children after clear, want at most 1", len(kv.Children()))
	}
}
