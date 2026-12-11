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
)

func TestParseTicketCommentLink(t *testing.T) {
	for url, want := range map[string][3]string{
		"#/tickets/t-1/comments/c-9": {"t-1", "c-9", "ok"},
		"/tickets/t-1/comments/c-9":  {"t-1", "c-9", "ok"},
		"#/tickets/t-1":              {"", "", ""},
		"#/tickets/t-1/notes/c-9":    {"", "", ""},
		"#/page-files/x/comments/y":  {"", "", ""},
		"#/tickets//comments/c-9":    {"", "", ""},
	} {
		tid, cid, ok := ParseTicketCommentLink(url)
		if tid != want[0] || cid != want[1] || ok != (want[2] == "ok") {
			t.Errorf("ParseTicketCommentLink(%q) = %q, %q, %v", url, tid, cid, ok)
		}
	}
}

// A notification's #/tickets/<id>/comments/<cid> opens the ticket and
// targets that comment in the thread.
func TestTickets_CommentDeepLinkOpensTicketAndTargetsComment(t *testing.T) {
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "b", Record: map[string]any{"id": "b-1", "kind": "bugs", "title": "B1"}},
	}})
	disc := page.ticketChat.Discussion()
	disc.SetSource(inputs.NewSampleCommentSource(time.Now()))

	ticketID, commentID, ok := ParseTicketCommentLink("#/tickets/b-1/comments/c2")
	if !ok {
		t.Fatal("link did not parse")
	}
	page.openTicketComment(ticketID, commentID)

	if page.currentID != "b-1" || page.ticketChat.TicketID() != "b-1" {
		t.Errorf("opened %q / thread %q, want b-1", page.currentID, page.ticketChat.TicketID())
	}
	target := core.FindByID(disc, "ticket-discussion.discussion.c2.comment-row").(*inputs.Container)
	other := core.FindByID(disc, "ticket-discussion.discussion.c3.comment-row").(*inputs.Container)
	if target.BorderWidth.Literal != 2 || other.BorderWidth.Literal == 2 {
		t.Errorf("border widths target=%v other=%v, want only the linked comment highlighted", target.BorderWidth, other.BorderWidth)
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
