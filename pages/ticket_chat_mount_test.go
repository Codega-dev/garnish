package pages

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"

	"example.com/garnish/cards"
)

var threadRootRE = regexp.MustCompile(`^\s*(?:query\s*)?\{\s*(\w+)`)

// threadTestServer answers the list queries a thread Connect makes from
// canned rows keyed by root field; anything else is empty.
func threadTestServer(t *testing.T, rows map[string][]map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		root := ""
		if strings.Contains(req.Query, "viewer") {
			// The thread's source resolves "me" (the Mine comparison) with
			// the one `{ viewer { id } }` lookup: answer it, or the read
			// fails instead of guessing a user off the list.
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"viewer":{"id":"u-1"}}}`))
			return
		}
		if m := threadRootRE.FindStringSubmatch(req.Query); m != nil {
			root = m[1]
		}
		out := rows[root]
		if out == nil {
			out = []map[string]any{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{root: out}})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// The detail column hosts one Discussion for every ticket kind, outside the
// kind-panel swap, and no chat panel. Selection repoints it per ticket
// without connecting in tests.
func TestTicketThread_DiscussionMountedAndRepointedPerTicket(t *testing.T) {
	page := newTicketsForLayout(t)
	thread, ok := core.FindByID(page, "ticket-discussion").(*cards.TicketDiscussion)
	if !ok || thread == nil {
		t.Fatal("tickets detail has no ticket-discussion card")
	}
	if page.ticketChat != thread {
		t.Fatal("page drives a different thread than the mounted one")
	}
	if thread.Discussion() == nil {
		t.Fatal("the card hosts no inputs.Discussion")
	}
	if got := parentID(thread); got != "ticket-thread" {
		t.Errorf("card's parent is %q, want ticket-thread", got)
	}
	if core.FindByID(page, "ticket-chat") != nil {
		t.Error("a ticket-chat is still mounted on the Tickets page")
	}
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if _, bad := w.(*cards.TicketChatPanel); bad {
			t.Errorf("TicketChatPanel %q is mounted on the Tickets page", w.ID())
		}
		for _, k := range w.Children() {
			walk(k)
		}
	}
	walk(page)

	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "b", Record: map[string]any{"id": "b-1", "kind": "bugs", "title": "B1"}},
		{Label: "t", Record: map[string]any{"id": "t-1", "kind": "templatetickets", "title": "T1"}},
	}})

	page.selectTicket("b-1")
	if got := thread.TicketID(); got != "b-1" {
		t.Errorf("bug selection points the thread at %q, want b-1", got)
	}
	page.selectTicket("t-1")
	if got := thread.TicketID(); got != "t-1" {
		t.Errorf("other-kind selection points the thread at %q, want t-1", got)
	}
	page.selectTicket("")
	if got := thread.TicketID(); got != "" {
		t.Errorf("cleared selection leaves the thread at %q, want unbound", got)
	}
}

// With autoconnect on and the endpoint pointed at a fake server, selection
// connects the thread: the source is bound to the selected ticket.
func TestTicketThread_ConnectsOnSelection(t *testing.T) {
	page := newTicketsForLayout(t)
	prevAuto := ticketChatAutoConnect
	ticketChatAutoConnect = true
	t.Cleanup(func() { ticketChatAutoConnect = prevAuto })

	thread := page.ticketChat
	srv := threadTestServer(t, map[string][]map[string]any{
		"ticketComments": {{"id": "c-1", "body": "first", "audience": "group", "authorId": "u-1", "createdAt": "2026-11-01T10:00:00Z", "updatedAt": "2026-11-01T10:00:00Z"}},
		"users":          {{"id": "u-1", "name": "Pat Doe", "kind": "human"}},
	})
	thread.SetEndpointURL(srv.URL)
	defer thread.Close()

	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "b", Record: map[string]any{"id": "t-1", "kind": "bugs", "title": "Crash"}},
	}})
	page.selectTicket("t-1")
	if src := thread.Source(); src == nil || src.TicketID() != "t-1" {
		t.Fatalf("source = %v, want bound to t-1", src)
	}
	row := core.FindByID(thread.Discussion(), "ticket-discussion.discussion.c-1.comment-row")
	for i := 0; i < 500 && row == nil; i++ {
		page.drain()
		time.Sleep(10 * time.Millisecond)
		row = core.FindByID(thread.Discussion(), "ticket-discussion.discussion.c-1.comment-row")
	}
	if row == nil {
		t.Fatal("the thread never showed comment c-1")
	}
}
