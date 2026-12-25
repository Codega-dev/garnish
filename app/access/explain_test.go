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
			"verdict": "yes", "reason": "allowed", "anchored_at": "system.acme.sales",
			"rows":  map[string]any{"scoped": true, "visible": true, "through_role": "editor", "through_group_path": "system.acme.sales"},
			"roles": []map[string]any{{"role_id": "r1", "role_name": "editor", "group_id": "sales", "group_path": "system.acme.sales", "origin": "", "reaches": true}},
			"rules": []map[string]any{{"role_id": "r1", "role_name": "editor", "group_path": "system.acme.sales", "effect": "allow", "conditional": false}},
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
	if e.Verdict != "yes" || e.Reason != "allowed" || e.AnchoredAt != "system.acme.sales" {
		t.Fatalf("decoded header = %+v", e)
	}
	if !e.Rows.Scoped || !e.Rows.Visible || e.Rows.ThroughRole != "editor" || e.Rows.ThroughGroupPath != "system.acme.sales" {
		t.Fatalf("decoded rows = %+v", e.Rows)
	}
	if len(e.Roles) != 1 || e.Roles[0].RoleName != "editor" || e.Roles[0].GroupPath != "system.acme.sales" || !e.Roles[0].Reaches {
		t.Fatalf("decoded roles = %+v", e.Roles)
	}
	if len(e.Rules) != 1 || e.Rules[0].RoleName != "editor" || e.Rules[0].GroupPath != "system.acme.sales" || e.Rules[0].Effect != "allow" {
		t.Fatalf("decoded rules = %+v", e.Rules)
	}
}

