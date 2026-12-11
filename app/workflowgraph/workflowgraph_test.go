package workflowgraph

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"
)

// kindSelectionRe matches a GraphQL field selection naming kind: kind
// in field position, so ticketKind filters never trip it while a bare
// kind selection always does.
var kindSelectionRe = regexp.MustCompile(`[\s{,]kind[\s,}]`)

// TestFetchGraphQueries_NameNoKind is the kind-retirement guard: it
// fails if either FetchGraph workflowStates selection names the retired
// kind column again, and pins the replacement vocabulary (stateType,
// turn) so the guard cannot pass on an empty selection.
func TestFetchGraphQueries_NameNoKind(t *testing.T) {
	for name, doc := range map[string]string{
		"by-template": fetchStatesByTemplateQuery,
		"by-kind":     fetchStatesByKindQuery,
	} {
		if kindSelectionRe.MatchString(doc) {
			t.Errorf("%s query selects kind, retired with plan 39: %s", name, doc)
		}
		for _, want := range []string{"stateType", "turn"} {
			if !strings.Contains(doc, want) {
				t.Errorf("%s query is missing %q: %s", name, want, doc)
			}
		}
	}
}

func queryStub(t *testing.T, tables map[string]any) QueryFunc {
	t.Helper()
	return func(_ context.Context, doc string, _ map[string]any) (json.RawMessage, error) {
		var data map[string]any
		switch {
		case strings.Contains(doc, "workflowStates"):
			data = map[string]any{"workflowStates": tables["states"]}
		case strings.Contains(doc, "workflowTransitions"):
			data = map[string]any{"workflowTransitions": tables["transitions"]}
		case strings.Contains(doc, "ticketLog"):
			data = map[string]any{"ticketLog": tables["log"]}
		case strings.Contains(doc, "ticketComments"):
			data = map[string]any{"ticketComments": tables["comments"]}
		case strings.Contains(doc, "ticketTemplates"):
			data = map[string]any{"ticketTemplates": tables["templates"]}
		default:
			t.Fatalf("unexpected document: %s", doc)
		}
		return json.Marshal(map[string]any{"data": data})
	}
}

func TestFetchGraph_BuildsNodesAndEdges(t *testing.T) {
	q := queryStub(t, map[string]any{
		"states": []map[string]any{
			{"id": "s1", "name": "detected", "category": "open", "stateType": "todo", "turn": "human"},
			{"id": "s2", "name": "confirmed", "category": "in_progress", "stateType": "in_progress", "turn": "computer"},
		},
		"transitions": []map[string]any{
			{"id": "t1", "fromStateId": "s1", "toStateId": "s2", "name": "Confirm", "roles": []string{"kind:human"}, "guard": ""},
			{"id": "t9", "fromStateId": "s1", "toStateId": "nope", "name": "Other", "roles": []string{"kind:plugin"}, "guard": ""},
		},
	})
	g, err := FetchGraph(context.Background(), q, "bugs", "")
	if err != nil {
		t.Fatalf("FetchGraph: %v", err)
	}
	if len(g.States) != 2 || len(g.Edges) != 1 {
		t.Fatalf("states=%d edges=%d, want 2 and 1 (foreign edge dropped)", len(g.States), len(g.Edges))
	}
	if len(g.Edges[0].Roles) != 1 || g.Edges[0].Roles[0] != "kind:human" {
		t.Errorf("edge roles = %v, want [kind:human]", g.Edges[0].Roles)
	}
	if g.Edges[0].From != "detected" || g.Edges[0].To != "confirmed" {
		t.Fatalf("edge = %+v", g.Edges[0])
	}
	if got := g.States["s1"]; got.StateType != "todo" || got.Turn != "human" || got.Kind != "human" {
		t.Errorf("s1 = %+v, want todo/human with the human kind mirror", got)
	}
	if got := g.States["s2"]; got.StateType != "in_progress" || got.Turn != "computer" || got.Kind != "plugin" {
		t.Errorf("s2 = %+v, want in_progress/computer with the plugin kind mirror", got)
	}
}

