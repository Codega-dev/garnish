package gqlsource

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// transitionsJSON is one workflowTransitions response: the moves out of a
// state, each carrying the state it leads to.
const transitionsJSON = `{"data":{"workflowTransitions":[
	{"toStateId":"s-confirmed","name":"Confirm","roles":["kind:human"],
	 "toState":{"name":"confirmed","description":"A human accepted it as a real bug; queued for the AI to draft a fix"}},
	{"toStateId":"s-dismissed","name":"Dismiss","roles":["kind:human"],
	 "toState":{"name":"dismissed","description":"A human closed it — not a bug, or won't fix"}},
	{"toStateId":"s-auto","name":"Finding resolved","roles":["kind:plugin"],
	 "toState":{"name":"auto_resolved","description":"The reconciler closed it"}}
]}}`

// A state picker answers "what can I do here, and where does it lead" — so an
// option is labelled with the transition's verb (the workflow's own word, the
// one a comment or a person tells you to click) and its second line names the
// target state, humanised, with that state's description. Machine-only moves
// stay out of a human's list.
func TestTransitionOptions_LabelsTheVerbAndNamesTheTargetState(t *testing.T) {
	var gotQuery string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		gotQuery = req.Query
		return outOfEach(req, transitionsJSON), 200
	})

	opts, err := fetchHumanTransitions(t.Context(), srv.Client(), srv.URL, "", "s-detected")
	if err != nil {
		t.Fatalf("fetchHumanTransitions: %v", err)
	}
	// The description has to be SELECTED or there is nothing to show.
	if !strings.Contains(gotQuery, "toState { name description }") {
		t.Errorf("query does not select the target state's name and description:\n%s", gotQuery)
	}
	if len(opts) != 2 {
		t.Fatalf("got %d options, want 2 (the plugin-only move is not a human's to drive): %+v", len(opts), opts)
	}
	if opts[0].Value != "s-confirmed" || opts[0].Label != "Confirm" {
		t.Errorf("option 0 = {%q %q}, want the target state id labelled with the verb \"Confirm\"", opts[0].Value, opts[0].Label)
	}
	if want := "→ Confirmed · A human accepted it"; !strings.HasPrefix(opts[0].Detail, want) {
		t.Errorf("option 0 detail = %q, want it to start %q", opts[0].Detail, want)
	}
	if opts[1].Label != "Dismiss" {
		t.Errorf("option 1 label = %q, want \"Dismiss\"", opts[1].Label)
	}
}

// A transition with no name falls back to the target state, with its
// description as the supporting line.
func TestTransitionOptions_FallsBackToTheStateWhenTheVerbIsEmpty(t *testing.T) {
	got := transitionOption("s-1", " ", "needs_human", "A person decides")
	if got.Label != "Needs Human" || got.Detail != "A person decides" {
		t.Errorf("option = %+v, want the humanised state and its description", got)
	}
}

// A transition whose target state came back without a name still has to offer
// something to click: the verb alone.
func TestTransitionOptions_FallsBackToTheVerbWhenTheStateHasNoName(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		return outOfEach(req, `{"data":{"workflowTransitions":[{"toStateId":"s-1","name":"Approve fix","roles":["kind:human"],"toState":{}}]}}`), 200
	})
	opts, err := fetchHumanTransitions(t.Context(), srv.Client(), srv.URL, "", "s-0")
	if err != nil {
		t.Fatalf("fetchHumanTransitions: %v", err)
	}
	if len(opts) != 1 || opts[0].Label != "Approve fix" {
		t.Fatalf("options = %+v, want the verb as the fallback label", opts)
	}
}

// The options reach a glimmer dropdown through ComboOptions, so the supporting
// line has to survive that hop — it is what makes the row two-line.
func TestComboOptions_CarriesTheDetailLine(t *testing.T) {
	got := ComboOptions([]Option{{Value: "s-1", Label: "Confirmed", Detail: "queued for the AI"}})
	if len(got) != 1 || got[0].Detail != "queued for the AI" {
		t.Errorf("ComboOptions dropped the detail: %+v", got)
	}
}

