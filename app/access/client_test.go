package access

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type stubServer struct {
	t *testing.T

	mu      sync.Mutex
	queries []string
	vars    []map[string]any

	groups      []map[string]any
	memberships []map[string]any
	users       []map[string]any
	roles       []map[string]any
	denies      []map[string]any
	signupRules []map[string]any
	identities  []map[string]any
	apiKeys     []map[string]any
	grants      []map[string]any
	clients     []map[string]any
	refusal     string
	refuseOn    string
	refuseExtra map[string]string
}

func newStub(t *testing.T) (*stubServer, *Client) {
	t.Helper()
	s := &stubServer{t: t}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.Unmarshal(body, &req)
		s.mu.Lock()
		s.queries = append(s.queries, req.Query)
		s.vars = append(s.vars, req.Variables)
		refusal := s.refusal
		if refusal == "" && s.refuseOn != "" && strings.Contains(req.Query, s.refuseOn) {
			refusal = "server refused " + s.refuseOn
		}
		for k, v := range s.refuseExtra {
			if refusal == "" && strings.Contains(req.Query, k) {
				refusal = v
			}
		}
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if refusal != "" {
			_ = json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]any{{"message": refusal}}})
			return
		}
		q := req.Query
		switch {
		case strings.Contains(q, "createMemberships"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createMemberships": map[string]any{"id": "m-new"}}})
		case strings.Contains(q, "createSignupRules"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createSignupRules": map[string]any{"id": "sr-new"}}})
		case strings.Contains(q, "updateSignupRules"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"updateSignupRules": map[string]any{"id": "sr-new"}}})
		case strings.Contains(q, "deleteMemberships"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"deleteMemberships": true}})
		case strings.Contains(q, "updateUsers"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"updateUsers": map[string]any{"id": "u1"}}})
		case strings.Contains(q, "deleteApiKeys"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"deleteApiKeys": true}})
		case strings.Contains(q, "oAuthIdentities("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"oAuthIdentities": s.identities}})
		case strings.Contains(q, "apiKeys("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"apiKeys": s.apiKeys}})
		case strings.Contains(q, "oAuthGrants("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"oAuthGrants": s.grants}})
		case strings.Contains(q, "oAuthClients("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"oAuthClients": s.clients}})
		case strings.Contains(q, "signupRules("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"signupRules": s.signupRules}})
		case strings.Contains(q, "memberships("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"memberships": s.memberships}})
		case strings.Contains(q, "users("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"users": s.users}})
		case strings.Contains(q, "groupRoles("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"groupRoles": s.roles}})
		case strings.Contains(q, "rolePermissions("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"rolePermissions": s.denies}})
		case strings.Contains(q, "groups"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"groups": s.groups}})
		default:
			t.Errorf("unexpected query: %s", q)
		}
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL+"/query", "token-1")
	if err != nil {
		t.Fatal(err)
	}
	return s, c
}

func TestClientListGroupsLeavesOutPersonal(t *testing.T) {
	s, c := newStub(t)
	s.groups = []map[string]any{
		{"id": "sys", "name": "System", "path": "system", "kind": "system"},
		{"id": "acme", "name": "Acme", "path": "system.acme", "kind": "user"},
		{"id": "p1", "name": "Ada", "path": "system.acme.ada", "kind": "personal"},
	}
	groups, err := c.ListGroups(context.Background())
	if err != nil {
		t.Fatalf("ListGroups: %v", err)
	}
	if len(groups) != 2 || groups[0].Path != "system" || groups[1].Path != "system.acme" {
		t.Fatalf("groups = %+v, want system and system.acme only", groups)
	}
}