func TestGateBoard_ShowsRoles(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{}, Edges: []Transition{
		{From: "a", To: "b", Name: "Auto", Roles: []string{"kind:plugin"}},
		{From: "a", To: "c", Name: "Manual", Roles: []string{"kind:human"}},
		{From: "a", To: "d", Name: "Shared", Roles: []string{"kind:human", "kind:plugin"}},
		{From: "a", To: "e", Name: "Open", Roles: nil},
		{From: "a", To: "f", Name: "Approver", Roles: []string{"approver"}},
	}}
	board := g.GateBoard()
	want := []string{
		`plugins a:b  "Auto"`, `people a:c  "Manual"`, `people, plugins a:d  "Shared"`,
		`anyone a:e  "Open"`, `approver a:f  "Approver"`,
	}
	if len(board) != len(want) {
		t.Fatalf("board = %v", board)
	}
	for i := range want {
		if board[i] != want[i] {
			t.Errorf("board[%d] = %q, want %q", i, board[i], want[i])
		}
	}
}

func TestRolesText_WordsTheList(t *testing.T) {
	for _, tc := range []struct {
		roles []string
		want  string
	}{
		{nil, "anyone"},
		{[]string{}, "anyone"},
		{[]string{"kind:human"}, "people"},
		{[]string{"kind:plugin"}, "plugins"},
		{[]string{"kind:human", "kind:plugin"}, "people, plugins"},
		{[]string{"approver"}, "approver"},
		{[]string{"kind:human", "approver"}, "people, approver"},
	} {
		if got := RolesText(tc.roles); got != tc.want {
			t.Errorf("RolesText(%v) = %q, want %q", tc.roles, got, tc.want)
		}
	}
}

// TestFetchGraph_TransitionsQuerySelectsRoles pins the retired columns
// out of the transitions document: roles is selected, actorKind,
// autoFire and pluginUserId are not — a GraphQL document naming a
// dropped field fails outright once the server drops it.
func TestFetchGraph_TransitionsQuerySelectsRoles(t *testing.T) {
	var docs []string
	q := func(_ context.Context, doc string, _ map[string]any) (json.RawMessage, error) {
		docs = append(docs, doc)
		if strings.Contains(doc, "workflowTransitions") {
			return json.Marshal(map[string]any{"data": map[string]any{"workflowTransitions": []any{}}})
		}
		return json.Marshal(map[string]any{"data": map[string]any{"workflowStates": []any{}}})
	}
	if _, err := FetchGraph(context.Background(), q, "bugs", ""); err != nil {
		t.Fatalf("FetchGraph: %v", err)
	}
	var found bool
	for _, doc := range docs {
		if !strings.Contains(doc, "workflowTransitions") {
			continue
		}
		found = true
		if !strings.Contains(doc, "roles") {
			t.Errorf("transitions document does not select roles:\n%s", doc)
		}
		for _, bad := range []string{"actorKind", "autoFire", "pluginUserId"} {
			if strings.Contains(doc, bad) {
				t.Errorf("transitions document still names %q:\n%s", bad, doc)
			}
		}
	}
	if !found {
		t.Fatal("FetchGraph sent no workflowTransitions document")
	}
}

func TestDOT_ContainsNodesAndEdges(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{
		"s1": {ID: "s1", Name: "detected", Category: "open"},
		"s2": {ID: "s2", Name: "done", Category: "done"},
	}, Edges: []Transition{{From: "detected", To: "done", Name: "Verify", Roles: []string{"kind:human"}}}}
	dot := g.DOT()
	for _, want := range []string{`"detected"`, `"done"`, "Verify people", "doublecircle"} {
		if !strings.Contains(dot, want) {
			t.Errorf("DOT missing %q:\n%s", want, dot)
		}
	}
}

func TestFetchTimeline_MergesAndFilters(t *testing.T) {
	now := time.Now().UTC()
	q := queryStub(t, map[string]any{
		"log": []map[string]any{
			{"kind": "transition", "status": "ok", "message": "moved", "createdAt": now.Add(time.Second).Format(time.RFC3339)},
		},
		"comments": []map[string]any{
			{"authorId": "u", "body": "looks good", "createdAt": now.Format(time.RFC3339)},
		},
	})
	all, err := FetchTimeline(context.Background(), q, "t1", FilterAll)
	if err != nil {
		t.Fatalf("FetchTimeline: %v", err)
	}
	if len(all) != 2 || all[0].Kind != "comment" {
		t.Fatalf("all = %+v", all)
	}
	only, err := FetchTimeline(context.Background(), q, "t1", FilterTransition)
	if err != nil {
		t.Fatalf("FetchTimeline: %v", err)
	}
	if len(only) != 1 || only[0].Kind != "transition" {
		t.Fatalf("filtered = %+v", only)
	}
}