// A page loaded before a vocabulary seed serves its pre-seed list forever:
// the applied→Dismiss edge converged after the page fetched applied's moves,
// and the State dropdown on an already-open table never offered Dismiss.
// Stale entries must revalidate in the background while still serving.
func TestTransitionOptions_RevalidatesStaleEntries(t *testing.T) {
	var payload atomic.Value
	payload.Store(`{"data":{"workflowTransitions":[
		{"toStateId":"s-implemented","name":"Verify","roles":["kind:human"],
		 "toState":{"name":"implemented","description":"pre-seed list"}}]}}`)
	var slowRefresh atomic.Bool
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		if slowRefresh.Load() {
			time.Sleep(300 * time.Millisecond)
		}
		return outOfEach(req, payload.Load().(string)), 200
	})
	tr := newTransitionOptions(srv.URL, "", srv.Client(), 20*time.Millisecond)
	// Plant the pre-seed list and let it expire.
	if got := tr.For("s-applied"); got != nil {
		t.Fatalf("first call = %+v, want nil while loading", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if got := tr.For("s-applied"); len(got) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("initial fetch never landed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(40 * time.Millisecond)
	payload.Store(transitionsJSON)
	slowRefresh.Store(true)
	// The stale list still serves (the dropdown stays usable) — the
	// refresh is held slow so this assertion cannot race it.
	if got := tr.For("s-applied"); len(got) != 1 || got[0].Value != "s-implemented" {
		t.Fatalf("stale entry did not serve while refreshing: %+v", got)
	}
	// ... and the refresh converges to the seeded list.
	deadline = time.Now().Add(5 * time.Second)
	for {
		if got := tr.For("s-applied"); len(got) == 2 {
			if got[1].Label != "Dismiss" {
				t.Fatalf("refreshed option 1 label = %q, want \"Dismiss\"", got[1].Label)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("stale entry never revalidated to the seeded list")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A fresh entry inside its TTL never refetches: terminal states (empty lists)
// still cost one query, not one per frame.
func TestTransitionOptions_FreshEntriesDoNotRefetch(t *testing.T) {
	calls := 0
	var mu sync.Mutex
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		mu.Lock()
		calls++
		mu.Unlock()
		return outOfEach(req, `{"data":{"workflowTransitions":[]}}`), 200
	})
	tr := NewTransitionOptions(srv.URL, "", srv.Client())
	// Kick the fetch (miss returns nil), then let it land: an empty list
	// caches as nil, like a terminal state with no legal moves — so
	// readiness here is call-count, not a non-nil return.
	if got := tr.For("s-terminal"); got != nil {
		t.Fatalf("first call = %+v, want nil while loading", got)
	}
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	first := calls
	mu.Unlock()
	for i := 0; i < 50; i++ {
		tr.For("s-terminal")
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != first || first == 0 {
		t.Errorf("calls=%d first=%d, want exactly one fetch then silence", calls, first)
	}
}

// A plugin Claim guarded by v2 predicates is a move the ticket waits on, not
// one a person drives: it surfaces as a WaitingMove carrying the guard's leaf
// message, while the human options stay exactly as they were.
func TestTransitionOptions_WaitingMovesCarryTheGuardMessage(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		return outOfEach(req, `{"data":{"workflowTransitions":[
			{"toStateId":"s-processing","name":"Claim","roles":["kind:plugin"],
			 "guard":"v2:{\"op\":\"eq\",\"ref\":\"links.blocked_by_open\",\"val\":\"0\",\"msg\":\"blocked by an unfinished ticket\"}",
			 "toState":{"name":"processing","description":"being worked"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}},
			{"toStateId":"s-withdrawn","name":"Withdraw","roles":["kind:human"],"guard":"",
			 "toState":{"name":"withdrawn","description":"dropped"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}}
		]}}`), 200
	})
	tr := NewTransitionOptions(srv.URL, "", srv.Client())
	var (
		state  StateInfo
		moves  []WaitingMove
		loaded bool
	)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if state, moves, loaded = tr.Waiting("s-open"); loaded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("transitions never loaded")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if state.Name != "open" || state.Description != "Waiting to be claimed" {
		t.Errorf("state = %+v, want the from-state's name and description", state)
	}
	if len(moves) != 1 {
		t.Fatalf("got %d waiting moves, want only the plugin Claim: %+v", len(moves), moves)
	}
	m := moves[0]
	if m.Verb != "Claim" || m.ToState != "Processing" || m.Actor != "plugin" {
		t.Errorf("move = %+v, want Claim → Processing by the plugin", m)
	}
	if len(m.Conditions) != 1 || m.Conditions[0] != "blocked by an unfinished ticket" {
		t.Errorf("conditions = %v, want the guard's message", m.Conditions)
	}
	opts := tr.For("s-open")
	if len(opts) != 1 || opts[0].Label != "Withdraw" || opts[0].Value != "s-withdrawn" {
		t.Errorf("human options = %+v, want Withdraw alone", opts)
	}
}

// The move list reads roles: an empty list, kind:human, or a named role is
// offered, and a list of only kind:plugin is waited on, never offered.
// garnish does not know the person's roles, so the named role is offered
// and the server refuses what the person may not make.
func TestTransitionOptions_RolesGateTheMoveList(t *testing.T) {
	var gotQuery string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		gotQuery = req.Query
		return outOfEach(req, `{"data":{"workflowTransitions":[
			{"toStateId":"s-any","name":"Start","roles":[],
			 "toState":{"name":"started","description":"anyone may start"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}},
			{"toStateId":"s-human","name":"Review","roles":["kind:human"],
			 "toState":{"name":"reviewed","description":"a person reviews"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}},
			{"toStateId":"s-role","name":"Approve","roles":["approver"],
			 "toState":{"name":"approved","description":"an approver approves"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}},
			{"toStateId":"s-plugin","name":"Reconcile","roles":["kind:plugin"],
			 "toState":{"name":"reconciled","description":"the reconciler closes"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}}
		]}}`), 200
	})

	infos, err := fetchTransitions(t.Context(), srv.Client(), srv.URL, "", []string{"s-open"})
	info := infos["s-open"]
	if err != nil {
		t.Fatalf("fetchTransitions: %v", err)
	}
	if !strings.Contains(gotQuery, "roles") {
		t.Errorf("query does not select roles:\n%s", gotQuery)
	}
	for _, bad := range []string{"actorKind", "autoFire", "pluginUserId"} {
		if strings.Contains(gotQuery, bad) {
			t.Errorf("query still selects %q:\n%s", bad, gotQuery)
		}
	}
	if len(info.human) != 3 {
		t.Fatalf("got %d human options, want 3 (empty, kind:human, named role): %+v", len(info.human), info.human)
	}
	for i, want := range []string{"Start", "Review", "Approve"} {
		if info.human[i].Label != want {
			t.Errorf("human option %d label = %q, want %q", i, info.human[i].Label, want)
		}
	}
	if len(info.waiting) != 1 {
		t.Fatalf("got %d waiting moves, want only the plugin-only Reconcile: %+v", len(info.waiting), info.waiting)
	}
	if m := info.waiting[0]; m.Verb != "Reconcile" || m.ToState != "Reconciled" || m.Actor != "plugin" {
		t.Errorf("waiting move = %+v, want Reconcile → Reconciled by the plugin", m)
	}
}

// A plugin's own role never admits a human: a [plugin:mci] edge is waited
// on, while [kind:human, plugin:mci] is offered to a person (the server
// refuses whoever may not make it).
func TestTransitionOptions_PluginRoleNeverAdmitsAHuman(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		return outOfEach(req, `{"data":{"workflowTransitions":[
			{"toStateId":"s-plugin","name":"Sync back","roles":["plugin:mci"],
			 "toState":{"name":"synced","description":"the plugin syncs back"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}},
			{"toStateId":"s-mixed","name":"Take over","roles":["kind:human","plugin:mci"],
			 "toState":{"name":"taken","description":"a person takes over"},
			 "fromState":{"name":"open","description":"Waiting to be claimed"}}
		]}}`), 200
	})

	infos, err := fetchTransitions(t.Context(), srv.Client(), srv.URL, "", []string{"s-open"})
	info := infos["s-open"]
	if err != nil {
		t.Fatalf("fetchTransitions: %v", err)
	}
	if len(info.human) != 1 || info.human[0].Label != "Take over" {
		t.Errorf("human options = %+v, want only the kind:human + plugin:mci edge offered", info.human)
	}
	if len(info.waiting) != 1 || info.waiting[0].Verb != "Sync back" {
		t.Fatalf("waiting moves = %+v, want only the plugin:mci edge waited on", info.waiting)
	}
}

