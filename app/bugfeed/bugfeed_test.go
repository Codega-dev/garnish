package bugfeed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/garnish/app/server/gql"
)

// fakeOmni serves canned GraphQL responses and records what it was asked, so
// the query shape is testable without a database.
type fakeOmni struct {
	states  []map[string]any
	bugs    []map[string]any
	asked   []string
	vars    []map[string]any
	plugins []string
	fail    bool
	// deny, when non-empty, is served as a GraphQL refusal for updateBugs.
	deny string
}

func (f *fakeOmni) start(t *testing.T) *gql.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/plugin/") {
			f.plugins = append(f.plugins, r.URL.Path)
			w.WriteHeader(http.StatusBadGateway)
			w.Write([]byte(`{"error":"plugin offline"}`))
			return
		}
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		f.asked = append(f.asked, req.Query)
		f.vars = append(f.vars, req.Variables)

		if f.fail {
			w.Write([]byte(`{"errors":[{"message":"boom"}]}`))
			return
		}
		if f.deny != "" && strings.Contains(req.Query, "updateBugs") {
			w.Write([]byte(`{"errors":[{"message":` + jsonQuote(f.deny) + `}]}`))
			return
		}
		var data map[string]any
		switch {
		case strings.Contains(req.Query, "workflowStates"):
			data = map[string]any{"workflowStates": f.states}
		case strings.Contains(req.Query, "updateBugs"):
			data = map[string]any{"updateBugs": map[string]any{"id": req.Variables["id"]}}
		default:
			// The feed pages with a stateId filter and an offset; serve only
			// the rows the server would really return for them, or the fake
			// would hand back rows no state filter asked for.
			rows := f.bugs
			if ids, ok := req.Variables["ids"].([]any); ok {
				want := map[string]bool{}
				for _, id := range ids {
					if s, ok := id.(string); ok {
						want[s] = true
					}
				}
				rows = nil
				for _, b := range f.bugs {
					if sid, _ := b["stateId"].(string); want[sid] {
						rows = append(rows, b)
					}
				}
			}
			if off, ok := req.Variables["off"].(float64); ok && int(off) > 0 {
				if int(off) >= len(rows) {
					rows = nil
				} else {
					rows = rows[int(off):]
				}
			}
			if lim, ok := req.Variables["lim"].(float64); ok && int(lim) < len(rows) {
				rows = rows[:int(lim)]
			}
			data = map[string]any{"bugs": rows}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(srv.Close)
	return gql.New(srv.URL, "")
}

func jsonQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func states() []map[string]any {
	return []map[string]any{
		{"id": "s-detected", "name": "detected"},
		{"id": "s-proposed", "name": "fix_proposed"},
		{"id": "s-needs", "name": "needs_answer"},
		{"id": "s-applied", "name": "applied"},
		{"id": "s-confirmed", "name": "confirmed"},
		{"id": "s-dismissed", "name": "dismissed"},
		{"id": "s-implemented", "name": "implemented"},
		{"id": "s-approved", "name": "fix_approved"},
		{"id": "s-changes", "name": "changes_requested"},
	}
}

// The integration contract: component, repo, and file_path are typed columns on
// Bugs, and rule stays in the per-source side-channel. Getting either half
// wrong fails silently — the bug arrives with an empty component and never
// badges anything, with no error anywhere.
func TestBugData_ReadsTheTypedColumns(t *testing.T) {
	f := &fakeOmni{
		states: states(),
		bugs: []map[string]any{{
			"id": "bug-1", "title": "Slider handle is too small to grab", "stateId": "s-needs",
			"component": "glimmer/inputs/slider",
			"repo":      "glimmer",
			"filePath":  "glimmer/inputs/slider.go",
			"data": map[string]any{
				"rule": "magic-geometry", "line": 42, "message": "literal radius", "dedup_key": "k1",
			},
		}},
	}
	feed := Feed{C: f.start(t)}

	bugs, err := feed.Open(context.Background())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(bugs) != 1 {
		t.Fatalf("got %d bugs, want 1", len(bugs))
	}
	b := bugs[0]
	for _, tc := range []struct{ field, got, want string }{
		{"Component", b.Component, "glimmer/inputs/slider"},
		{"Repo", b.Repo, "glimmer"},
		{"Path", b.Path, "glimmer/inputs/slider.go"},
		{"Rule", b.Rule, "magic-geometry"},
		{"State", b.State, StateNeedsAnswer},
		{"Title", b.Title, "Slider handle is too small to grab"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.field, tc.got, tc.want)
		}
	}
}

