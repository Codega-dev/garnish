//go:build shots

package pages

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// shotTransitions serves the open state's guarded plugin Claim and a human
// Withdraw, which is what an open Task waits on in the live workflow.
func shotTransitions() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"workflowTransitions":[
			{"toStateId":"s-processing","name":"Claim","roles":["kind:plugin"],
			 "guard":"v2:{\"op\":\"and\",\"args\":[{\"op\":\"eq\",\"ref\":\"links.blocked_by_open\",\"val\":\"0\",\"msg\":\"no unfinished ticket blocks it\"},{\"op\":\"eq\",\"ref\":\"ticket.repo_free\",\"val\":\"true\",\"msg\":\"the repo has no other plan running\"}]}",
			 "toState":{"name":"processing","description":"being worked"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}},
			{"toStateId":"s-withdrawn","name":"Withdraw","roles":["kind:human"],"guard":"",
			 "toState":{"name":"withdrawn","description":"dropped"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}}]}}`))
	}))
}

// TicketsDetailShot is the Tickets page with static rows and one open Task
// selected: the detail column beside the list with its state line, waiting
// line, Runs table above the body, and Comments heading the thread. It goes
// through the page's own selection and the panel's own setters; only the
// network is replaced by local servers.
func TicketsDetailShot() core.Widget {
	TicketViewSource = nil
	ticketChatAutoConnect = false
	page := NewTickets()

	srv := shotTransitions()
	page.ticketTransitions = gqlsource.NewTransitionOptions(srv.URL, "", srv.Client())

	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	tree.SetSource(nil)
	// Columns: Type (headerless kind icon, from Label), Name, Assignee,
	// Owner, State, Created At.
	row := func(id, kind, title, state, stateName, desc string) *inputs.TreeNode {
		return &inputs.TreeNode{Label: kind,
			Texts: []string{kind, title, "", "Rick", state, "2026-10-27"},
			Record: map[string]any{"id": id, "kind": kind, "title": title, "description": desc,
				"stateId": "s-" + stateName, "state": map[string]any{"name": stateName}}}
	}
	open := row("t-open", "tasks", "Add the detail column to the tickets page", "Open", "open",
		"The detail column sits beside the list and shows the ticket's state, what it waits for, its plan runs and its comments.\n\n"+
			"Plan\n1. Split the page into a list and a column.\n2. Show the state and the waiting line in a header.\n3. Mount the Runs table above the body.")
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		row("t-1", "requirements", "Filter suggests only tickets the table can show", "Needs Verification", "needs_verification", ""),
		open,
		row("t-3", "bugs", "Chat links open in the browser", "Done", "done", ""),
	}})
	tree.Select(open)
	page.selectTicket("t-open")
	cards.StageTicketRunsShot(page.runs, "t-open")
	// The thread shows the Discussion over the design's sample rows; the
	// card stays offline (autoconnect is off).
	page.ticketChat.Discussion().SetSource(inputs.NewSampleCommentSource(time.Now()))

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		page.refreshDetailHeader()
		if l, _ := core.FindByID(page, "ticket-detail-state").(*inputs.Label); l != nil && strings.Contains(l.Text, "Waiting to be claimed") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return page
}