func errQuery(_ context.Context, _ string, _ map[string]any) (json.RawMessage, error) {
	return nil, errBoom
}

var errBoom = errString("boom")

type errString string

func (e errString) Error() string { return string(e) }

// Exploratory: query failures propagate instead of returning partial
// graphs — the GUI must show the error, never a half workflow.
func TestExplore_QueryErrorPropagates(t *testing.T) {
	if _, err := FetchGraph(context.Background(), errQuery, "bugs", ""); err == nil {
		t.Fatal("graph fetch must propagate the query error")
	}
	if _, err := FetchTimeline(context.Background(), errQuery, "t1", FilterAll); err == nil {
		t.Fatal("timeline fetch must propagate the query error")
	}
}

// Exploratory: an unconverged kind draws empty, never errors — the GUI
// shows "no workflow" rather than failing the page.
func TestExplore_EmptyGraphDraws(t *testing.T) {
	q := queryStub(t, map[string]any{
		"states":      []map[string]any{},
		"transitions": []map[string]any{},
	})
	g, err := FetchGraph(context.Background(), q, "nope", "")
	if err != nil {
		t.Fatalf("FetchGraph: %v", err)
	}
	if len(g.States) != 0 || len(g.Edges) != 0 {
		t.Fatalf("empty workflow = %+v", g)
	}
	if dot := g.DOT(); !strings.Contains(dot, "digraph") {
		t.Fatalf("empty DOT must still be valid:\n%s", dot)
	}
	if len(g.GateBoard()) != 0 {
		t.Fatal("no edges means no gates")
	}
}

// Exploratory: malformed timestamps parse to zero time and sort first —
// pinned so a bad clock never hides a row at the end.
func TestExplore_BadTimestampSortsFirst(t *testing.T) {
	q := queryStub(t, map[string]any{
		"log": []map[string]any{
			{"kind": "run", "status": "failed", "message": "bad clock", "createdAt": "not-a-time"},
		},
		"comments": []map[string]any{
			{"authorId": "u", "body": "later", "createdAt": "2026-09-11T00:00:00Z"},
		},
	})
	items, err := FetchTimeline(context.Background(), q, "t1", FilterAll)
	if err != nil {
		t.Fatalf("FetchTimeline: %v", err)
	}
	if len(items) != 2 || items[0].Kind != "run" {
		t.Fatalf("bad-clock row sorts first: %+v", items)
	}
}

// TestGroupedGates_GroupsWordsAndDedupes pins the gate-board grouping: one
// section per source state in order, verb-first rows with the roles text,
// guard flags where set, and doubled transitions listed once.
func TestGroupedGates_GroupsWordsAndDedupes(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{}, Edges: []Transition{
		{From: "detected", To: "confirmed", Name: "Confirm", Roles: []string{"kind:human"}},
		{From: "detected", To: "confirmed", Name: "Confirm", Roles: []string{"kind:human"}},
		{From: "detected", To: "dismissed", Name: "Withdraw", Roles: []string{"kind:human"}},
		{From: "confirmed", To: "fix_proposed", Name: "Propose", Roles: []string{"kind:human", "kind:plugin"}},
		{From: "fix_proposed", To: "implemented", Name: "Apply", Roles: []string{"kind:plugin"}, Guard: `v1:{"eq":["actor","mci"]}`},
	}}
	groups := g.GroupedGates()
	if len(groups) != 3 {
		t.Fatalf("groups = %v, want 3 sections", groups)
	}
	if groups[0].From != "confirmed" || groups[1].From != "detected" || groups[2].From != "fix_proposed" {
		t.Fatalf("sections = %q %q %q, want confirmed detected fix_proposed",
			groups[0].From, groups[1].From, groups[2].From)
	}
	got := map[string]Gate{}
	for _, grp := range groups {
		for _, gt := range grp.Gates {
			got[grp.From+":"+gt.Name] = gt
		}
	}
	want := map[string]Gate{
		"detected:Confirm":   {Name: "Confirm", To: "confirmed", Mode: "people"},
		"detected:Withdraw":  {Name: "Withdraw", To: "dismissed", Mode: "people"},
		"confirmed:Propose":  {Name: "Propose", To: "fix_proposed", Mode: "people, plugins"},
		"fix_proposed:Apply": {Name: "Apply", To: "implemented", Mode: "plugins", Guarded: true},
	}
	if len(got) != len(want) {
		t.Fatalf("gates = %v, want %d unique rows", got, len(want))
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("gate %q = %+v, want %+v", k, got[k], w)
		}
	}
}