// The query must actually ask for the columns. Selecting only `data` would keep
// every test above green through the fallback while the real server returned
// nothing — the migration would look complete and be inert.
func TestBugData_QueryAsksForTheColumns(t *testing.T) {
	f := &fakeOmni{states: states()}
	feed := Feed{C: f.start(t)}
	if _, err := feed.Open(context.Background()); err != nil {
		t.Fatalf("Open: %v", err)
	}
	var bugsQuery string
	for _, q := range f.asked {
		if strings.Contains(q, "bugs(") {
			bugsQuery = q
		}
	}
	if bugsQuery == "" {
		t.Fatal("no bugs query was sent")
	}
	for _, field := range []string{"component", "repo", "filePath"} {
		if !strings.Contains(bugsQuery, field) {
			t.Errorf("the bugs query does not select %q, so the column can never arrive: %s", field, bugsQuery)
		}
	}
}

// Bugs filed before the columns existed carry the location in `data` only. They
// must still resolve, or the migration silently orphans every open bug — which
// from a reviewer's chair is the whole queue vanishing.
func TestBugData_FallsBackToPreMigrationRows(t *testing.T) {
	f := &fakeOmni{
		states: states(),
		bugs: []map[string]any{{
			"id": "old", "title": "Filed before the migration", "stateId": "s-needs",
			"data": map[string]any{
				"component": "glimmer/inputs/slider", "repo": "glimmer",
				"path": "glimmer/inputs/slider.go", "rule": "magic-geometry",
			},
		}},
	}
	feed := Feed{C: f.start(t)}

	bugs, err := feed.Open(context.Background())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(bugs) != 1 {
		t.Fatalf("got %d bugs, want 1", len(bugs))
	}
	b := bugs[0]
	if b.Component != "glimmer/inputs/slider" || b.Repo != "glimmer" || b.Path != "glimmer/inputs/slider.go" {
		t.Errorf("a pre-migration bug lost its locator: component=%q repo=%q path=%q",
			b.Component, b.Repo, b.Path)
	}
}

// When both exist the column wins, so a stale side-channel copy left by an old
// producer cannot override the value the migration wrote.
func TestBugData_ColumnBeatsAStaleSideChannel(t *testing.T) {
	f := &fakeOmni{
		states: states(),
		bugs: []map[string]any{{
			"id": "both", "title": "Has both", "stateId": "s-needs",
			"component": "glimmer/inputs/slider",
			"data":      map[string]any{"component": "glimmer/inputs/stale"},
		}},
	}
	feed := Feed{C: f.start(t)}

	bugs, err := feed.Open(context.Background())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if bugs[0].Component != "glimmer/inputs/slider" {
		t.Errorf("Component = %q, want the column to win over the side-channel", bugs[0].Component)
	}
}