// A guard that does not decode loses its conditions, not the move.
func TestTransitionOptions_BadGuardYieldsNoCondition(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		return outOfEach(req, `{"data":{"workflowTransitions":[
			{"toStateId":"s-1","name":"Claim","roles":["kind:plugin"],"guard":"not a predicate",
			 "toState":{"name":"processing"},"fromState":{"name":"open"}}]}}`), 200
	})
	infos, err := fetchTransitions(t.Context(), srv.Client(), srv.URL, "", []string{"s-open"})
	info := infos["s-open"]
	if err != nil {
		t.Fatalf("fetchTransitions: %v", err)
	}
	if len(info.waiting) != 1 || info.waiting[0].Verb != "Claim" {
		t.Fatalf("waiting = %+v, want the Claim move kept", info.waiting)
	}
	if len(info.waiting[0].Conditions) != 0 {
		t.Errorf("conditions = %v, want none from a guard that fails to decode", info.waiting[0].Conditions)
	}
}

// askedStates reads the state ids a batched workflowTransitions request
// names.
func askedStates(req gqlRequest) []string {
	list, _ := req.Variables["s"].([]any)
	ids := make([]string, 0, len(list))
	for _, v := range list {
		if s, ok := v.(string); ok {
			ids = append(ids, s)
		}
	}
	return ids
}