func TestFetchGraph_ReadsHandler(t *testing.T) {
	q := queryStub(t, map[string]any{
		"states": []map[string]any{
			{"id": "s1", "name": "queued", "category": "todo", "stateType": "in_progress", "turn": "computer", "handler": "mci.bugs.fix"},
			{"id": "s2", "name": "done", "category": "done", "stateType": "done", "turn": "human"},
		},
		"transitions": []map[string]any{},
	})
	g, err := FetchGraph(context.Background(), q, "bugs", "")
	if err != nil {
		t.Fatalf("FetchGraph: %v", err)
	}
	if got := g.States["s1"].Handler; got != "mci.bugs.fix" {
		t.Errorf("handler = %q, want the stored binding", got)
	}
	if got := g.States["s2"].Handler; got != "" {
		t.Errorf("handler = %q, want empty when unbound", got)
	}
}

func TestHandlerOptions_DistinctSorted(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{
		"s1": {ID: "s1", Name: "a", Handler: "mci.bugs.fix"},
		"s2": {ID: "s2", Name: "b", Handler: "mci.bugs.fix"},
		"s3": {ID: "s3", Name: "c", Handler: "mci.bugs.assign"},
		"s4": {ID: "s4", Name: "d"},
	}}
	got := HandlerOptions(g)
	if len(got) != 2 || got[0] != "mci.bugs.assign" || got[1] != "mci.bugs.fix" {
		t.Errorf("options = %v, want distinct sorted", got)
	}
}

func TestSetStateHandler_MutationShape(t *testing.T) {
	var doc string
	var vars map[string]any
	q := func(_ context.Context, d string, v map[string]any) (json.RawMessage, error) {
		doc, vars = d, v
		return json.Marshal(map[string]any{"data": map[string]any{"updateWorkflowStates": map[string]any{"id": "st-1"}}})
	}
	if err := SetStateHandler(context.Background(), q, "st-1", "mci.bugs.fix"); err != nil {
		t.Fatalf("SetStateHandler: %v", err)
	}
	if !strings.Contains(doc, "updateWorkflowStates") || !strings.Contains(doc, "handler") {
		t.Errorf("mutation doc = %q, want the handler update", doc)
	}
	if vars["id"] != "st-1" || vars["h"] != "mci.bugs.fix" {
		t.Errorf("vars = %v, want id + handler", vars)
	}
}

func TestFetchWorkflows_SplitsKindsAndTemplates(t *testing.T) {
	q := queryStub(t, map[string]any{
		"states": []map[string]any{
			{"ticketKind": "bugs", "templateId": nil},
			{"ticketKind": "bugs", "templateId": nil},
			{"ticketKind": "requirements", "templateId": nil},
			{"ticketKind": "", "templateId": "tmpl-1"},
			{"ticketKind": "", "templateId": "tmpl-1"},
			{"ticketKind": "", "templateId": nil},
		},
		"transitions": []map[string]any{},
	})
	got, err := FetchWorkflows(context.Background(), q)
	if err != nil {
		t.Fatalf("FetchWorkflows: %v", err)
	}
	want := []WorkflowID{
		{Kind: "bugs"}, {Kind: "requirements"}, {TemplateID: "tmpl-1"},
	}
	if len(got) != len(want) {
		t.Fatalf("workflows = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("workflows = %v, want %v", got, want)
		}
	}
}

func TestParseWorkflowValue_RoundTrip(t *testing.T) {
	for _, id := range []WorkflowID{{Kind: "bugs"}, {TemplateID: "tmpl-9"}} {
		if got := ParseWorkflowValue(id.Value()); got != id {
			t.Errorf("round trip %v = %v", id, got)
		}
	}
	if got := ParseWorkflowValue("  Requirements "); got.Kind != "requirements" {
		t.Errorf("kind parse = %+v, want lower-cased slug", got)
	}
	if got := ParseWorkflowValue("Template tmpl-9"); got.TemplateID != "" || got.Kind == "" {
		t.Errorf("a display label must not parse as a template: %+v", got)
	}
}

