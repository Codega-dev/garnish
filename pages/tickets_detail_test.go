package pages

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// transitionsByState answers workflowTransitions per source state: an open
// ticket waits on the plugin's guarded Claim; a needs_verification ticket has
// only a human's move.
func transitionsByState(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Variables map[string]any `json:"variables"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Variables["s"] {
		case "s-open":
			_, _ = w.Write([]byte(`{"data":{"workflowTransitions":[
				{"toStateId":"s-processing","name":"Claim","roles":["kind:plugin"],
				 "guard":"v2:{\"op\":\"eq\",\"ref\":\"links.blocked_by_open\",\"val\":\"0\",\"msg\":\"no unfinished ticket blocks it\"}",
				 "toState":{"name":"processing","description":"being worked"},
				 "fromState":{"name":"open","description":"Waiting to be claimed"}}]}}`))
		case "s-verify":
			_, _ = w.Write([]byte(`{"data":{"workflowTransitions":[
				{"toStateId":"s-done","name":"Verify","roles":["kind:human"],"guard":"",
				 "toState":{"name":"verified","description":"checked by a person"},
				 "fromState":{"name":"needs_verification","description":"A person checks the result"}}]}}`))
		default:
			_, _ = w.Write([]byte(`{"data":{"workflowTransitions":[]}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func ticketsWithRows(t *testing.T) *Tickets {
	t.Helper()
	page := newTicketsForLayout(t)
	srv := transitionsByState(t)
	page.ticketTransitions = gqlsource.NewTransitionOptions(srv.URL, "", srv.Client())
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	tree.SetSource(nil)
	tree.SetRoot(&inputs.TreeNode{Expanded: true, Children: []*inputs.TreeNode{
		{Label: "task", Record: map[string]any{
			"id": "t-open", "kind": "tasks", "title": "Add the detail column",
			"stateId": "s-open", "state": map[string]any{"name": "open"}}},
		{Label: "verify", Record: map[string]any{
			"id": "t-verify", "kind": "tasks", "title": "Check the column",
			"stateId": "s-verify", "state": map[string]any{"name": "needs_verification"}}},
	}})
	return page
}

func detailLabel(t *testing.T, page *Tickets, id string) (string, bool) {
	t.Helper()
	l, _ := core.FindByID(page, id).(*inputs.Label)
	if l == nil {
		t.Fatalf("no label %q on the page", id)
	}
	return l.Text, l.IsVisible()
}

// settleWaiting re-runs the header refresh until the transitions fetch has
// landed, as the tree's update pump does each frame.
func settleWaiting(t *testing.T, page *Tickets, want func(state, waiting string) bool) (string, string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		page.refreshDetailHeader()
		st, _ := detailLabel(t, page, "ticket-detail-state")
		wt, _ := detailLabel(t, page, "ticket-detail-waiting")
		if want(st, wt) {
			return st, wt
		}
		if time.Now().After(deadline) {
			t.Fatalf("header never settled: state=%q waiting=%q", st, wt)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTicketsDetail_EmptyHintBeforeSelection(t *testing.T) {
	page := newTicketsForLayout(t)
	visible := func(id string) bool {
		w := core.FindByID(page, id)
		if w == nil {
			t.Fatalf("no widget %q", id)
		}
		return w.Base().IsVisible()
	}
	if !visible("ticket-detail-empty") {
		t.Error("the empty hint is hidden before any ticket is selected")
	}
	for _, id := range []string{"ticket-detail-header", "ticket-detail-body", "ticket-thread"} {
		if visible(id) {
			t.Errorf("%s is visible before any ticket is selected", id)
		}
	}
	page.selectTicket("t-1")
	if visible("ticket-detail-empty") {
		t.Error("selecting a ticket left the empty hint showing")
	}
	for _, id := range []string{"ticket-detail-header", "ticket-detail-body", "ticket-thread"} {
		if !visible(id) {
			t.Errorf("selecting a ticket did not show %s", id)
		}
	}
	page.selectTicket("")
	if !visible("ticket-detail-empty") {
		t.Error("clearing the selection did not bring the hint back")
	}
	for _, id := range []string{"ticket-detail-header", "ticket-detail-body", "ticket-thread"} {
		if visible(id) {
			t.Errorf("clearing the selection left %s showing", id)
		}
	}
}

func TestTicketsDetail_OpenTaskShowsStateAndWhatItWaitsFor(t *testing.T) {
	page := ticketsWithRows(t)
	page.selectTicket("t-open")

	state, waiting := settleWaiting(t, page, func(_, w string) bool { return w != "" })
	if !strings.HasPrefix(state, "State: Open") || !strings.Contains(state, "Waiting to be claimed") {
		t.Errorf("state line = %q, want \"State: Open · Waiting to be claimed\"", state)
	}
	if !strings.Contains(waiting, "Claim") || !strings.Contains(waiting, "plugin") {
		t.Errorf("waiting line = %q, want it to name the plugin's Claim", waiting)
	}
	if !strings.Contains(waiting, "when no unfinished ticket blocks it") {
		t.Errorf("waiting line = %q, want the guard's condition under it", waiting)
	}
	if _, vis := detailLabel(t, page, "ticket-detail-waiting"); !vis {
		t.Error("waiting line is hidden although the state has a non-human move")
	}
}

func TestTicketsDetail_NeedsVerificationShowsNoWaitingLine(t *testing.T) {
	page := ticketsWithRows(t)
	page.selectTicket("t-verify")

	settleWaiting(t, page, func(s, _ string) bool { return strings.Contains(s, "A person checks the result") })
	waiting, vis := detailLabel(t, page, "ticket-detail-waiting")
	if waiting != "" || vis {
		t.Errorf("waiting line = %q (visible=%v), want none: only a person moves this ticket", waiting, vis)
	}
}
