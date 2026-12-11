package gqlsource

import (
	"net/http"
	"testing"
	"time"
)

// statesJSON lists two kinds' states, deliberately out of kind order, with
// every reporting column plus the owning kind.
const statesJSON = `{"data":{"workflowStates":[
	{"id":"s-todo","category":"open","stateType":"todo","turn":"human","name":"Open","ticketKind":"tasks"},
	{"id":"s-doing","category":"in_progress","stateType":"in_progress","turn":"computer","name":"Doing","ticketKind":"bugs"},
	{"id":"s-done-b","category":"done","stateType":"done","turn":"human","name":"done","ticketKind":"bugs"},
	{"id":"s-done-t","category":"done","stateType":"done","turn":"human","name":"done","ticketKind":"tasks"},
	{"id":"s-drop","category":"dropped","stateType":"done","turn":"human","name":"withdrawn","ticketKind":"bugs"}
]}}`

// statesFixture serves statesJSON and returns a lookup that has been
// kicked (through States) and drained.
func statesFixture(t *testing.T) *WorkflowStateIDs {
	t.Helper()
	srv := gqlServer(t, func(_ *http.Request, _ gqlRequest) (string, int) {
		return statesJSON, 200
	})
	w := NewWorkflowStateIDs(srv.URL, "", "bugs", srv.Client())
	if got := w.States(); got != nil {
		t.Fatalf("States before load = %v, want nil while loading", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !w.Drain() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !w.loaded {
		t.Fatal("fetch did not complete")
	}
	return w
}

// TestWorkflowStateIDs_States returns the rows with kind, category, state
// type and turn, in a stable kind-then-server order.
func TestWorkflowStateIDs_States(t *testing.T) {
	got := statesFixture(t).States()
	if len(got) != 5 {
		t.Fatalf("States = %+v, want 5 rows", got)
	}
	// Stable order: kind, then the order the server returns.
	wantOrder := []string{"s-doing", "s-done-b", "s-drop", "s-todo", "s-done-t"}
	for i, id := range wantOrder {
		if got[i].ID != id {
			t.Errorf("States[%d] = %+v, want id %s (kind-then-server order)", i, got[i], id)
		}
	}
	byID := map[string]WorkflowState{}
	for _, st := range got {
		byID[st.ID] = st
	}
	doing := byID["s-doing"]
	if doing.Name != "Doing" || doing.TicketKind != "bugs" || doing.Category != "in_progress" || doing.StateType != "in_progress" || doing.Turn != "computer" {
		t.Errorf("Doing = %+v, want every column", doing)
	}
	drop := byID["s-drop"]
	if drop.Name != "withdrawn" || drop.TicketKind != "bugs" || drop.Category != "dropped" {
		t.Errorf("withdrawn = %+v, want name, kind and dropped category", drop)
	}
}

// TestWorkflowStateIDs_MatchingUnchanged: States selects ticketKind too,
// and Matching still resolves as before.
func TestWorkflowStateIDs_MatchingUnchanged(t *testing.T) {
	w := statesFixture(t)
	if got := w.Matching("category", "done"); len(got) != 2 {
		t.Errorf("category=done = %v, want the two done ids", got)
	}
	if got := w.Matching("name", "done"); len(got) != 2 {
		t.Errorf("name=done = %v, want the shared done name twice", got)
	}
	if got := w.Matching("turn", "computer"); len(got) != 1 || got[0] != "s-doing" {
		t.Errorf("turn=computer = %v, want [s-doing]", got)
	}
}