func TestMergeWorkflows_UnionAndOrder(t *testing.T) {
	got := MergeWorkflows(
		[]string{"*", "bugs", "objectives", ""},
		[]WorkflowID{{Kind: "requirements"}, {Kind: "bugs"}, {TemplateID: "tmpl-1"}},
	)
	want := []WorkflowID{
		{Kind: "bugs"}, {Kind: "objectives"}, {Kind: "requirements"}, {TemplateID: "tmpl-1"},
	}
	if len(got) != len(want) {
		t.Fatalf("merged = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("merged = %v, want %v", got, want)
		}
	}
}

func TestFetchGraph_ReadsBindingColumns(t *testing.T) {
	q := queryStub(t, map[string]any{
		"states": []map[string]any{
			{"id": "s1", "name": "queued", "category": "todo", "stateType": "in_progress", "turn": "computer",
				"handler":               "mci.bugs.fix",
				"outcomeRoutes":         map[string]any{"proposed": "st-fix", "found": "st-applied"},
				"rpcTimeoutSecs":        float64(30),
				"completionTimeoutSecs": float64(300),
				"maxAttempts":           float64(3),
				"sweepIntervalSecs":     float64(60)},
		},
		"transitions": []map[string]any{},
	})
	g, err := FetchGraph(context.Background(), q, "bugs", "")
	if err != nil {
		t.Fatalf("FetchGraph: %v", err)
	}
	st := g.States["s1"]
	if st.Handler != "mci.bugs.fix" {
		t.Errorf("handler = %q", st.Handler)
	}
	if len(st.Outcomes) != 2 || st.Outcomes["proposed"] != "st-fix" || st.Outcomes["found"] != "st-applied" {
		t.Errorf("outcomes = %v", st.Outcomes)
	}
	if st.RPCTimeoutSecs != 30 || st.CompletionTimeoutSecs != 300 || st.MaxAttempts != 3 || st.SweepIntervalSecs != 60 {
		t.Errorf("supervision = %+v", st)
	}
	if got := BindingOf(st); got.Handler != "mci.bugs.fix" || len(got.Outcomes) != 2 {
		t.Errorf("BindingOf = %+v", got)
	}
}

func TestSetStateBinding_PatchesAllColumns(t *testing.T) {
	var doc string
	var vars map[string]any
	q := func(_ context.Context, d string, v map[string]any) (json.RawMessage, error) {
		doc, vars = d, v
		return json.Marshal(map[string]any{"data": map[string]any{"updateWorkflowStates": map[string]any{"id": "st-1"}}})
	}
	b := StateBinding{Handler: "mci.bugs.fix", Outcomes: map[string]string{"proposed": "st-fix"},
		RPCTimeoutSecs: 30, CompletionTimeoutSecs: 300, MaxAttempts: 3, SweepIntervalSecs: 60}
	if err := SetStateBinding(context.Background(), q, "st-1", b); err != nil {
		t.Fatalf("SetStateBinding: %v", err)
	}
	if !strings.Contains(doc, "updateWorkflowStates") || !strings.Contains(doc, "$in:WorkflowStatesUpdateInput") {
		t.Errorf("mutation doc = %q, want the binding patch shape", doc)
	}
	in, _ := vars["in"].(map[string]any)
	if in["handler"] != "mci.bugs.fix" || in["maxAttempts"] != 3 || in["sweepIntervalSecs"] != 60 {
		t.Errorf("input = %v", vars["in"])
	}
	routes, _ := in["outcomeRoutes"].(map[string]string)
	if len(routes) != 1 || routes["proposed"] != "st-fix" {
		t.Errorf("outcomeRoutes = %v", in["outcomeRoutes"])
	}
}

func TestSetTransitionGuard_MutationShape(t *testing.T) {
	var doc string
	var vars map[string]any
	q := func(_ context.Context, d string, v map[string]any) (json.RawMessage, error) {
		doc, vars = d, v
		return json.Marshal(map[string]any{"data": map[string]any{"updateWorkflowTransitions": map[string]any{"id": "tr-1"}}})
	}
	guard := `v2:{"op":"eq","ref":"actor.kind","val":"human"}`
	if err := SetTransitionGuard(context.Background(), q, "tr-1", guard); err != nil {
		t.Fatalf("SetTransitionGuard: %v", err)
	}
	if !strings.Contains(doc, "updateWorkflowTransitions") || !strings.Contains(doc, "$in:WorkflowTransitionsUpdateInput") {
		t.Errorf("mutation doc = %q, want the transition guard patch shape", doc)
	}
	in, _ := vars["in"].(map[string]any)
	if in["guard"] != guard {
		t.Errorf("input = %v, want the guard carried through", vars["in"])
	}
	if vars["id"] != "tr-1" {
		t.Errorf("vars = %v, want the transition id", vars)
	}
}

