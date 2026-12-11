package workflowgraph

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func findingKinds(fs []Finding) map[string]int {
	out := map[string]int{}
	for _, f := range fs {
		out[f.Kind]++
	}
	return out
}

func TestLintGraph_UnboundHandler(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{
		"s1": {ID: "s1", Name: "queued", Category: "in_progress", Kind: "plugin", Turn: "computer"},
		"s2": {ID: "s2", Name: "done", Category: "done", Kind: "human", Turn: "human"},
	}, Edges: []Transition{
		{ID: "t1", From: "queued", To: "done", Name: "Finish", Roles: []string{"kind:human"}},
	}}
	got := findingKinds(LintGraph(g, map[string]bool{}))
	if got[FindingUnboundHandler] != 1 {
		t.Fatalf("kinds = %v, want one unbound-handler", got)
	}
}

func TestLintGraph_TerminalAndHumanExempt(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{
		"s1": {ID: "s1", Name: "auto_resolved", Category: "done", Kind: "plugin", Turn: "computer"},
		"s2": {ID: "s2", Name: "detected", Category: "open", Kind: "human", Turn: "human"},
	}, Edges: []Transition{}}
	for _, f := range LintGraph(g, map[string]bool{}) {
		if f.Kind == FindingUnboundHandler {
			t.Fatalf("exempt state flagged: %+v", f)
		}
	}
}

func TestLintGraph_UnregisteredHandler(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{
		"s1": {ID: "s1", Name: "confirmed", Category: "in_progress", Kind: "plugin", Turn: "computer", Handler: "mci.bugs.fix",
			Outcomes: map[string]string{"proposed": "s2"}},
		"s2": {ID: "s2", Name: "fix_proposed", Category: "open", Kind: "human", Turn: "human"},
	}, Edges: []Transition{
		{ID: "t1", From: "confirmed", To: "fix_proposed", Name: "Propose", Roles: []string{"kind:plugin"}, Guard: `v1:{}`},
		{ID: "t2", From: "confirmed", To: "fix_proposed", Name: "Cancel", Roles: []string{"kind:human"}},
	}}
	if got := findingKinds(LintGraph(g, map[string]bool{"mci": true})); got[FindingUnregisteredHandler] != 0 {
		t.Fatalf("live plugin flagged: %v", got)
	}
	if got := findingKinds(LintGraph(g, map[string]bool{})); got[FindingUnregisteredHandler] != 1 {
		t.Fatalf("absent plugin not flagged: %v", got)
	}
	if got := findingKinds(LintGraph(g, nil)); got[FindingUnregisteredHandler] != 0 {
		t.Fatalf("unknown presence must skip the check: %v", got)
	}
}

func TestLintGraph_ExitShape(t *testing.T) {
	g := Graph{Kind: "t", States: map[string]State{
		"s1": {ID: "s1", Name: "processing", Category: "in_progress", Kind: "plugin", Turn: "computer",
			Handler: "mci.tasks.execute", Outcomes: map[string]string{"ready": "s2", "stale": "s3"}},
		"s2": {ID: "s2", Name: "needs_verification", Category: "open", Kind: "human", Turn: "human"},
		"s3": {ID: "s3", Name: "open", Category: "open", Kind: "human", Turn: "human"},
	}, Edges: []Transition{
		{ID: "t1", From: "processing", To: "needs_verification", Name: "Ready", Roles: []string{"kind:plugin"}, Guard: `v1:{}`},
		{ID: "t2", From: "processing", To: "needs_verification", Name: "Claim", Roles: []string{"kind:plugin"}, Guard: `v1:{}`},
	}}
	got := findingKinds(LintGraph(g, map[string]bool{"mci": true}))
	if got[FindingMissingCancel] != 1 {
		t.Errorf("missing human exit not flagged: %v", got)
	}
	if got[FindingOutcomeMismatch] != 1 {
		t.Errorf("stale outcome target not flagged: %v", got)
	}
}

func TestLintGraph_UnguardedPluginMove(t *testing.T) {
	g := Graph{Kind: "t", States: map[string]State{
		"s1": {ID: "s1", Name: "a", Category: "open", Kind: "human", Turn: "human"},
		"s2": {ID: "s2", Name: "b", Category: "done", Kind: "human", Turn: "human"},
	}, Edges: []Transition{
		{ID: "t1", From: "a", To: "b", Name: "Auto", Roles: []string{"kind:plugin"}},
		{ID: "t2", From: "a", To: "b", Name: "Manual", Roles: []string{"kind:human"}},
	}}
	var advisory, total int
	for _, f := range LintGraph(g, nil) {
		total++
		if f.Kind == FindingUnguardedMove && f.Advisory {
			advisory++
		}
	}
	if advisory != 1 || total != 1 {
		t.Fatalf("want exactly the plugin move flagged, got %v", LintGraph(g, nil))
	}
}

