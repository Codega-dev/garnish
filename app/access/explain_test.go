package access

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestExplainPostsAndDecodes(t *testing.T) {
	var mu sync.Mutex
	var gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		gotPath = r.URL.Path
		_ = json.Unmarshal(body, &gotBody)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"verdict": "yes", "why": "", "scoped": true, "rows_in_reach": true,
			"roles": []map[string]any{{"role": "editor", "group": "Sales", "reaches": true}},
			"rules": []map[string]any{{"effect": "allow", "role": "editor", "conditional": false}},
		})
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL+"/query", "token")
	if err != nil {
		t.Fatal(err)
	}
	e, err := c.Explain(context.Background(), "u1", "invoices", "write", "sales")
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if gotPath != "/access/explain" {
		t.Fatalf("path = %q, want /access/explain", gotPath)
	}
	want := map[string]any{"user_id": "u1", "resource": "invoices", "action": "write", "group_id": "sales"}
	if !reflect.DeepEqual(gotBody, want) {
		t.Fatalf("body = %v, want %v", gotBody, want)
	}
	if e.Verdict != "yes" || len(e.Roles) != 1 || !e.Roles[0].Reaches {
		t.Fatalf("decoded = %+v", e)
	}
}

func TestExplainForbiddenReturnsServerSentence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"no access to this group"}`))
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL+"/query", "token")
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Explain(context.Background(), "u1", "invoices", "read", "sales")
	if err == nil || !strings.Contains(err.Error(), "no access to this group") {
		t.Fatalf("err = %v, want server sentence", err)
	}
}

func TestExplainLines(t *testing.T) {
	tests := []struct {
		name     string
		e        Explanation
		verbName string
		resource string
		action   string
		group    string
		verdict  string
		steps    []ExplainStep
	}{
		{
			name: "yes", e: Explanation{Verdict: "yes", Scoped: true, RowsInReach: true,
				Roles: []ExplainRole{{Role: "editor", Group: "Sales", Reaches: true}},
				Rules: []ExplainRule{{Effect: "allow", Role: "editor"}}},
			verbName: "Lee", resource: "invoices", action: "write", group: "Sales",
			verdict: "Yes. Lee can edit invoices in Sales.",
			steps: []ExplainStep{
				{Title: "Roles Lee holds", Lines: []string{"editor, held at Sales"}},
				{Title: "Rules about edit invoices", Lines: []string{"Allow, from editor"}},
				{Title: "Rows in Sales", Lines: []string{"Sees rows in Sales through editor at Sales."}},
			},
		},
		{
			name: "deny_rule", e: Explanation{Verdict: "no", Why: "deny_rule", Scoped: true,
				Roles: []ExplainRole{{Role: "editor", Group: "Sales", Reaches: true}},
				Rules: []ExplainRule{{Effect: "allow", Role: "editor"}, {Effect: "deny", Role: "auditor"}}},
			verbName: "Sam", resource: "invoices", action: "write", group: "Sales",
			verdict: "No. Sam cannot edit invoices in Sales: a deny rule wins.",
			steps: []ExplainStep{
				{Title: "Roles Sam holds", Lines: []string{"editor, held at Sales"}},
				{Title: "Rules about edit invoices", Lines: []string{"Allow, from editor", "Deny, from auditor", "A deny wins over an allow, wherever each role is held."}},
				{Title: "Rows in Sales", Lines: []string{"Holds no role at Sales or above it, so rows there do not exist for Sam."}},
			},
		},
		{
			name: "no_rule", e: Explanation{Verdict: "no", Why: "no_rule", Scoped: true},
			verbName: "Sam", resource: "invoices", action: "write", group: "Sales",
			verdict: "No. Sam cannot edit invoices in Sales: no rule allows it.",
			steps: []ExplainStep{
				{Title: "Roles Sam holds", Lines: []string{"Holds no role in any group."}},
				{Title: "Rules about edit invoices", Lines: []string{"No rule matches. Nothing is allowed unless a rule allows it."}},
				{Title: "Rows in Sales", Lines: []string{"Holds no role at Sales or above it, so rows there do not exist for Sam."}},
			},
		},
		{
			name: "rows_out_of_reach", e: Explanation{Verdict: "no", Why: "rows_out_of_reach", Scoped: true,
				Roles: []ExplainRole{{Role: "viewer", Group: "Acme", Reaches: false}}},
			verbName: "Sam", resource: "invoices", action: "write", group: "Sales",
			verdict: "No. Sam cannot edit invoices in Sales: the rows are out of reach.",
			steps: []ExplainStep{
				{Title: "Roles Sam holds", Lines: []string{"viewer, held at Acme (does not count for this)"}},
				{Title: "Rules about edit invoices", Lines: []string{"No rule matches. Nothing is allowed unless a rule allows it."}},
				{Title: "Rows in Sales", Lines: []string{"Holds no role at Sales or above it, so rows there do not exist for Sam."}},
			},
		},
		{
			name: "account_disabled", e: Explanation{Verdict: "no", Why: "account_disabled", AccountDisabled: true, Scoped: true},
			verbName: "Sam", resource: "invoices", action: "write", group: "Sales",
			verdict: "No. Sam cannot edit invoices in Sales: the account is disabled.",
			steps: []ExplainStep{
				{Title: "Roles Sam holds", Lines: []string{"Holds no role in any group."}},
				{Title: "Rules about edit invoices", Lines: []string{"No rule matches. Nothing is allowed unless a rule allows it."}},
				{Title: "Rows in Sales", Lines: []string{"Holds no role at Sales or above it, so rows there do not exist for Sam."}},
			},
		},
		{
			name: "depends_on_row", e: Explanation{Verdict: "depends_on_row", Scoped: true, RowsInReach: true,
				Roles: []ExplainRole{{Role: "editor", Group: "Sales", Reaches: true}},
				Rules: []ExplainRule{{Effect: "allow", Role: "editor", Conditional: true}}},
			verbName: "Sam", resource: "invoices", action: "write", group: "Sales",
			verdict: "It depends on the row. Sam can edit some invoices in Sales.",
			steps: []ExplainStep{
				{Title: "Roles Sam holds", Lines: []string{"editor, held at Sales"}},
				{Title: "Rules about edit invoices", Lines: []string{"Allow, from editor (only for some rows)"}},
				{Title: "Rows in Sales", Lines: []string{"Sees rows in Sales through editor at Sales."}},
			},
		},
		{
			name: "unscoped", e: Explanation{Verdict: "yes"},
			verbName: "Lee", resource: "settings", action: "read", group: "Sales",
			verdict: "Yes. Lee can view settings in Sales.",
			steps: []ExplainStep{
				{Title: "Roles Lee holds", Lines: []string{"Holds no role in any group."}},
				{Title: "Rules about view settings", Lines: []string{"No rule matches. Nothing is allowed unless a rule allows it."}},
				{Title: "Rows in Sales", Lines: []string{"This is not split by group."}},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, steps := ExplainLines(tc.e, tc.verbName, tc.resource, tc.action, tc.group)
			if got != tc.verdict {
				t.Fatalf("verdict = %q, want %q", got, tc.verdict)
			}
			if !reflect.DeepEqual(steps, tc.steps) {
				t.Fatalf("steps = %+v, want %+v", steps, tc.steps)
			}
		})
	}
}

func TestExplainLinesDenyWinsOnlyWhenBoth(t *testing.T) {
	_, steps := ExplainLines(Explanation{Rules: []ExplainRule{{Effect: "deny", Role: "auditor"}}}, "Sam", "invoices", "write", "Sales")
	for _, l := range steps[1].Lines {
		if strings.Contains(l, "A deny wins") {
			t.Fatalf("deny-only step has deny-wins line: %v", steps[1].Lines)
		}
	}
}
