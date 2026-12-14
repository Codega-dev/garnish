package pages

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/nav"
)

// routedShell builds a main page and seeds its Tickets page's queue with
// rows, so a route lands on a listed ticket without a kind fetch.
func routedShell(t *testing.T, ids ...string) (*MainPage, *Tickets, int) {
	t.Helper()
	// Keep the route offline, as the Tickets page's own routing tests do:
	// opening a ticket only presets the thread's ticket id.
	prevAuto := ticketChatAutoConnect
	ticketChatAutoConnect = false
	t.Cleanup(func() { ticketChatAutoConnect = prevAuto })
	s := newTestShell(t)
	tp, _ := core.FindByID(s, "tickets").(*Tickets)
	if tp == nil {
		t.Fatal("no Tickets page in the shell")
	}
	want := ShellPageIndex(s.shell, func(w core.Widget) bool { return core.FindByID(w, "tickets") == core.Widget(tp) })
	if want < 0 {
		t.Fatal("no rail page holds the Tickets page")
	}
	tree, _ := core.FindByID(tp, "Tree1").(*inputs.Tree)
	tree.SetSource(nil)
	root := &inputs.TreeNode{Expanded: true}
	for _, id := range ids {
		root.Children = append(root.Children, &inputs.TreeNode{Label: id,
			Record: map[string]any{"id": id, "kind": "bugs", "title": id}})
	}
	tree.SetRoot(root)
	s.shell.Select((want + 1) % s.shell.PageCount())
	if s.shell.Active() == want {
		t.Fatal("Tickets page already active; the test cannot tell a raise apart")
	}
	return s, tp, want
}

// #/tickets/<id> — the link a kb page carries — raises the rail page
// holding the Tickets page and opens that ticket.
func TestTicketsRouteOpensTicket(t *testing.T) {
	s, tp, want := routedShell(t, "t-1")
	if err := nav.Go("#/tickets/t-1"); err != nil {
		t.Fatalf("nav.Go: %v", err)
	}
	if got := s.shell.Active(); got != want {
		t.Errorf("active page = %d, want the Tickets page %d", got, want)
	}
	if tp.currentID != "t-1" {
		t.Errorf("Tickets page shows %q, want t-1", tp.currentID)
	}
}

// A notification's #/tickets/<id>/comments/<cid> opens the ticket and
// targets that comment in the thread.
func TestTicketsRouteOpensComment(t *testing.T) {
	s, page, want := routedShell(t, "b-1")
	disc := page.ticketChat.Discussion()
	disc.SetSource(inputs.NewSampleCommentSource(time.Now()))

	if err := nav.Go("#/tickets/b-1/comments/c2"); err != nil {
		t.Fatalf("nav.Go: %v", err)
	}
	if got := s.shell.Active(); got != want {
		t.Errorf("active page = %d, want the Tickets page %d", got, want)
	}
	if page.currentID != "b-1" || page.ticketChat.TicketID() != "b-1" {
		t.Errorf("opened %q / thread %q, want b-1", page.currentID, page.ticketChat.TicketID())
	}
	target := core.FindByID(disc, "ticket-discussion.discussion.c2.comment-row").(*inputs.Container)
	other := core.FindByID(disc, "ticket-discussion.discussion.c3.comment-row").(*inputs.Container)
	if target.BorderWidth.Literal != 2 || other.BorderWidth.Literal == 2 {
		t.Errorf("border widths target=%v other=%v, want only the linked comment highlighted", target.BorderWidth, other.BorderWidth)
	}
}

// Any other shape under #/tickets is an error naming the URL and opens
// nothing: the active rail page stays where it was.
func TestTicketsRouteRejectsOtherShapes(t *testing.T) {
	s, tp, _ := routedShell(t, "t-1")
	before := s.shell.Active()
	for _, url := range []string{"#/tickets", "#/tickets/t-1/notes/c-9", "#/tickets//comments/c-9"} {
		if err := nav.Go(url); err == nil {
			t.Errorf("nav.Go(%q) = nil, want an error", url)
		}
		if got := s.shell.Active(); got != before {
			t.Errorf("nav.Go(%q) moved the active page %d -> %d", url, before, got)
		}
		if tp.currentID != "" {
			t.Errorf("nav.Go(%q) opened ticket %q", url, tp.currentID)
		}
	}
}

// Selecting a ticket the queue does not list fetches its kind by id and
// routes to that kind's view — the detail (state line, runs, comments)
// shows through the view's own fetch — without adding a row to the queue.
func TestTickets_SelectMissingTicketFetchesKindAndShowsView(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.Query, "ticketsByID") {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"ticketsByID": map[string]any{"id": "t-9", "kind": "labels"},
			}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{}})
	}))
	t.Cleanup(srv.Close)
	seedTestSettings(t, appsettings.Settings{ServerURL: srv.URL + "/query", APIKey: "test-token"})

	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "b", Record: map[string]any{"id": "b-1", "kind": "bugs", "title": "B1"}},
	}})

	page.selectTicket("t-9")
	deadline := time.Now().Add(10 * time.Second)
	for {
		page.Update()
		if page.viewKind == "labels" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("viewKind = %q, want labels after the kind fetch", page.viewKind)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, ok := page.currentView().(*cards.LabelTicketPanel); !ok {
		t.Errorf("current view = %T, want the labels view for t-9", page.currentView())
	}
	if page.listRowOf("t-9") != nil {
		t.Error("t-9 landed in the queue; the fetch must not add a row")
	}
}