func TestValidateStateBinding_Blocks(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{
		"s1": {ID: "s1", Name: "confirmed", Category: "in_progress", Kind: "plugin", Turn: "computer", Handler: "mci.bugs.fix"},
		"s2": {ID: "s2", Name: "fix_proposed", Category: "open", Kind: "human", Turn: "human"},
	}, Edges: []Transition{
		{ID: "t1", From: "confirmed", To: "fix_proposed", Name: "Propose", Roles: []string{"kind:plugin"}},
	}}
	blocks, _ := ValidateStateBinding(g, "s1", StateBinding{})
	if len(blocks) == 0 {
		t.Fatal("clearing a bound handler must block")
	}
	blocks, _ = ValidateStateBinding(g, "s1", StateBinding{Handler: "mci.bugs.fix", Outcomes: map[string]string{"x": "nope"}})
	if len(blocks) == 0 {
		t.Fatal("unknown outcome target must block")
	}
	blocks, _ = ValidateStateBinding(g, "nope", StateBinding{Handler: "h"})
	if len(blocks) == 0 {
		t.Fatal("unknown state must block")
	}
}

func TestValidateStateBinding_Warns(t *testing.T) {
	g := Graph{Kind: "bugs", States: map[string]State{
		"s1": {ID: "s1", Name: "confirmed", Category: "in_progress", Kind: "plugin", Turn: "computer", Handler: "mci.bugs.fix"},
		"s2": {ID: "s2", Name: "fix_proposed", Category: "open", Kind: "human", Turn: "human"},
	}, Edges: []Transition{
		{ID: "t1", From: "confirmed", To: "fix_proposed", Name: "Propose", Roles: []string{"kind:plugin"}, Guard: `v1:{}`},
	}}
	blocks, warns := ValidateStateBinding(g, "s1", StateBinding{Handler: "mci.bugs.fix", Outcomes: map[string]string{"proposed": "s2"}})
	if len(blocks) != 0 {
		t.Fatalf("valid save blocked: %v", blocks)
	}
	if len(warns) == 0 {
		t.Fatal("missing human exit should warn on a valid save")
	}
}

func TestFindingsSummary_Counts(t *testing.T) {
	if got := FindingsSummary(nil); got != "no findings" {
		t.Errorf("empty = %q", got)
	}
	fs := []Finding{
		{Kind: FindingUnboundHandler}, {Kind: FindingUnregisteredHandler},
		{Kind: FindingMissingCancel},
		{Kind: FindingUnguardedMove}, {Kind: FindingUnguardedMove},
	}
	if got := FindingsSummary(fs); got != "2 errors · 1 warning · 2 unguarded moves" {
		t.Errorf("summary = %q", got)
	}
}

func TestFetchPluginPresence_Liveness(t *testing.T) {
	q := func(_ context.Context, doc string, _ map[string]any) (json.RawMessage, error) {
		if !strings.Contains(doc, "plugins") {
			t.Fatalf("doc = %q, want the registrations query", doc)
		}
		return json.Marshal(map[string]any{"data": map[string]any{"plugins": []map[string]any{
			{"name": "mci", "connected": true, "status": "ready", "lastSeenAt": ""},
			{"name": "dead", "connected": false, "status": "ready", "lastSeenAt": ""},
		}}})
	}
	got, err := FetchPluginPresence(context.Background(), q)
	if err != nil {
		t.Fatalf("FetchPluginPresence: %v", err)
	}
	if !got["mci"] || got["dead"] {
		t.Fatalf("presence = %v", got)
	}
}

func TestFetchPluginPresence_QueryFailure(t *testing.T) {
	if _, err := FetchPluginPresence(context.Background(), errQuery); err == nil {
		t.Fatal("a failed query must error so the caller skips the check")
	}
}

func TestClearStateBinding_ZeroesPolicy(t *testing.T) {
	var vars map[string]any
	q := func(_ context.Context, _ string, v map[string]any) (json.RawMessage, error) {
		vars = v
		return json.Marshal(map[string]any{"data": map[string]any{"updateWorkflowStates": map[string]any{"id": "st-1"}}})
	}
	if err := ClearStateBinding(context.Background(), q, "st-1"); err != nil {
		t.Fatalf("ClearStateBinding: %v", err)
	}
	in, _ := vars["in"].(map[string]any)
	if in["handler"] != "" {
		t.Errorf("handler = %v, want empty so converge re-seeds", in["handler"])
	}
	if routes, _ := in["outcomeRoutes"].(map[string]string); len(routes) != 0 {
		t.Errorf("outcomeRoutes = %v, want empty", in["outcomeRoutes"])
	}
}
