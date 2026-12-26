package pages

import (
	"encoding/json"
	"example.com/garnish/internal/testwait"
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
// only a human's move. One request may ask for several states; each row
// names the state it leaves.
func transitionsByState(t *testing.T) *httptest.Server {
	t.Helper()
	edges := map[string]string{
		"s-open": `[{"fromStateId":"s-open","toStateId":"s-processing","name":"Claim","roles":["kind:plugin"],
			 "guard":"v2:{\"op\":\"eq\",\"ref\":\"links.blocked_by_open\",\"val\":\"0\",\"msg\":\"no unfinished ticket blocks it\"}",
			 "toState":{"name":"processing","description":"being worked"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}}]`,
		"s-verify": `[{"fromStateId":"s-verify","toStateId":"s-done","name":"Verify","roles":["kind:human"],"guard":"",
			 "toState":{"name":"verified","description":"checked by a person"},
			 "fromState":{"name":"needs_verification","description":"A person checks the result"}}]`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Variables struct {
				S []string `json:"s"`
			} `json:"variables"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		rows := []json.RawMessage{}
		for _, id := range req.Variables.S {
			var out []json.RawMessage
			if e, ok := edges[id]; ok {
				_ = json.Unmarshal([]byte(e), &out)
			}
			rows = append(rows, out...)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"workflowTransitions": rows}})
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
// landed, as the tree's update pump does each frame. The state is the
// header picker's trigger (the state's name) and the description the
// label under the inputs.
func settleWaiting(t *testing.T, page *Tickets, want func(state, waiting string) bool) (string, string) {
	t.Helper()
	var st, wt string
	testwait.UntilDo(t, 5*time.Second, "the header to settle", func() {
		page.refreshDetailHeader()
		if c := headerCombo(t, page, "ticket-detail-state"); c.RenderValue != nil {
			st = c.RenderValue(nil)
		}
		wt, _ = detailLabel(t, page, "ticket-detail-waiting")
	}, func() bool { return want(st, wt) })
	return st, wt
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
	if state != "Open" {
		t.Errorf("state trigger = %q, want the state's name Open", state)
	}
	if desc, _ := detailLabel(t, page, "ticket-detail-description"); desc != "Waiting to be claimed" {
		t.Errorf("state description = %q, want \"Waiting to be claimed\"", desc)
	}
	if !strings.Contains(waiting, "Nothing for you to do: this moves on by itself.") {
		t.Errorf("waiting line = %q, want the no-person-move line", waiting)
	}
	if !strings.Contains(waiting, "Waits until: no unfinished ticket blocks it") {
		t.Errorf("waiting line = %q, want the guard's condition as the second line", waiting)
	}
	if strings.Contains(waiting, "Claim") || strings.Contains(waiting, "plugin") {
		t.Errorf("waiting line = %q, must not print the transition's verb or actor", waiting)
	}
	if _, vis := detailLabel(t, page, "ticket-detail-waiting"); !vis {
		t.Error("waiting line is hidden although the state has a non-human move")
	}
}

// TestWaitingText covers the waiting line's three shapes: a state a person
// can move gives no line; a state no person can move says the ticket moves
// on by itself, with a "Waits until: " line when exactly one automatic move
// has conditions. No shape prints a transition's verb.
func TestWaitingText(t *testing.T) {
	const byItself = "Nothing for you to do: this moves on by itself."
	guarded := gqlsource.WaitingMove{
		Verb: "Claim", Actor: "plugin",
		Conditions: []string{"no unfinished ticket blocks it", "the queue is clear"},
	}

	if got := waitingText(1, nil); got != "" {
		t.Errorf("person-drivable state = %q, want no waiting line", got)
	}
	if got := waitingText(1, []gqlsource.WaitingMove{guarded}); got != "" {
		t.Errorf("person-drivable state with an automatic move = %q, want no waiting line", got)
	}
	if got := waitingText(0, nil); got != byItself {
		t.Errorf("no person move, no automatic move = %q, want %q", got, byItself)
	}
	if got := waitingText(0, []gqlsource.WaitingMove{{Verb: "Claim", Actor: "plugin"}}); got != byItself {
		t.Errorf("automatic move without conditions = %q, want %q", got, byItself)
	}
	if got := waitingText(0, []gqlsource.WaitingMove{guarded, guarded}); got != byItself {
		t.Errorf("two automatic moves = %q, want only the first line", got)
	}
	want := byItself + "\nWaits until: no unfinished ticket blocks it; the queue is clear"
	if got := waitingText(0, []gqlsource.WaitingMove{guarded}); got != want {
		t.Errorf("guarded automatic move = %q, want %q", got, want)
	}
	for _, moves := range [][]gqlsource.WaitingMove{nil, {guarded}, {guarded, guarded}} {
		if got := waitingText(0, moves); strings.Contains(got, "Claim") {
			t.Errorf("waiting line = %q, must not print the transition's verb", got)
		}
	}
}

func TestTicketsDetail_NeedsVerificationShowsNoWaitingLine(t *testing.T) {
	page := ticketsWithRows(t)
	page.selectTicket("t-verify")

	settleWaiting(t, page, func(s, _ string) bool {
		d, _ := detailLabel(t, page, "ticket-detail-description")
		return s == "Needs Verification" && d == "A person checks the result"
	})
	if desc, _ := detailLabel(t, page, "ticket-detail-description"); desc != "A person checks the result" {
		t.Errorf("state description = %q, want \"A person checks the result\"", desc)
	}
	waiting, vis := detailLabel(t, page, "ticket-detail-waiting")
	if waiting != "" || vis {
		t.Errorf("waiting line = %q (visible=%v), want none: only a person moves this ticket", waiting, vis)
	}
}
