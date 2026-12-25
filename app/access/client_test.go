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

func TestClientAddPeopleDryRunAndReal(t *testing.T) {
	var mu sync.Mutex
	var bodies []map[string]any
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		mu.Lock()
		bodies = append(bodies, m)
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"written": false,
			"steps": []map[string]any{
				{"entry": "lee@acme.example", "kind": "membership"},
				{"entry": "@acme.example", "kind": "domain_rule"},
			},
		})
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL+"/query", "token-1")
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.AddPeople(context.Background(), "sales", "r-ed", []string{"lee@acme.example", "@acme.example"}, true)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if res.Written || len(res.Steps) != 2 || res.Steps[0].Kind != "membership" || res.Steps[1].Kind != "domain_rule" {
		t.Fatalf("dry run result = %+v", res)
	}
	if _, err := c.AddPeople(context.Background(), "sales", "r-ed", []string{"lee@acme.example", "@acme.example"}, false); err != nil {
		t.Fatalf("real call: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 2 || len(paths) != 2 {
		t.Fatalf("requests = %v %v, want 2", paths, bodies)
	}
	for i, wantDry := range []bool{true, false} {
		if paths[i] != "/access/add-people" {
			t.Errorf("request %d path = %q, want /access/add-people", i, paths[i])
		}
		want := map[string]any{"group_id": "sales", "role_id": "r-ed", "entries": []any{"lee@acme.example", "@acme.example"}, "dry_run": wantDry}
		if !reflect.DeepEqual(bodies[i], want) {
			t.Errorf("request %d body = %#v, want %#v", i, bodies[i], want)
		}
	}
}

func TestClientAddPeopleRefusalIsServerSentence(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{http.StatusBadRequest, `{"error":"invalid entry \"x\""}`},
		{http.StatusForbidden, `{"error":"you cannot add people here"}`},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		c, err := New(srv.URL+"/query", "token-1")
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.AddPeople(context.Background(), "sales", "r-ed", []string{"x"}, false)
		srv.Close()
		if err == nil {
			t.Fatalf("status %d: no error", tc.status)
		}
		if !strings.Contains(err.Error(), "invalid entry") && !strings.Contains(err.Error(), "you cannot add people here") {
			t.Errorf("status %d error = %q, want server sentence", tc.status, err)
		}
	}
}