func TestOutcomeMimeRoundTrip(t *testing.T) {
	v := OutcomeMime("st-9")
	if id, ok := OutcomeMimeState(v); !ok || id != "st-9" {
		t.Errorf("round trip = %q,%v, want st-9,true", id, ok)
	}
	if _, ok := OutcomeMimeState(OutcomeMimeBase); !ok {
		t.Error("bare base should parse as unscoped")
	}
	for _, bad := range []string{"", "other/type", OutcomeMimeBase + ";state=", OutcomeMimeBase + ";state=a;b"} {
		if _, ok := OutcomeMimeState(bad); ok {
			t.Errorf("OutcomeMimeState(%q) should fail", bad)
		}
	}
}

func TestEdgeOutcomesMapsWordsToTransitions(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{
		"s1": {ID: "s1", Name: "queued", Outcomes: map[string]string{"success": "s2", "failure": "s3", "stale": "sx"}},
		"s2": {ID: "s2", Name: "applied"},
		"s3": {ID: "s3", Name: "dismissed"},
	}, Edges: []Transition{
		{ID: "t1", From: "queued", To: "applied", Name: "Apply"},
		{ID: "t2", From: "queued", To: "dismissed", Name: "Dismiss"},
		{ID: "t3", From: "applied", To: "dismissed", Name: "Withdraw"},
	}}
	got := EdgeOutcomes(g)
	if len(got) != 2 {
		t.Fatalf("edges with outcomes = %v, want t1 and t2 only", got)
	}
	if len(got["t1"]) != 1 || got["t1"][0] != "success" {
		t.Errorf("t1 = %v, want [success]", got["t1"])
	}
	if len(got["t2"]) != 1 || got["t2"][0] != "failure" {
		t.Errorf("t2 = %v, want [failure] (stale target dropped)", got)
	}
}

// TestEdgeOutcomesDedupesCaseVariants pins one badge per outcome
// meaning: legacy case-variant keys ("Success" beside "success") that
// resolve to the same target collapse to the first sorted key instead
// of fanning one routing onto several badges.
func TestEdgeOutcomesDedupesCaseVariants(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{
		"s1": {ID: "s1", Name: "queued", Outcomes: map[string]string{"success": "s2", "Success": "s2"}},
		"s2": {ID: "s2", Name: "applied"},
	}, Edges: []Transition{
		{ID: "t1", From: "queued", To: "applied", Name: "Apply"},
	}}
	got := EdgeOutcomes(g)
	if len(got["t1"]) != 1 {
		t.Fatalf("t1 = %v, want exactly one badge for the case-variant pair", got["t1"])
	}
}

// TestFetchWorkflowNames_ResolvesTemplateNames pins the kind-box label
// source: template IDs resolve to ticketTemplates names, unknown ids are
// dropped (DisplayName falls back to the id tag), and a failed fetch is
// an error the caller degrades — never silent empties.
func TestFetchWorkflowNames_ResolvesTemplateNames(t *testing.T) {
	q := queryStub(t, map[string]any{
		"templates": []map[string]any{
			{"id": "tmpl-1", "name": "SFT Training"},
			{"id": "tmpl-2", "name": ""},
		},
	})
	got, err := FetchWorkflowNames(context.Background(), q)
	if err != nil {
		t.Fatalf("FetchWorkflowNames: %v", err)
	}
	if got["tmpl-1"] != "SFT Training" {
		t.Errorf("names = %v, want tmpl-1 → SFT Training", got)
	}
	if _, ok := got["tmpl-2"]; ok {
		t.Errorf("nameless template should not resolve: %v", got)
	}
}

// TestWorkflowID_DisplayName prefers resolved template names and falls
// back to the id tag (or the kind slug) so the box never blanks before
// names arrive.
func TestWorkflowID_DisplayName(t *testing.T) {
	names := map[string]string{"tmpl-1": "SFT Training"}
	if got := (WorkflowID{TemplateID: "tmpl-1"}).DisplayName(names); got != "SFT Training" {
		t.Errorf("named template = %q", got)
	}
	if got := (WorkflowID{TemplateID: "tmpl-9"}).DisplayName(names); got != "Template tmpl-9" {
		t.Errorf("unknown template = %q, want id tag", got)
	}
	if got := (WorkflowID{TemplateID: "tmpl-9"}).DisplayName(nil); got != "Template tmpl-9" {
		t.Errorf("nil names = %q, want id tag", got)
	}
	if got := (WorkflowID{Kind: "bugs"}).DisplayName(nil); got != "bugs" {
		t.Errorf("kind = %q, want slug untouched", got)
	}
}