// outOfEach answers a batched workflowTransitions request with body's rows
// as the moves out of every asked state, each row tagged with the state it
// leaves: what the server returns when every asked state has the same
// edges.
func outOfEach(req gqlRequest, body string) string {
	var in struct {
		Data struct {
			Trans []map[string]any `json:"workflowTransitions"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		panic("outOfEach: bad fixture: " + err.Error())
	}
	rows := []map[string]any{}
	for _, id := range askedStates(req) {
		for _, r := range in.Data.Trans {
			row := maps.Clone(r)
			row["fromStateId"] = id
			rows = append(rows, row)
		}
	}
	out, _ := json.Marshal(map[string]any{"data": map[string]any{"workflowTransitions": rows}})
	return string(out)
}

// waitTransitions polls Drain until a fetch lands.
func waitTransitions(t *testing.T, tr *TransitionOptions) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !tr.Drain() {
		if time.Now().After(deadline) {
			t.Fatal("transitions fetch never landed")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A board asks for each card's state one at a time; the asks still go out
// as one query, and each state gets its own edges back.
func TestTransitionOptions_OneQueryForEveryState(t *testing.T) {
	var mu sync.Mutex
	var asked [][]string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		ids := askedStates(req)
		mu.Lock()
		asked = append(asked, ids)
		mu.Unlock()
		rows := []map[string]any{}
		for _, id := range ids {
			rows = append(rows, map[string]any{
				"fromStateId": id, "toStateId": "to-" + id, "name": "Leave " + id, "roles": []any{"kind:human"},
				"toState": map[string]any{"name": "next"}, "fromState": map[string]any{"name": id},
			})
		}
		out, _ := json.Marshal(map[string]any{"data": map[string]any{"workflowTransitions": rows}})
		return string(out), 200
	})
	tr := NewTransitionOptions(srv.URL, "", srv.Client())
	for _, id := range []string{"s-a", "s-b", "s-c", "s-a"} {
		tr.For(id)
	}
	waitTransitions(t, tr)
	mu.Lock()
	if len(asked) != 1 || len(asked[0]) != 3 {
		t.Errorf("requests = %v, want one naming s-a, s-b and s-c", asked)
	}
	mu.Unlock()
	for _, id := range []string{"s-a", "s-b", "s-c"} {
		got := tr.For(id)
		if len(got) != 1 || got[0].Label != "Leave "+id {
			t.Errorf("For(%q) = %+v, want only its own edge", id, got)
		}
	}
}

// A failed query is not "no legal moves": the state reads as not loaded
// yet, so a later ask retries, never as a terminal state with an empty
// list.
func TestTransitionOptions_FailedQueryIsNotCachedAsEmpty(t *testing.T) {
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		return `{"errors":[{"message":"backend down"}]}`, 200
	})
	tr := NewTransitionOptions(srv.URL, "", srv.Client())
	tr.For("s-open")
	waitTransitions(t, tr)
	if _, _, ok := tr.Waiting("s-open"); ok {
		t.Fatal("a failed query cached as a loaded state with no moves")
	}
}