// A bug is a question or a fix depending on its workflow state, and every other
// state is somebody else's turn. Showing an implemented bug would ask a person
// to re-decide something already settled.
func TestOpen_ShowsOnlyTheStatesAwaitingAHuman(t *testing.T) {
	f := &fakeOmni{
		states: states(),
		bugs: []map[string]any{
			{"id": "q", "title": "Is it wrong", "stateId": "s-needs", "data": map[string]any{}},
			{"id": "fx", "title": "Fix it", "stateId": "s-proposed", "data": map[string]any{"patch": "diff"}},
			{"id": "ap", "title": "Verify it", "stateId": "s-applied", "data": map[string]any{}},
			{"id": "triage", "title": "Model's queue", "stateId": "s-detected", "data": map[string]any{}},
			{"id": "mine", "title": "AI is working", "stateId": "s-confirmed", "data": map[string]any{}},
			{"id": "done", "title": "Verified", "stateId": "s-implemented", "data": map[string]any{}},
		},
	}
	feed := Feed{C: f.start(t)}

	bugs, err := feed.Open(context.Background())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got := map[string]string{}
	for _, b := range bugs {
		got[b.ID] = b.State
	}
	if len(got) != 3 || got["q"] != StateNeedsAnswer || got["fx"] != StateFixProposed || got["ap"] != StateApplied {
		t.Errorf("shown bugs = %v, want only needs_answer, fix_proposed and applied", got)
	}
}

func TestWaiting_CountsQuestionsAndVerifies(t *testing.T) {
	bugs := []Bug{
		{State: StateNeedsAnswer}, {State: StateNeedsAnswer},
		{State: StateApplied},
		{State: StateFixProposed}, {State: StateDetected},
	}
	q, v := Waiting(bugs)
	if q != 2 || v != 1 {
		t.Errorf("Waiting = %d, %d; want 2, 1", q, v)
	}
	if q, v := Waiting(nil); q != 0 || v != 0 {
		t.Errorf("Waiting(nil) = %d, %d; want 0, 0", q, v)
	}
}

func TestProposedFixes_KeepsOnlyFixProposed(t *testing.T) {
	fixes := ProposedFixes([]Bug{
		{ID: "a", State: StateNeedsAnswer, Patch: "d"},
		{ID: "b", State: StateFixProposed, Patch: "d"},
		{ID: "c", State: StateApplied, Patch: "d"},
	})
	if len(fixes) != 1 || fixes[0].BugID != "b" {
		t.Errorf("ProposedFixes = %v, want only b", fixes)
	}
}

// Answering a bug in needs_answer drives the ticket's state machine — that is the whole point of
// talking to the server rather than leaving answers in a file nobody reads.
func TestAnswer_DrivesTheBugStateMachine(t *testing.T) {
	for _, tc := range []struct {
		yes  bool
		want string
	}{{true, "s-confirmed"}, {false, "s-dismissed"}} {
		f := &fakeOmni{states: states()}
		feed := Feed{C: f.start(t)}
		if err := feed.Answer(context.Background(), "bug-1", tc.yes); err != nil {
			t.Fatalf("Answer(%v): %v", tc.yes, err)
		}
		var got map[string]any
		for i, q := range f.asked {
			if strings.Contains(q, "updateBugs") {
				got = f.vars[i]
			}
		}
		if got == nil {
			t.Fatalf("yes=%v sent no mutation", tc.yes)
		}
		if got["s"] != tc.want || got["id"] != "bug-1" {
			t.Errorf("yes=%v sent %v, want state %s on bug-1", tc.yes, got, tc.want)
		}
	}
}

// No server configured is the ordinary case for someone reviewing offline, not
// an error: the local queue still works and the loop stays usable.
func TestNilClient_ReadsInertButRefusesToSwallowAWrite(t *testing.T) {
	var feed Feed
	bugs, err := feed.Open(context.Background())
	if err != nil || bugs != nil {
		t.Errorf("Open with no client = %v, %v; want nil, nil", bugs, err)
	}
	// With no local queue there is nowhere for an unsent decision to wait, so
	// reporting success would lose it silently.
	if err := feed.Answer(context.Background(), "b1", true); err == nil {
		t.Error("Answer with no client reported success; it must say it could not be recorded")
	}
	if err := feed.Decide(context.Background(), "b1", true); err == nil {
		t.Error("Decide with no client reported success; it must say it could not be recorded")
	}
}