func TestFetchGraph_DecodesExecutorAndModel(t *testing.T) {
	q := queryStub(t, map[string]any{
		"states": []map[string]any{
			{"id": "s1", "name": "queued", "category": "todo", "stateType": "in_progress", "turn": "computer",
				"handler": "mci.bugs.fix", "executor": "opencode-server", "model": "opencode-go/muse-spark-1.3-contributor"},
			{"id": "s2", "name": "done", "category": "done", "stateType": "done", "turn": "human"},
		},
		"transitions": []map[string]any{},
	})
	g, err := FetchGraph(context.Background(), q, "bugs", "")
	if err != nil {
		t.Fatalf("FetchGraph: %v", err)
	}
	if got := g.States["s1"].Executor; got != "opencode-server" {
		t.Errorf("executor = %q, want the stored binding", got)
	}
	if got := g.States["s1"].Model; got != "opencode-go/muse-spark-1.3-contributor" {
		t.Errorf("model = %q, want the stored binding", got)
	}
	if got := g.States["s2"].Executor; got != "" {
		t.Errorf("executor = %q, want empty when unbound", got)
	}
	if got := g.States["s2"].Model; got != "" {
		t.Errorf("model = %q, want empty when unbound", got)
	}
	if got := BindingOf(g.States["s1"]); got.Executor != "opencode-server" || got.Model != "opencode-go/muse-spark-1.3-contributor" {
		t.Errorf("BindingOf = %+v, want executor and model carried through", got)
	}
}

func TestSetStateBinding_IncludesExecutorModelOnlyWhenSet(t *testing.T) {
	var vars map[string]any
	q := func(_ context.Context, d string, v map[string]any) (json.RawMessage, error) {
		vars = v
		return json.Marshal(map[string]any{"data": map[string]any{"updateWorkflowStates": map[string]any{"id": "st-1"}}})
	}
	b := StateBinding{Handler: "mci.bugs.fix", Executor: "opencode", Model: "m1", Outcomes: map[string]string{}}
	if err := SetStateBinding(context.Background(), q, "st-1", b); err != nil {
		t.Fatalf("SetStateBinding: %v", err)
	}
	in, _ := vars["in"].(map[string]any)
	if in["executor"] != "opencode" || in["model"] != "m1" {
		t.Errorf("input = %v, want executor and model patched when set", vars["in"])
	}
	vars = nil
	if err := SetStateBinding(context.Background(), q, "st-1", StateBinding{Handler: "h", Outcomes: map[string]string{}}); err != nil {
		t.Fatalf("SetStateBinding: %v", err)
	}
	in, _ = vars["in"].(map[string]any)
	if _, ok := in["executor"]; ok {
		t.Errorf("input = %v, want no executor key when empty (never clear tuned values)", vars["in"])
	}
	if _, ok := in["model"]; ok {
		t.Errorf("input = %v, want no model key when empty (never clear tuned values)", vars["in"])
	}
}

func TestExecutorAndModelOptions_Dedupe(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{
		"s1": {ID: "s1", Name: "a", Executor: "opencode", Model: "m1"},
		"s2": {ID: "s2", Name: "b", Executor: "opencode", Model: "m2"},
		"s3": {ID: "s3", Name: "c", Executor: "local", Model: "m1"},
		"s4": {ID: "s4", Name: "d"},
	}}
	if got := ExecutorOptions(g); len(got) != 2 || got[0] != "local" || got[1] != "opencode" {
		t.Errorf("executor options = %v, want distinct sorted [local opencode]", got)
	}
	if got := ModelOptions(g); len(got) != 2 || got[0] != "m1" || got[1] != "m2" {
		t.Errorf("model options = %v, want distinct sorted [m1 m2]", got)
	}
	if len(ExecutorOptions(Graph{})) != 0 || len(ModelOptions(Graph{})) != 0 {
		t.Error("empty graph should offer no options")
	}
}

