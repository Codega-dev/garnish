package accessrequests

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeServer is a scripted omni: GraphQL dispatches on the query text and
// the REST endpoints reply canned results. received records every call so
// tests can assert the exact mode payloads the client sent.
type fakeServer struct {
	t        *testing.T
	mu       sync.Mutex
	received []fakeCall

	roles       []map[string]any
	denies      []map[string]any
	rules       []map[string]any
	memberships []map[string]any
	users       []map[string]any
	plugins     []map[string]any
	groups      []map[string]any
	tickets     []map[string]any
	comments    []map[string]any

	approveRes map[string]any
	denyRes    map[string]any
	enableRes  map[string]any
}

type fakeCall struct {
	Path  string
	Query string
	Body  map[string]any
}

func newFake(t *testing.T) (*fakeServer, *Client) {
	t.Helper()
	f := &fakeServer{t: t}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		query, _ := payload["query"].(string)
		f.mu.Lock()
		f.received = append(f.received, fakeCall{Path: r.URL.Path, Query: query, Body: payload})
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/accessrequests/approve"):
			_ = json.NewEncoder(w).Encode(f.approveRes)
		case strings.Contains(r.URL.Path, "/accessrequests/deny"):
			_ = json.NewEncoder(w).Encode(f.denyRes)
		case strings.Contains(r.URL.Path, "/plugins/enable"):
			_ = json.NewEncoder(w).Encode(f.enableRes)
		case strings.Contains(query, "createAccessRequests"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createAccessRequests": map[string]any{"id": "req-1"}}})
		case strings.Contains(query, "createRolePermissions"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createRolePermissions": map[string]any{"id": "rp-1"}}})
		case strings.Contains(query, "createMemberships"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"createMemberships": map[string]any{"id": "m-1"}}})
		case strings.Contains(query, "deleteMemberships"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"deleteMemberships": true}})
		case strings.Contains(query, "deleteGroupRoles"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"deleteGroupRoles": true}})
		case strings.Contains(query, "groupRoles("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"groupRoles": f.roles}})
		case strings.Contains(query, "rolePermissions("):
			if strings.Contains(query, `"deny"`) {
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"rolePermissions": f.denies}})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"rolePermissions": f.rules}})
			}
		case strings.Contains(query, "memberships("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"memberships": f.memberships}})
		case strings.Contains(query, "users("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"users": f.users}})
		case strings.Contains(query, "plugins("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"plugins": f.plugins}})
		case strings.Contains(query, "groups"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"groups": f.groups}})
		case strings.Contains(query, "ticketComments("):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"ticketComments": f.comments}})
		case strings.Contains(query, "{ accessRequests"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"accessRequests": f.tickets}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{}})
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := &Client{GQL: srv.URL, BaseURL: srv.URL, HTTP: srv.Client()}
	return f, c
}

func (f *fakeServer) calls(path string) []fakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeCall
	for _, c := range f.received {
		if strings.Contains(c.Path, path) || strings.Contains(c.Query, path) {
			out = append(out, c)
		}
	}
	return out
}