func TestExplainDecodesVerbatimOmniJSON(t *testing.T) {
	const body = `{"verdict":"depends","reason":"depends_on_row","anchored_at":"system.acme.sales","roles":[{"role_id":"r1","role_name":"editor","group_id":"sales","group_path":"system.acme.sales","origin":"","reaches":true}],"rules":[{"role_id":"r1","role_name":"editor","group_path":"system.acme.sales","effect":"allow","conditional":true}],"rows":{"scoped":true,"visible":true,"through_role":"editor","through_group_path":"system.acme.sales"}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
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
	if e.Verdict != "depends" || e.Reason != "depends_on_row" || e.AnchoredAt != "system.acme.sales" {
		t.Fatalf("header = %+v", e)
	}
	if len(e.Roles) != 1 {
		t.Fatalf("roles = %+v", e.Roles)
	}
	role := e.Roles[0]
	if role.RoleID != "r1" || role.RoleName != "editor" || role.GroupID != "sales" || role.GroupPath != "system.acme.sales" || role.Origin != "" || !role.Reaches {
		t.Fatalf("role = %+v", role)
	}
	if len(e.Rules) != 1 {
		t.Fatalf("rules = %+v", e.Rules)
	}
	rule := e.Rules[0]
	if rule.RoleID != "r1" || rule.RoleName != "editor" || rule.GroupPath != "system.acme.sales" || rule.Effect != "allow" || !rule.Conditional {
		t.Fatalf("rule = %+v", rule)
	}
	if !e.Rows.Scoped || !e.Rows.Visible || e.Rows.ThroughRole != "editor" || e.Rows.ThroughGroupPath != "system.acme.sales" {
		t.Fatalf("rows = %+v", e.Rows)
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
	groupNameFor := func(path string) string {
		switch path {
		case "system.acme.sales":
			return "Sales"
		case "system.acme":
			return "Acme"
		}
		return ""
	}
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
			name: "yes", e: Explanation{Verdict: "yes", Reason: "allowed", AnchoredAt: "system.acme.sales",
				Rows:  ExplainRows{Scoped: true, Visible: true, ThroughRole: "editor", ThroughGroupPath: "system.acme.sales"},
				Roles: []ExplainRole{{RoleID: "r1", RoleName: "editor", GroupID: "sales", GroupPath: "system.acme.sales", Reaches: true}},
				Rules: []ExplainRule{{RoleID: "r1", RoleName: "editor", GroupPath: "system.acme.sales", Effect: "allow"}}},
			verbName: "Lee", resource: "invoices", action: "write", group: "Sales",
			verdict: "Yes. Lee can edit invoices in Sales.",
			steps: []ExplainStep{
				{Title: "Roles Lee holds", Lines: []string{"editor, held at Sales"}},
				{Title: "Rules about edit invoices", Lines: []string{"Allow, from editor"}},
				{Title: "Rows in Sales", Lines: []string{"Sees rows in Sales through editor at Sales."}},
			},
		},
		{
			name: "deny_rule", e: Explanation{Verdict: "no", Reason: "deny_rule", AnchoredAt: "system.acme.sales",
				Rows:  ExplainRows{Scoped: true, Visible: false},
				Roles: []ExplainRole{{RoleID: "r1", RoleName: "editor", GroupID: "sales", GroupPath: "system.acme.sales", Reaches: true}},
				Rules: []ExplainRule{{RoleID: "r1", RoleName: "editor", GroupPath: "system.acme.sales", Effect: "allow"}, {RoleID: "r2", RoleName: "auditor", GroupPath: "system.acme.sales", Effect: "deny"}}},
			verbName: "Sam", resource: "invoices", action: "write", group: "Sales",
			verdict: "No. Sam cannot edit invoices in Sales: a deny rule wins.",
			steps: []ExplainStep{
				{Title: "Roles Sam holds", Lines: []string{"editor, held at Sales"}},
				{Title: "Rules about edit invoices", Lines: []string{"Allow, from editor", "Deny, from auditor", "A deny wins over an allow, wherever each role is held."}},
				{Title: "Rows in Sales", Lines: []string{"Holds no role at Sales or above it, so rows there do not exist for Sam."}},
			},
		},
		{
			name: "no_rule", e: Explanation{Verdict: "no", Reason: "no_rule", Rows: ExplainRows{Scoped: true, Visible: false}},
			verbName: "Sam", resource: "invoices", action: "write", group: "Sales",
			verdict: "No. Sam cannot edit invoices in Sales: no rule allows it.",
			steps: []ExplainStep{
				{Title: "Roles Sam holds", Lines: []string{"Holds no role in any group."}},
				{Title: "Rules about edit invoices", Lines: []string{"No rule matches. Nothing is allowed unless a rule allows it."}},
				{Title: "Rows in Sales", Lines: []string{"Holds no role at Sales or above it, so rows there do not exist for Sam."}},
			},
		},
		{
			name: "rows_out_of_reach", e: Explanation{Verdict: "no", Reason: "rows_out_of_reach", Rows: ExplainRows{Scoped: true, Visible: false},
				Roles: []ExplainRole{{RoleID: "r1", RoleName: "viewer", GroupID: "acme", GroupPath: "system.acme", Reaches: false}}},
			verbName: "Sam", resource: "invoices", action: "write", group: "Sales",
			verdict: "No. Sam cannot edit invoices in Sales: the rows are out of reach.",
			steps: []ExplainStep{
				{Title: "Roles Sam holds", Lines: []string{"viewer, held at Acme (does not count for this)"}},
				{Title: "Rules about edit invoices", Lines: []string{"No rule matches. Nothing is allowed unless a rule allows it."}},
				{Title: "Rows in Sales", Lines: []string{"Holds no role at Sales or above it, so rows there do not exist for Sam."}},
			},
		},
		{
			name: "account_disabled", e: Explanation{Verdict: "no", Reason: "account_disabled", Rows: ExplainRows{Scoped: true, Visible: false}},
			verbName: "Sam", resource: "invoices", action: "write", group: "Sales",
			verdict: "No. Sam cannot edit invoices in Sales: the account is disabled.",
			steps: []ExplainStep{
				{Title: "Roles Sam holds", Lines: []string{"Holds no role in any group."}},
				{Title: "Rules about edit invoices", Lines: []string{"No rule matches. Nothing is allowed unless a rule allows it."}},
				{Title: "Rows in Sales", Lines: []string{"Holds no role at Sales or above it, so rows there do not exist for Sam."}},
			},
		},
		{
			name: "depends", e: Explanation{Verdict: "depends", Reason: "depends_on_row", AnchoredAt: "system.acme.sales",
				Rows:  ExplainRows{Scoped: true, Visible: true, ThroughRole: "editor", ThroughGroupPath: "system.acme.sales"},
				Roles: []ExplainRole{{RoleID: "r1", RoleName: "editor", GroupID: "sales", GroupPath: "system.acme.sales", Reaches: true}},
				Rules: []ExplainRule{{RoleID: "r1", RoleName: "editor", GroupPath: "system.acme.sales", Effect: "allow", Conditional: true}}},
			verbName: "Sam", resource: "invoices", action: "write", group: "Sales",
			verdict: "It depends on the row. Sam can edit some invoices in Sales.",
			steps: []ExplainStep{
				{Title: "Roles Sam holds", Lines: []string{"editor, held at Sales"}},
				{Title: "Rules about edit invoices", Lines: []string{"Allow, from editor (only for some rows)"}},
				{Title: "Rows in Sales", Lines: []string{"Sees rows in Sales through editor at Sales."}},
			},
		},
		{
			name: "unscoped", e: Explanation{Verdict: "yes", Reason: "allowed"},
			verbName: "Lee", resource: "settings", action: "read", group: "Sales",
			verdict: "Yes. Lee can view settings in Sales.",
			steps: []ExplainStep{
				{Title: "Roles Lee holds", Lines: []string{"Holds no role in any group."}},
				{Title: "Rules about view settings", Lines: []string{"No rule matches. Nothing is allowed unless a rule allows it."}},
				{Title: "Rows in Sales", Lines: []string{"This is not split by group."}},
			},
		},
		{
			name: "unknown group path falls back to last segment", e: Explanation{Verdict: "yes", Reason: "allowed",
				Rows:  ExplainRows{Scoped: true, Visible: true, ThroughRole: "editor", ThroughGroupPath: "system.other.mystery"},
				Roles: []ExplainRole{{RoleID: "r1", RoleName: "editor", GroupID: "mystery", GroupPath: "system.other.mystery", Reaches: true}}},
			verbName: "Lee", resource: "invoices", action: "write", group: "Sales",
			verdict: "Yes. Lee can edit invoices in Sales.",
			steps: []ExplainStep{
				{Title: "Roles Lee holds", Lines: []string{"editor, held at mystery"}},
				{Title: "Rules about edit invoices", Lines: []string{"No rule matches. Nothing is allowed unless a rule allows it."}},
				{Title: "Rows in Sales", Lines: []string{"Sees rows in Sales through editor at mystery."}},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, steps := ExplainLines(tc.e, tc.verbName, tc.resource, tc.action, tc.group, groupNameFor)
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
	_, steps := ExplainLines(Explanation{Rules: []ExplainRule{{RoleName: "auditor", Effect: "deny"}}}, "Sam", "invoices", "write", "Sales")
	for _, l := range steps[1].Lines {
		if strings.Contains(l, "A deny wins") {
			t.Fatalf("deny-only step has deny-wins line: %v", steps[1].Lines)
		}
	}
}