// TestFetchStatesReadsLevel pins that both states queries select level and
// that the fetched value lands on State.Level (null reads 0).
func TestFetchStatesReadsLevel(t *testing.T) {
	for name, doc := range map[string]string{
		"by-template": fetchStatesByTemplateQuery,
		"by-kind":     fetchStatesByKindQuery,
	} {
		if !strings.Contains(doc, " level ") {
			t.Errorf("%s query does not select level: %s", name, doc)
		}
	}
	q := queryStub(t, map[string]any{
		"states": []map[string]any{
			{"id": "s1", "name": "queued", "turn": "computer", "level": 3},
			{"id": "s2", "name": "other", "turn": "computer", "level": nil},
		},
		"transitions": []map[string]any{},
	})
	for _, tmpl := range []string{"", "tpl-1"} {
		g, err := FetchGraph(context.Background(), q, "bugs", tmpl)
		if err != nil {
			t.Fatalf("FetchGraph(%q): %v", tmpl, err)
		}
		if got := g.States["s1"].Level; got != 3 {
			t.Errorf("template %q: s1 Level = %d, want 3", tmpl, got)
		}
		if got := g.States["s2"].Level; got != 0 {
			t.Errorf("template %q: s2 Level = %d, want 0", tmpl, got)
		}
		if got := BindingOf(g.States["s1"]).Level; got != 3 {
			t.Errorf("BindingOf Level = %d, want 3", got)
		}
	}
}

// TestFetchStatesFallsBackWithoutLevel pins the old-server path: a server
// whose error names level is asked again without the field, and the graph
// loads with Level 0.
func TestFetchStatesFallsBackWithoutLevel(t *testing.T) {
	inner := queryStub(t, map[string]any{
		"states":      []map[string]any{{"id": "s1", "name": "queued", "turn": "computer"}},
		"transitions": []map[string]any{},
	})
	for _, tmpl := range []string{"", "tpl-1"} {
		var stateDocs []string
		q := func(ctx context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
			if strings.Contains(doc, "workflowStates") {
				stateDocs = append(stateDocs, doc)
				if strings.Contains(doc, " level ") {
					return json.Marshal(map[string]any{"errors": []map[string]any{
						{"message": `Cannot query field "level" on type "WorkflowStates"`}}})
				}
			}
			return inner(ctx, doc, vars)
		}
		g, err := FetchGraph(context.Background(), q, "bugs", tmpl)
		if err != nil {
			t.Fatalf("FetchGraph(%q): %v", tmpl, err)
		}
		if len(stateDocs) != 2 {
			t.Fatalf("template %q: states queried %d times, want 2 (with level, then without)", tmpl, len(stateDocs))
		}
		if strings.Contains(stateDocs[1], "level") {
			t.Errorf("fallback still selects level: %s", stateDocs[1])
		}
		st, ok := g.States["s1"]
		if !ok || st.Level != 0 {
			t.Errorf("template %q: state = %+v, want loaded with Level 0", tmpl, st)
		}
	}
	// An unrelated error is not retried.
	calls := 0
	q := func(context.Context, string, map[string]any) (json.RawMessage, error) {
		calls++
		return nil, context.DeadlineExceeded
	}
	if _, err := FetchGraph(context.Background(), q, "bugs", ""); err == nil || calls != 1 {
		t.Errorf("unrelated error: err=%v calls=%d, want error after one call", err, calls)
	}
}

// TestSetStateBinding_Level pins the level patch: 1 to 4 sends an int,
// ClearLevel sends null, and neither leaves level out.
func TestSetStateBinding_Level(t *testing.T) {
	send := func(b StateBinding) map[string]any {
		var vars map[string]any
		q := func(_ context.Context, _ string, v map[string]any) (json.RawMessage, error) {
			vars = v
			return json.Marshal(map[string]any{"data": map[string]any{"updateWorkflowStates": map[string]any{"id": "s1"}}})
		}
		if err := SetStateBinding(context.Background(), q, "s1", b); err != nil {
			t.Fatal(err)
		}
		in, _ := vars["in"].(map[string]any)
		return in
	}
	if in := send(StateBinding{Level: 2}); in["level"] != 2 {
		t.Errorf("level 2: input = %v", in)
	}
	in := send(StateBinding{ClearLevel: true})
	if v, ok := in["level"]; !ok || v != nil {
		t.Errorf("clear: input = %v, want level: null", in)
	}
	if in := send(StateBinding{}); func() bool { _, ok := in["level"]; return ok }() {
		t.Errorf("unset: input = %v, want no level", in)
	}
}