func TestClientListMembershipsResolvesUserRoleGroupAndDeny(t *testing.T) {
	s, c := newStub(t)
	s.memberships = []map[string]any{
		{"id": "m1", "userId": "u1", "groupId": "sales", "groupRoleId": "r1", "origin": "connection:entra"},
		{"id": "m2", "userId": "u2", "groupId": "sales", "groupRoleId": "r2", "origin": nil},
	}
	s.users = []map[string]any{
		{"id": "u1", "name": "Ada", "email": "ada@acme.test", "kind": "human", "disabled": false},
		{"id": "u2", "name": "Build", "email": "", "kind": "service", "disabled": true},
	}
	s.roles = []map[string]any{
		{"id": "r1", "groupId": "sales", "name": "admin", "origin": "exception"},
		{"id": "r2", "groupId": "sales", "name": "viewer", "origin": nil},
	}
	s.denies = []map[string]any{{"groupRoleId": "r2"}}
	s.groups = []map[string]any{{"id": "sales", "name": "Sales", "path": "system.acme.sales"}}

	members, err := c.ListMemberships(context.Background(), []string{"sales"})
	if err != nil {
		t.Fatalf("ListMemberships: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("members = %+v, want 2", members)
	}
	m1, m2 := members[0], members[1]
	if m1.Name != "Ada" || m1.Email != "ada@acme.test" || m1.Kind != "human" || m1.Disabled {
		t.Errorf("m1 user = %+v", m1)
	}
	if m1.RoleName != "admin" || !m1.RoleException || m1.RoleDenies {
		t.Errorf("m1 role = %+v, want exception without deny", m1)
	}
	if m1.GroupName != "Sales" || m1.GroupPath != "system.acme.sales" || m1.Origin != "connection:entra" {
		t.Errorf("m1 group/origin = %+v", m1)
	}
	if m2.RoleException || !m2.RoleDenies || !m2.Disabled || m2.Kind != "service" {
		t.Errorf("m2 = %+v, want non-exception deny-role disabled service", m2)
	}
}

func TestClientDeleteMembershipAndRefusal(t *testing.T) {
	s, c := newStub(t)
	if err := c.DeleteMembership(context.Background(), "m1"); err != nil {
		t.Fatalf("DeleteMembership: %v", err)
	}
	if len(s.vars) == 0 || s.vars[len(s.vars)-1]["id"] != "m1" {
		t.Fatalf("delete vars = %v, want id m1", s.vars)
	}
	s.refusal = "not allowed to remove this membership"
	err := c.DeleteMembership(context.Background(), "m1")
	if err == nil || err.Error() != s.refusal {
		t.Fatalf("refusal = %v, want %q", err, s.refusal)
	}
}

func TestClientApplySendsStepMutationsAndSkipsNoOps(t *testing.T) {
	s, c := newStub(t)
	sales := Group{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"}
	in := PlanInput{
		Entries: []Entry{
			{Address: "lee@acme.example"},
			{Address: "ada@acme.example"},
			{Address: "bea@acme.example"},
			{Address: "carl@blocked.example"},
			{Domain: "acme.example"},
		},
		Group:    sales,
		RoleID:   "r-ed",
		RoleName: "editor",
		Accounts: []Account{
			{ID: "u1", Name: "Lee", Email: "lee@acme.example"},
			{ID: "u2", Name: "Ada", Email: "ada@acme.example"},
		},
		Memberships: []Member{{UserID: "u2", GroupID: "sales", RoleID: "r-ed", RoleName: "editor"}},
		Groups:      testGroups,
		Rules: []SignupRule{
			{ID: "d1", GroupID: "acme", Domain: "blocked.example", Effect: "deny"},
		},
	}
	steps := PlanAdd(in)
	wantKinds := []StepKind{StepMembership, StepAlreadyMember, StepInvite, StepBlocked, StepDomainRule}
	if len(steps) != len(wantKinds) {
		t.Fatalf("PlanAdd = %+v, want %d steps", steps, len(wantKinds))
	}
	for i, want := range wantKinds {
		if steps[i].Kind != want {
			t.Fatalf("step %d kind = %q, want %q", i, steps[i].Kind, want)
		}
	}

	done, err := c.Apply(context.Background(), steps)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(done) != 3 {
		t.Fatalf("done = %+v, want membership, invite and domain rule only", done)
	}
	s.mu.Lock()
	queries := append([]string(nil), s.queries...)
	s.mu.Unlock()
	if len(queries) != 3 {
		t.Fatalf("sent %d mutations, want 3: %v", len(queries), queries)
	}
	if !strings.Contains(queries[0], "createMemberships") ||
		!strings.Contains(queries[0], `"u1"`) || !strings.Contains(queries[0], `"sales"`) || !strings.Contains(queries[0], `"r-ed"`) {
		t.Errorf("membership mutation = %s", queries[0])
	}
	if !strings.Contains(queries[1], "createSignupRules") ||
		!strings.Contains(queries[1], `"bea@acme.example"`) ||
		!strings.Contains(queries[1], `effect: "allow"`) || !strings.Contains(queries[1], `"r-ed"`) {
		t.Errorf("invite mutation = %s", queries[1])
	}
	if !strings.Contains(queries[2], "createSignupRules") ||
		!strings.Contains(queries[2], `"acme.example"`) ||
		!strings.Contains(queries[2], `effect: "allow"`) || !strings.Contains(queries[2], `"r-ed"`) {
		t.Errorf("domain mutation = %s", queries[2])
	}
	for _, q := range queries {
		if strings.Contains(q, "u2") || strings.Contains(q, "carl@blocked.example") {
			t.Errorf("no-op entry produced a mutation: %s", q)
		}
	}
}

func TestClientApplyUpdatesExistingAllowRule(t *testing.T) {
	s, c := newStub(t)
	sales := Group{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"}
	steps := PlanAdd(PlanInput{
		Entries:  []Entry{{Address: "bea@acme.example"}},
		Group:    sales,
		RoleID:   "r-ed",
		RoleName: "editor",
		Rules: []SignupRule{
			{ID: "rule-1", GroupID: "sales", Domain: "bea@acme.example", Effect: "allow", RoleID: "r-view", RoleName: "viewer"},
		},
	})
	if len(steps) != 1 || steps[0].RuleID != "rule-1" {
		t.Fatalf("plan = %+v, want update of rule-1", steps)
	}
	if _, err := c.Apply(context.Background(), steps); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	s.mu.Lock()
	queries := append([]string(nil), s.queries...)
	s.mu.Unlock()
	if len(queries) != 1 || !strings.Contains(queries[0], "updateSignupRules") ||
		!strings.Contains(queries[0], `"rule-1"`) || !strings.Contains(queries[0], `"r-ed"`) {
		t.Fatalf("queries = %v, want one updateSignupRules of rule-1 to r-ed", queries)
	}
	if strings.Contains(queries[0], "createSignupRules") {
		t.Errorf("existing rule was created again: %s", queries[0])
	}
}

func TestClientApplyRefusalNamesEntryAndKeepsDone(t *testing.T) {
	s, c := newStub(t)
	sales := Group{ID: "sales", Name: "Sales", Path: "system.acme.sales", Kind: "user"}
	steps := PlanAdd(PlanInput{
		Entries: []Entry{
			{Address: "lee@acme.example"},
			{Address: "bea@acme.example"},
		},
		Group:    sales,
		RoleID:   "r-ed",
		RoleName: "editor",
		Accounts: []Account{{ID: "u1", Name: "Lee", Email: "lee@acme.example"}},
	})
	s.refuseOn = "createSignupRules"
	done, err := c.Apply(context.Background(), steps)
	if err == nil {
		t.Fatal("Apply succeeded, want server refusal")
	}
	if !strings.Contains(err.Error(), "bea@acme.example") || !strings.Contains(err.Error(), "server refused createSignupRules") {
		t.Errorf("error = %q, want the entry and the server's reason", err)
	}
	if len(done) != 1 || done[0].Kind != StepMembership {
		t.Fatalf("done = %+v, want the membership written before the refusal", done)
	}
}

func TestClientFindAccountsAndListSignupRules(t *testing.T) {
	s, c := newStub(t)
	s.users = []map[string]any{
		{"id": "u1", "name": "Lee", "email": "lee@acme.example", "kind": "human"},
	}
	s.signupRules = []map[string]any{
		{"id": "sr1", "groupId": "sales", "domain": "acme.example", "effect": "allow", "roleId": "r-ed"},
		{"id": "sr2", "groupId": nil, "domain": "*", "effect": "deny", "roleId": nil},
	}
	s.roles = []map[string]any{
		{"id": "r-ed", "name": "editor"},
	}

	accounts, err := c.FindAccounts(context.Background(), []string{"lee@acme.example"})
	if err != nil {
		t.Fatalf("FindAccounts: %v", err)
	}
	if len(accounts) != 1 || accounts[0].ID != "u1" || accounts[0].Name != "Lee" || accounts[0].Email != "lee@acme.example" {
		t.Fatalf("accounts = %+v, want u1 Lee", accounts)
	}

	rules, err := c.ListSignupRules(context.Background(), []string{"sales"})
	if err != nil {
		t.Fatalf("ListSignupRules: %v", err)
	}
	if len(rules) != 2 {
		t.Fatalf("rules = %+v, want 2", rules)
	}
	if rules[0].ID != "sr2" || rules[0].Effect != "deny" || rules[0].GroupID != "" {
		t.Errorf("global rule = %+v", rules[0])
	}
	if rules[1].ID != "sr1" || rules[1].RoleID != "r-ed" || rules[1].RoleName != "editor" {
		t.Errorf("sales rule = %+v, want role name resolved", rules[1])
	}
}

func TestClientPersonRefusesKeysAndGrants(t *testing.T) {
	s, c := newStub(t)
	s.users = []map[string]any{
		{"id": "u1", "name": "Ada", "email": "ada@acme.test", "kind": "human", "disabled": false, "createdAt": "2026-01-01T00:00:00Z"},
	}
	s.memberships = []map[string]any{
		{"id": "m1", "userId": "u1", "groupId": "sales", "groupRoleId": "r1", "origin": nil},
	}
	s.roles = []map[string]any{{"id": "r1", "name": "editor"}}
	s.groups = []map[string]any{{"id": "sales", "name": "Sales", "path": "system.acme.sales"}}
	s.identities = []map[string]any{{"provider": "google", "createdAt": "2026-01-02T00:00:00Z"}}
	s.refuseExtra = map[string]string{
		"apiKeys(":     "apiKeys not available",
		"oAuthGrants(": "oAuthGrants not available",
	}
	p, err := c.Person(context.Background(), "u1")
	if err != nil {
		t.Fatalf("Person: %v", err)
	}
	if p.Name != "Ada" || p.Email != "ada@acme.test" || p.Kind != "human" || p.Disabled || p.Created == "" {
		t.Errorf("account = %+v", p)
	}
	if len(p.Memberships) != 1 || p.Memberships[0].GroupName != "Sales" || p.Memberships[0].RoleName != "editor" {
		t.Errorf("memberships = %+v", p.Memberships)
	}
	if !p.IdentitiesAvailable || len(p.Identities) != 1 || p.Identities[0].Provider != "google" {
		t.Errorf("identities = %+v available=%v", p.Identities, p.IdentitiesAvailable)
	}
	if p.KeysAvailable {
		t.Error("KeysAvailable = true, want false when apiKeys refused")
	}
	if p.GrantsAvailable {
		t.Error("GrantsAvailable = true, want false when oAuthGrants refused")
	}
	for _, q := range s.queries {
		for _, bad := range []string{"keyHash", "refreshHash", "codeHash"} {
			if strings.Contains(q, bad) {
				t.Errorf("query selects forbidden field %s: %s", bad, q)
			}
		}
	}
}

func TestClientSetDisabledAndRevokeKey(t *testing.T) {
	s, c := newStub(t)
	if err := c.SetDisabled(context.Background(), "u1", true); err != nil {
		t.Fatalf("SetDisabled: %v", err)
	}
	if len(s.vars) == 0 || s.vars[len(s.vars)-1]["id"] != "u1" || s.vars[len(s.vars)-1]["disabled"] != true {
		t.Fatalf("updateUsers vars = %v, want id u1 disabled true", s.vars)
	}
	if err := c.RevokeKey(context.Background(), "k1"); err != nil {
		t.Fatalf("RevokeKey: %v", err)
	}
	if len(s.vars) == 0 || s.vars[len(s.vars)-1]["id"] != "k1" {
		t.Fatalf("deleteApiKeys vars = %v, want id k1", s.vars)
	}
}
