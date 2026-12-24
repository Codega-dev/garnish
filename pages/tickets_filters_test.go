package pages

import (
	"example.com/garnish/internal/testwait"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/core"
)

// The queue is human-only by construction: no toolbar Switch gates it, so no
// dead toggles may linger on the page.
func TestTickets_NoFilterToggles(t *testing.T) {
	page := newTicketsForLayout(t)
	for _, id := range []string{"hide-done", "hide-waiting"} {
		if w := core.FindByID(page, id); w != nil {
			t.Errorf("tickets page still hosts %q (%T), want no filter toggles", id, w)
		}
	}
}

// The dataset carries one derived inclusion on the state FK: the
// open-category states, always on, dropped while empty.
func TestTickets_DatasetIncludesHumanStates(t *testing.T) {
	ref, ok := TicketsTree1Dataset.Filter["stateId"]
	if !ok {
		t.Fatal("TicketsTree1Dataset has no stateId clause")
	}
	if ref.Kind != models.RefKindDerived {
		t.Fatalf("stateId kind = %v, want RefKindDerived", ref.Kind)
	}
	if ref.Op != models.OpIn {
		t.Errorf("stateId op = %v, want _in", ref.Op)
	}
	if ref.OnEmpty != models.EmptyDropClause {
		t.Errorf("stateId OnEmpty = %v, want DropClause", ref.OnEmpty)
	}
	want := []models.StatePredicate{
		{Field: "category", Value: "open"},
	}
	if !reflect.DeepEqual(ref.Derived, want) {
		t.Errorf("stateId predicates = %+v, want %+v", ref.Derived, want)
	}
}

// The queue reads the Tickets anchor across kinds: narrowing to bugs is the
// Type column's filter, not the query. Only anchor columns are selectable on
// it — typed columns (severity, component, …) live on per-kind views and the
// engine rejects them on the anchor — so the dataset carries exactly the
// common columns plus kind.
func TestTickets_DatasetQueriesTicketsAnchor(t *testing.T) {
	op, ok := TicketsTree1Dataset.Op.(ops.TableQuery)
	if !ok {
		t.Fatalf("TicketsTree1Dataset.Op = %T, want ops.TableQuery", TicketsTree1Dataset.Op)
	}
	if op.Field != "tickets" {
		t.Errorf("dataset query = %q, want tickets (the cross-kind anchor)", op.Field)
	}
	want := []string{"kind", "title", "assignee.name", "ownerUser.name", "state.name", "createdAt"}
	if got := TicketsTree1Dataset.Fields(); !reflect.DeepEqual(got, want) {
		t.Errorf("dataset fields = %v, want %v (anchor columns plus kind)", got, want)
	}
}

// stateTestServer serves one workflowStates payload behind the doGraphQL
// envelope, so stateInclusionRead runs against fixed ids: one human state
// amid done, plugin-turn, and initial states (the Tests kind's tracked
// state among them).
func stateTestServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"data":{"workflowStates":[
			{"id":"s-done","category":"done","kind":"terminal"},
			{"id":"s-review","category":"in_progress","kind":"plugin"},
			{"id":"s-tracked","category":"open","kind":"initial"},
			{"id":"s-open","category":"open","kind":"human"}]}}`))
	}))
}

func waitLoaded(t *testing.T, states *gqlsource.WorkflowStateIDs) {
	t.Helper()
	states.Matching("category", "open") // kick the fetch
	testwait.Until(t, 5*time.Second, "the workflow states to load", states.Drain)
}

// TestStateInclusionRead resolves to the open-category states only, and
// reads nil while the union is empty — ids not yet resolved, or no open
// state. Initial states count: triage is human work, so the Tests kind's
// tracked state lists alongside the open human one.
func TestStateInclusionRead(t *testing.T) {
	srv := stateTestServer()
	defer srv.Close()
	states := gqlsource.NewWorkflowStateIDs(srv.URL, "", "bugs", nil)

	// Ids unresolved: no constraint, not a guess.
	if got := stateInclusionRead(states); got != nil {
		t.Fatalf("before load = %v, want nil", got)
	}
	waitLoaded(t, states)

	got, _ := stateInclusionRead(states).([]string)
	if !reflect.DeepEqual(got, []string{"s-tracked", "s-open"}) {
		t.Fatalf("after load = %v, want [s-tracked s-open] (plugin-turn and done states excluded)", got)
	}
}