// mci's titles are statements; the card asks them.
func TestQuestion_ReadsAsAQuestionWithoutRewordingTheTicket(t *testing.T) {
	for in, want := range map[string]string{
		"Slider handle is too small":  "Slider handle is too small?",
		"Is the slider handle small?": "Is the slider handle small?",
		"":                            "Is something wrong here?",
	} {
		if got := Question(in); got != want {
			t.Errorf("Question(%q) = %q, want %q", in, got, want)
		}
	}
}

// An unseeded or unreachable server must say so rather than look like "no bugs",
// which would read as a working loop with an empty queue.
func TestOpen_SaysWhenTheWorkflowIsMissing(t *testing.T) {
	f := &fakeOmni{states: nil}
	feed := Feed{C: f.start(t)}
	_, err := feed.Open(context.Background())
	if err == nil || !strings.Contains(err.Error(), "seeded") {
		t.Errorf("err = %v, want it to name the unseeded workflow", err)
	}
}

// Deciding a proposed fix moves the ticket, and neither verdict is a terminal:
// keeping still owes an apply and a verification, dropping leaves the bug open
// with its fix sent back. A drop that landed in `dismissed` would close a bug
// nobody decided was unreal.
func TestDecide_KeepApprovesAndDropSendsBackWithoutClosing(t *testing.T) {
	for _, tc := range []struct {
		keep bool
		want string
	}{{true, "s-approved"}, {false, "s-changes"}} {
		f := &fakeOmni{states: states()}
		feed := Feed{C: f.start(t)}
		if err := feed.Decide(context.Background(), "bug-1", tc.keep); err != nil {
			t.Fatalf("Decide(keep=%v): %v", tc.keep, err)
		}
		var got map[string]any
		for i, q := range f.asked {
			if strings.Contains(q, "updateBugs") {
				got = f.vars[i]
			}
		}
		if got == nil {
			t.Fatalf("Decide(keep=%v) sent no updateBugs mutation", tc.keep)
		}
		if got["s"] != tc.want {
			t.Errorf("Decide(keep=%v) moved the bug to %v, want %s", tc.keep, got["s"], tc.want)
		}
	}
}

// Transition writes the target state id with the kind's own update mutation
// as the signed-in user, and never calls the old owner route.
func TestTransition_WritesStateIdDirectly(t *testing.T) {
	f := &fakeOmni{states: states()}
	feed := Feed{C: f.start(t)}
	if err := feed.Answer(context.Background(), "bug-1", true); err != nil {
		t.Fatalf("Answer: %v", err)
	}
	var got map[string]any
	for i, q := range f.asked {
		if strings.Contains(q, "updateBugs") {
			got = f.vars[i]
		}
	}
	if got == nil {
		t.Fatal("no updateBugs mutation was sent")
	}
	if got["s"] != "s-confirmed" || got["id"] != "bug-1" {
		t.Errorf("mutation vars = %v, want state s-confirmed on bug-1", got)
	}
	if len(f.plugins) != 0 {
		t.Errorf("plugin calls = %v, want none: the owner route is gone", f.plugins)
	}
	for _, q := range f.asked {
		if strings.Contains(q, "workflowTransitions") {
			t.Errorf("client evaluated an edge itself: %s", q)
		}
	}
}

// A server refusal — a missing edge, a failing guard — is the returned
// error.
func TestTransition_ServerRefusalSurfaces(t *testing.T) {
	f := &fakeOmni{states: states(), deny: "need a covering test"}
	feed := Feed{C: f.start(t)}
	err := feed.Answer(context.Background(), "bug-1", true)
	if err == nil || !strings.Contains(err.Error(), "covering test") {
		t.Fatalf("err = %v, want the server refusal message", err)
	}
	if len(f.plugins) != 0 {
		t.Errorf("plugin calls = %v, want none", f.plugins)
	}
}