func TestModesFor(t *testing.T) {
	roleReq := Request{RoleID: "r1", Origin: "human"}
	grantsReq := Request{GrantsRaw: `[{"resource":"tickets","action":"read"}]`, Origin: "human"}
	pluginReq := Request{GrantsRaw: `[{"resource":"tickets","action":"read"}]`, Origin: "plugin"}

	cases := []struct {
		name string
		req  Request
		want []string
	}{
		{"role request approves as membership", roleReq, []string{ModeMembership}},
		{"grants request extends or excepts", grantsReq, []string{ModeExtendRole, ModeNewRole}},
		{"plugin request only extends", pluginReq, []string{ModeExtendRole}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ModesFor(tc.req)
			if len(got) != len(tc.want) {
				t.Fatalf("ModesFor = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("ModesFor = %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestValidateTransition(t *testing.T) {
	roleReq := Request{ID: "a", RoleID: "r1", Origin: "human"}
	grantsReq := Request{ID: "b", GrantsRaw: `[{"resource":"tickets","action":"read"}]`, Origin: "human"}
	pluginReq := Request{ID: "c", GrantsRaw: `[{"resource":"tickets","action":"read"}]`, Origin: "plugin"}

	cases := []struct {
		name    string
		req     Request
		mode    string
		roleID  string
		wantErr string
	}{
		{"membership on role request", roleReq, ModeMembership, "", ""},
		{"membership on grants request rejected", grantsReq, ModeMembership, "", "only valid for a role request"},
		{"membership on plugin request rejected", pluginReq, ModeMembership, "", "only valid for a role request"},
		{"extend on grants request", grantsReq, ModeExtendRole, "r9", ""},
		{"extend without role rejected", grantsReq, ModeExtendRole, "", "requires role_id"},
		{"extend on role request rejected", roleReq, ModeExtendRole, "r9", "only valid for a grants request"},
		{"new role on grants request", grantsReq, ModeNewRole, "", ""},
		{"new role on role request rejected", roleReq, ModeNewRole, "", "only valid for a grants request"},
		{"new role on plugin request rejected", pluginReq, ModeNewRole, "", "cannot be approved as a new role"},
		{"unknown mode rejected", grantsReq, "royal_decree", "", "unknown mode"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateTransition(tc.req, tc.mode, tc.roleID)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("ValidateTransition = %v, want nil", err)
			}
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("ValidateTransition = nil, want %q", tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("ValidateTransition = %q, want %q", err, tc.wantErr)
				}
			}
		})
	}
}

func TestListRolesResolvesDenyAndTemplate(t *testing.T) {
	f, c := newFake(t)
	f.roles = []map[string]any{
		{"id": "r1", "groupId": "g1", "name": "editor", "template": "accounting/editor", "origin": nil},
		{"id": "r2", "groupId": "g1", "name": "viewer", "template": nil, "origin": nil},
	}
	f.denies = []map[string]any{
		{"groupRoleId": "r1", "resource": "invoices", "action": "refund"},
	}

	roles, err := c.ListRoles(t.Context(), "g1")
	if err != nil {
		t.Fatal(err)
	}
	if len(roles) != 2 {
		t.Fatalf("roles = %d, want 2", len(roles))
	}
	byName := map[string]Role{}
	for _, r := range roles {
		byName[r.Name] = r
	}
	ed := byName["editor"]
	if ed.Template != "accounting/editor" {
		t.Errorf("editor template = %q, want accounting/editor", ed.Template)
	}
	if !ed.HasDeny || len(ed.Denies) != 1 || ed.Denies[0] != "refund invoices" {
		t.Errorf("editor denies = %+v, want [refund invoices]", ed.Denies)
	}
	if byName["viewer"].HasDeny {
		t.Errorf("viewer HasDeny = true, want false")
	}
}

func TestFileRequestShape(t *testing.T) {
	f, c := newFake(t)

	id, err := c.FileRoleRequest(t.Context(), "g1", "r1", "editor")
	if err != nil || id == "" {
		t.Fatalf("FileRoleRequest = %q, %v", id, err)
	}
	id, err = c.FileGrantsRequest(t.Context(), "g1", "need audit", []Grant{{Resource: "invoices", Action: "audit"}})
	if err != nil || id == "" {
		t.Fatalf("FileGrantsRequest = %q, %v", id, err)
	}
	if _, err := c.FileGrantsRequest(t.Context(), "g1", "empty", nil); err == nil {
		t.Fatal("FileGrantsRequest with no grants = nil, want the exactly-one shape error")
	}

	creates := f.calls("createAccessRequests")
	if len(creates) != 2 {
		t.Fatalf("create calls = %d, want 2 (the invalid shape never ships)", len(creates))
	}
	var first struct {
		Variables map[string]map[string]any `json:"variables"`
	}
	raw, _ := json.Marshal(creates[0].Body)
	_ = json.Unmarshal(raw, &first)
	in := first.Variables["input"]
	if in["groupRoleId"] != "r1" {
		t.Errorf("role request input = %v, want groupRoleId r1", in)
	}
	if _, ok := in["grants"]; ok {
		t.Errorf("role request input carries grants: %v", in)
	}
	raw, _ = json.Marshal(creates[1].Body)
	_ = json.Unmarshal(raw, &first)
	in = first.Variables["input"]
	if _, ok := in["groupRoleId"]; ok {
		t.Errorf("grants request input carries groupRoleId: %v", in)
	}
	if in["grants"] == nil || !strings.Contains(asString(in["grants"]), "audit") {
		t.Errorf("grants request input = %v, want the grants JSON", in)
	}
}

func TestApprovePostsModePayloadAndReadsMembers(t *testing.T) {
	f, c := newFake(t)
	f.approveRes = map[string]any{"approved": true, "mode": "extend_role", "role": "member", "added": 1, "members": 12}

	req := Request{ID: "req-9", GrantsRaw: `[{"resource":"invoices","action":"audit"}]`, Origin: "human"}
	res, err := c.Approve(t.Context(), req, ModeExtendRole, "r9")
	if err != nil {
		t.Fatal(err)
	}
	if res.Members != 12 || res.Role != "member" || res.Added != 1 {
		t.Errorf("result = %+v, want member count 12", res)
	}

	if _, err := c.Approve(t.Context(), req, ModeMembership, ""); err == nil {
		t.Fatal("Approve membership on a grants request = nil, want the mode-shape error without a round trip")
	}
	if got := len(f.calls("/accessrequests/approve")); got != 1 {
		t.Errorf("approve calls = %d, want 1 (invalid mode never ships)", got)
	}
}

func TestDenyPostsReason(t *testing.T) {
	f, c := newFake(t)
	f.denyRes = map[string]any{"denied": true}

	if err := c.Deny(t.Context(), "req-1", "no budget"); err != nil {
		t.Fatal(err)
	}
	if err := c.Deny(t.Context(), "req-1", "  "); err == nil {
		t.Fatal("Deny without reason = nil, want an error")
	}
	if got := len(f.calls("/accessrequests/deny")); got != 1 {
		t.Errorf("deny calls = %d, want 1", got)
	}
}

func TestEnablePlugin(t *testing.T) {
	f, c := newFake(t)
	f.enableRes = map[string]any{"enabled": true, "roles": 2, "grants": 5}

	res, err := c.EnablePlugin(t.Context(), "accounting", "g1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Roles != 2 || res.Grants != 5 {
		t.Errorf("enable = %+v, want 2 roles 5 grants", res)
	}
	if line := EnablePreviewLine(res); !strings.Contains(line, "2 role(s)") || !strings.Contains(line, "memberships untouched") {
		t.Errorf("preview line = %q", line)
	}
}

func TestFoldExceptionCopiesRulesMovesMembershipDeletesRole(t *testing.T) {
	f, c := newFake(t)
	f.roles = []map[string]any{
		{"id": "target", "groupId": "g1", "name": "member"},
		{"id": "exc", "groupId": "g1", "name": "request:abc", "origin": "ticket-1"},
	}
	f.rules = []map[string]any{
		{"resource": "invoices", "action": "approve", "effect": "allow"},
	}
	f.memberships = []map[string]any{
		{"id": "m1", "userId": "u7", "groupId": "g1", "groupRoleId": "exc"},
	}

	res, err := c.FoldException(t.Context(), "exc", "target")
	if err != nil {
		t.Fatal(err)
	}
	if res.Role != "member" || res.RulesAdded != 1 || res.Members != 1 {
		t.Errorf("fold = %+v, want member/1 rule/1 member", res)
	}
	for _, want := range []string{"createRolePermissions", "createMemberships", "deleteMemberships", "deleteGroupRoles"} {
		if got := len(f.calls(want)); got != 1 {
			t.Errorf("%s calls = %d, want 1", want, got)
		}
	}
}

func TestMyMembershipsEmptyMeansNoRole(t *testing.T) {
	f, c := newFake(t)
	f.memberships = nil

	mine, err := c.MyMemberships(t.Context(), "g1")
	if err != nil {
		t.Fatal(err)
	}
	if len(mine) != 0 {
		t.Fatalf("memberships = %d, want 0 (request access shows)", len(mine))
	}

	f.memberships = []map[string]any{{"id": "m1", "userId": "u1"}}
	mine, err = c.MyMemberships(t.Context(), "g1")
	if err != nil {
		t.Fatal(err)
	}
	if len(mine) != 1 {
		t.Fatalf("memberships = %d, want 1 (request access hides)", len(mine))
	}
}

func TestRoleMembersResolvesNames(t *testing.T) {
	f, c := newFake(t)
	f.memberships = []map[string]any{{"id": "m1", "userId": "u7"}}
	f.users = []map[string]any{{"id": "u7", "name": "", "email": "ada@acme.test"}}

	members, err := c.RoleMembers(t.Context(), "exc")
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 1 || members[0].Name != "ada@acme.test" {
		t.Fatalf("members = %+v, want the single member by email fallback", members)
	}
}

func TestBlastRadiusLine(t *testing.T) {
	_, c := newFake(t)
	line, err := c.BlastRadiusLine(t.Context(),
		[]Grant{{Resource: "invoices", Action: "audit"}}, "target", "member")
	if err != nil {
		t.Fatal(err)
	}
	if line != "adds 1 rule(s) to member, held by 0 user(s)" {
		t.Errorf("blast radius = %q", line)
	}
}

func TestRequestWarning(t *testing.T) {
	r := Request{Comments: []Comment{
		{Body: "looks fine"},
		{Body: "Warning: this role carries deny rules (refund invoices) — approving puts the principal under them."},
	}}
	if got := r.Warning(); !strings.Contains(got, "refund invoices") {
		t.Errorf("warning = %q, want the deny warning", got)
	}
	if got := (Request{}).Warning(); got != "" {
		t.Errorf("empty warning = %q, want empty", got)
	}
}

func TestPluginSummarySplitsGrantedPending(t *testing.T) {
	f, c := newFake(t)
	f.plugins = []map[string]any{{
		"name": "accounting", "status": "needs-permissions",
		"statusMessage":       "access request req-7",
		"declaredPermissions": `[{"resource":"tickets","action":"read"},{"resource":"invoices","action":"audit"}]`,
		"declaredRoles":       `[{"name":"user","grants":[{"resource":"invoices","action":"read"}]}]`,
	}}
	f.roles = []map[string]any{{"id": "prole", "name": "plugin:accounting"}}
	f.rules = []map[string]any{{"resource": "tickets", "action": "read", "effect": "allow"}}

	sum, err := c.PluginSummary(t.Context(), "accounting")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Status != "needs-permissions" || sum.OpenRequestID != "req-7" {
		t.Errorf("summary = %+v, want needs-permissions with req-7 linked", sum)
	}
	if len(sum.Granted) != 1 || len(sum.Pending) != 1 {
		t.Errorf("granted/pending = %d/%d, want 1/1", len(sum.Granted), len(sum.Pending))
	}
	if len(sum.Templates) != 1 || sum.Templates[0].Name != "user" {
		t.Errorf("templates = %+v, want the user template", sum.Templates)
	}

	f.plugins = nil
	if _, err := c.PluginSummary(t.Context(), "ghost"); err == nil {
		t.Fatal("unknown plugin = nil, want an error")
	}
}

// A plugin that also needs its schema applied has an open request its status
// message does not name. The Access tab hides "View open request" without an
// id, so the summary finds the request by the plugin's account.
func TestPluginSummaryFindsRequestWhileNeedsSchema(t *testing.T) {
	f, c := newFake(t)
	f.plugins = []map[string]any{{
		"name": "git", "status": "needs-schema", "identity": "u-git",
		"statusMessage":       "GIT_REPO_URL is required",
		"declaredPermissions": `[{"resource":"files","action":"read"}]`,
	}}
	request := func(id, state, principal, origin string) map[string]any {
		return map[string]any{"id": id, "state": map[string]any{"name": state},
			"principalId": principal, "origin": origin}
	}
	f.tickets = []map[string]any{
		request("req-old", "approved", "u-git", "plugin"),
		request("req-other", "requested", "u-wiki", "plugin"),
		request("req-human", "requested", "u-git", "human"),
		request("req-git", "requested", "u-git", "plugin"),
	}
	sum, err := c.PluginSummary(t.Context(), "git")
	if err != nil {
		t.Fatal(err)
	}
	if sum.OpenRequestID != "req-git" {
		t.Errorf("OpenRequestID = %q, want req-git", sum.OpenRequestID)
	}

	f.tickets = f.tickets[:3]
	sum, err = c.PluginSummary(t.Context(), "git")
	if err != nil {
		t.Fatal(err)
	}
	if sum.OpenRequestID != "" {
		t.Errorf("OpenRequestID = %q with none open, want none", sum.OpenRequestID)
	}
}

func TestListGroups(t *testing.T) {
	f, c := newFake(t)
	f.groups = []map[string]any{{"id": "g1", "name": "acme"}}

	groups, err := c.ListGroups(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].Name != "acme" {
		t.Fatalf("groups = %+v, want acme", groups)
	}
}

func TestGetRequestLoadsComments(t *testing.T) {
	f, c := newFake(t)
	f.tickets = []map[string]any{
		{"id": "req-1", "groupId": "g1", "title": "join editor", "kind": "accessrequests",
			"state": map[string]any{"name": "requested"}, "groupRoleId": "r1", "origin": "human"},
	}
	f.comments = []map[string]any{
		{"id": "c1", "body": "Warning: this role carries deny rules (refund invoices)", "authorId": "sys"},
	}

	req, err := c.GetRequest(t.Context(), "req-1")
	if err != nil {
		t.Fatal(err)
	}
	if req.Shape() != "role" || req.Warning() == "" {
		t.Errorf("request = %+v, want role shape with warning", req)
	}
}

// The approvals list and card read through the kind's own field: the shared
// tickets field has no grants, principal or origin, and state is a relation
// that needs a selection, so the server refused the old query outright and
// no request could be approved from garnish.
func TestRequestReadsUseTheKindsOwnField(t *testing.T) {
	f, c := newFake(t)
	f.tickets = []map[string]any{{
		"id": "req-9", "groupId": "g1", "title": "Plugin mci needs permissions",
		"state": map[string]any{"name": "requested"}, "principalId": "u1", "origin": "plugin",
		"grants": []any{map[string]any{"resource": "conversations", "action": "read"}},
	}}
	rows, err := c.ListRequests(t.Context(), "")
	if err != nil {
		t.Fatalf("ListRequests: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d requests, want 1", len(rows))
	}
	got := rows[0]
	if got.State != "requested" || !got.Plugin() || got.Shape() != "grants" || len(got.Grants) != 1 {
		t.Errorf("request = %+v, want a requested plugin request with one grant", got)
	}
	if _, err := c.GetRequest(t.Context(), "req-9"); err != nil {
		t.Fatalf("GetRequest: %v", err)
	}
	if rows, err := c.ListRequests(t.Context(), "approved"); err != nil || len(rows) != 0 {
		t.Fatalf("ListRequests(approved) = %+v, %v; want none", rows, err)
	}
	reads := f.calls("{ accessRequests")
	if len(reads) != 3 {
		t.Fatalf("got %d accessRequests reads, want 3", len(reads))
	}
	for _, r := range reads {
		if !strings.Contains(r.Query, "state { name }") {
			t.Errorf("query reads state without a selection: %s", r.Query)
		}
	}
}

// A person's request can be added to one of its group's roles; exception
// roles are never offered, and a plugin's request has nothing to pick.
func TestExtendTargetsOffersTheGroupsRoles(t *testing.T) {
	f, c := newFake(t)
	f.roles = []map[string]any{
		{"id": "r-ed", "groupId": "g1", "name": "editor"},
		{"id": "r-exc", "groupId": "g1", "name": "request:abc", "origin": "req-1"},
	}
	req := Request{ID: "req-9", GroupID: "g1", Origin: "human", GrantsRaw: `[{"resource":"conversations","action":"read"}]`}
	got, err := c.ExtendTargets(t.Context(), req)
	if err != nil {
		t.Fatalf("ExtendTargets: %v", err)
	}
	if len(got) != 1 || got[0].Name != "editor" {
		t.Errorf("targets = %+v, want only editor", got)
	}
	req.Origin = "plugin"
	if got, err := c.ExtendTargets(t.Context(), req); err != nil || got != nil {
		t.Errorf("plugin request targets = %+v, %v; want none", got, err)
	}
	if got, err := c.ExtendTargets(t.Context(), Request{GroupID: "g1", RoleID: "r1"}); err != nil || got != nil {
		t.Errorf("role request targets = %+v, %v; want none", got, err)
	}
}
