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
	refusal     string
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
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if refusal != "" {
			_ = json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]any{{"message": refusal}}})
			return
		}
		q := req.Query
		switch {
		case strings.Contains(q, "deleteMemberships"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"deleteMemberships": true}})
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