// The refusal reads as the server wrote it: the GraphQL "graphql: " prefix
// is stripped, the way the training feed reports its own refusals.
func TestTransition_ServerRefusalStripsTheGraphQLPrefix(t *testing.T) {
	f := &fakeOmni{states: states(), deny: "need a covering test"}
	feed := Feed{C: f.start(t)}
	err := feed.Answer(context.Background(), "bug-1", true)
	if err == nil {
		t.Fatal("a refused move reported success")
	}
	if err.Error() != "need a covering test" {
		t.Errorf("err = %q, want the server message verbatim", err.Error())
	}
	if strings.Contains(err.Error(), "graphql:") {
		t.Errorf("err = %q, want no graphql: prefix", err.Error())
	}
}

// An unknown state moves nothing: no updateBugs goes out.
func TestTransition_UnknownStateMovesNothing(t *testing.T) {
	f := &fakeOmni{states: states()}
	feed := Feed{C: f.start(t)}
	if err := feed.Transition(context.Background(), "bug-1", "nope"); err == nil {
		t.Fatal("an unknown state claimed to move")
	}
	for _, q := range f.asked {
		if strings.Contains(q, "updateBugs") {
			t.Fatal("an unknown state must not write")
		}
	}
	if len(f.plugins) != 0 {
		t.Errorf("plugin calls = %v, want none", f.plugins)
	}
}

// The producer writes its fix into the bug's data as JSON, and this package
// decodes it. Nothing type-checks that seam — mci and garnish never import each
// other — so the shape is asserted here exactly as mci emits it, field names
// included. A renamed key would otherwise show up as a queue that quietly stops
// being buildable.
func TestFixFiles_DecodesTheShapeTheProducerWrites(t *testing.T) {
	// As it arrives from the GraphQL jsonb column: decoded JSON, not typed.
	var data map[string]any
	raw := `{"files":[
	  {"path":"glimmer/inputs/alert.go","baseHash":"sha256:abc","content":"package inputs\n"},
	  {"path":"glimmer/inputs/badge.go","baseHash":"","content":"package inputs\n\nvar B = 1\n"}
	]}`
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}

	got := fixFiles(data)
	if len(got) != 2 {
		t.Fatalf("decoded %d files, want 2: %+v", len(got), got)
	}
	if got[0].Path != "glimmer/inputs/alert.go" || got[0].BaseHash != "sha256:abc" {
		t.Errorf("first file = %+v, want the path and base hash the producer wrote", got[0])
	}
	if got[0].Content != "package inputs\n" {
		t.Errorf("content = %q, want it decoded verbatim — a fix is compiled from these bytes", got[0].Content)
	}
	// An empty base hash is meaningful: it says the fix CREATES this file.
	if got[1].BaseHash != "" {
		t.Errorf("second file's base hash = %q, want it preserved as empty", got[1].BaseHash)
	}
}

// A malformed or missing entry must leave the rest of the queue readable — the
// worker may be mid-write, or still on the commit transport.
func TestFixFiles_ToleratesAMissingOrMalformedEntry(t *testing.T) {
	if got := fixFiles(map[string]any{}); got != nil {
		t.Errorf("no files key yielded %+v, want nil", got)
	}
	if got := fixFiles(map[string]any{"files": "not a list"}); got != nil {
		t.Errorf("a malformed entry yielded %+v, want nil rather than a failure", got)
	}
	// A pathless entry cannot be staged against anything, so it is dropped.
	var data map[string]any
	if err := json.Unmarshal([]byte(`{"files":[{"content":"x"}]}`), &data); err != nil {
		t.Fatal(err)
	}
	if got := fixFiles(data); len(got) != 0 {
		t.Errorf("a pathless file survived: %+v", got)
	}
}

func TestShotList_ReadsFullListTolerantly(t *testing.T) {
	got := shotList(map[string]any{"shots": []any{"a", "", 7, "b"}})
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("shots = %v, want [a b]", got)
	}
	if shotList(map[string]any{}) != nil {
		t.Fatal("missing shots must read nil, not fail")
	}
	if shotList(map[string]any{"shots": "nope"}) != nil {
		t.Fatal("malformed shots must read nil, not fail")
	}
}
