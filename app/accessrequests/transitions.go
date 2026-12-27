package accessrequests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// ModesFor returns the approval modes the card may offer for a request —
// never a mode the server would reject for that shape and origin:
//   - role request: Approve (membership) or Deny;
//   - grants request: Add to an existing role (extend_role), Create
//     exception role (new_role), or Deny;
//   - plugin request: Approve (extend_role onto plugin:<name>) or Deny.
func ModesFor(r Request) []string {
	if r.Plugin() {
		return []string{ModeExtendRole}
	}
	if r.Shape() == "role" {
		return []string{ModeMembership}
	}
	return []string{ModeExtendRole, ModeNewRole}
}

// ValidateTransition mirrors the server's ValidateAccessRequestTransition
// so the card never offers a mode the server would reject: membership is
// only valid for a role request, extend_role needs a grants request plus
// a target role, new_role needs a grants request, and a plugin request
// only ever extends its plugin role.
func ValidateTransition(r Request, mode, roleID string) error {
	switch mode {
	case ModeMembership:
		if r.Shape() != "role" {
			return fmt.Errorf("accessrequests: mode membership is only valid for a role request")
		}
		if r.Plugin() {
			return fmt.Errorf("accessrequests: a plugin request cannot be approved as a membership")
		}
	case ModeExtendRole:
		if r.Shape() != "grants" {
			return fmt.Errorf("accessrequests: mode extend_role is only valid for a grants request")
		}
		if strings.TrimSpace(roleID) == "" {
			return fmt.Errorf("accessrequests: mode extend_role requires role_id")
		}
	case ModeNewRole:
		if r.Shape() != "grants" {
			return fmt.Errorf("accessrequests: mode new_role is only valid for a grants request")
		}
		if r.Plugin() {
			return fmt.Errorf("accessrequests: a plugin request cannot be approved as a new role")
		}
	default:
		return fmt.Errorf("accessrequests: unknown mode %q — want membership, extend_role, or new_role", mode)
	}
	return nil
}

// Approve transitions a request with the admin's chosen mode payload,
// after validating the mode against the request's shape. It returns the
// transition result the UI reports, including the member count for
// extend_role.
func (c *Client) Approve(ctx context.Context, r Request, mode, roleID string) (*TransitionResult, error) {
	if err := ValidateTransition(r, mode, roleID); err != nil {
		return nil, err
	}
	var res struct {
		Approved bool   `json:"approved"`
		Mode     string `json:"mode"`
		Role     string `json:"role"`
		Added    int    `json:"added"`
		Members  int    `json:"members"`
	}
	body := map[string]any{"id": r.ID, "mode": mode}
	if strings.TrimSpace(roleID) != "" {
		body["role_id"] = roleID
	}
	if err := c.postJSON(ctx, "/accessrequests/approve", body, &res); err != nil {
		return nil, err
	}
	if !res.Approved {
		raw, _ := json.Marshal(res)
		return nil, fmt.Errorf("accessrequests: approval refused: %s", string(raw))
	}
	return &TransitionResult{Approved: true, Mode: res.Mode, Role: res.Role, Added: res.Added, Members: res.Members}, nil
}

// ApprovePlugin approves a plugin request onto the plugin's own role,
// plugin:<name>, the only one the server accepts for it. Nobody picks the
// role; when it cannot be found the error says which one is missing.
func (c *Client) ApprovePlugin(ctx context.Context, r Request) (*TransitionResult, error) {
	if !r.Plugin() {
		return nil, fmt.Errorf("accessrequests: %q is not a plugin request", r.Title)
	}
	if r.PluginName == "" {
		named := []Request{r}
		c.namePlugins(ctx, named)
		r = named[0]
	}
	if r.PluginName == "" {
		return nil, fmt.Errorf("accessrequests: cannot tell which plugin filed %q", r.Title)
	}
	want := "plugin:" + r.PluginName
	roles, err := c.ListRoles(ctx, r.GroupID)
	if err != nil {
		return nil, err
	}
	for _, role := range roles {
		if role.Name == want {
			return c.Approve(ctx, r, ModeExtendRole, role.ID)
		}
	}
	return nil, fmt.Errorf("accessrequests: the role %s does not exist yet; the server makes it when the plugin connects", want)
}

// Deny moves a request to denied with a reason, written as a ticket
// comment. Denied writes nothing — no membership, no grant, no role.
func (c *Client) Deny(ctx context.Context, id, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("accessrequests: deny needs a reason")
	}
	var res struct {
		Denied bool `json:"denied"`
	}
	if err := c.postJSON(ctx, "/accessrequests/deny",
		map[string]any{"id": id, "reason": reason}, &res); err != nil {
		return err
	}
	if !res.Denied {
		return fmt.Errorf("accessrequests: deny refused for %s", id)
	}
	return nil
}

// EnablePlugin instantiates a plugin's role templates for a group via
// POST /plugins/enable {"id", "group_id"}: every template becomes a
// GroupRoles row in that group, re-enabling re-syncs the rules without
// touching memberships.
func (c *Client) EnablePlugin(ctx context.Context, pluginID, groupID string) (*EnableResult, error) {
	var res struct {
		Enabled bool   `json:"enabled"`
		Roles   int    `json:"roles"`
		Grants  int    `json:"grants"`
		Error   string `json:"error"`
	}
	if err := c.postJSON(ctx, "/plugins/enable",
		map[string]any{"id": pluginID, "group_id": groupID}, &res); err != nil {
		return nil, err
	}
	if !res.Enabled {
		return nil, fmt.Errorf("accessrequests: enable refused: %s", res.Error)
	}
	return &EnableResult{Enabled: true, Roles: res.Roles, Grants: res.Grants}, nil
}

// EnablePreviewLine renders what a re-enable would change, from the last
// enable result: the sync adds and removes rules to match the current
// templates.
func EnablePreviewLine(res *EnableResult) string {
	if res == nil {
		return ""
	}
	return fmt.Sprintf("syncs %d role(s), writes %d grant(s); memberships untouched", res.Roles, res.Grants)
}

// FoldException folds an exception role into a chosen regular role in the
// same group: it extends the target with the exception's rules, moves the
// single membership over, and deletes the exception role. The member count
// of the target is read before the first write so the UI confirms against
// it ("adds <rules> to <role>, held by <n> users").
func (c *Client) FoldException(ctx context.Context, exceptionRoleID, targetRoleID string) (*FoldResult, error) {
	rules, err := c.RoleRules(ctx, exceptionRoleID)
	if err != nil {
		return nil, err
	}
	grants := make([]Grant, 0, len(rules))
	for _, g := range rules {
		if strings.TrimSpace(g.Resource) == "" || strings.TrimSpace(g.Action) == "" {
			continue
		}
		grants = append(grants, Grant{Resource: strings.ToLower(g.Resource), Action: strings.ToLower(g.Action)})
	}
	target, err := c.roleByID(ctx, targetRoleID)
	if err != nil {
		return nil, err
	}
	line, err := c.BlastRadiusLine(ctx, grants, targetRoleID, target.Name)
	if err != nil {
		return nil, err
	}
	_ = line // the caller renders it before confirming; the count is re-read below
	members, err := c.MemberCount(ctx, targetRoleID)
	if err != nil {
		return nil, err
	}
	added := 0
	for _, g := range grants {
		if _, err := c.mutate(ctx,
			`mutation($input: RolePermissionsCreateInput!){ createRolePermissions(input: $input){ id } }`,
			map[string]any{"input": map[string]any{"groupRoleId": targetRoleID, "resource": g.Resource, "action": g.Action, "effect": "allow"}}); err != nil {
			// Idempotent: a rule the target already holds fails the
			// re-insert, which is not a fold failure.
			continue
		}
		added++
	}
	memberships, err := c.roleMemberships(ctx, exceptionRoleID)
	if err != nil {
		return nil, err
	}
	for _, m := range memberships {
		if _, err := c.mutate(ctx,
			`mutation($input: MembershipsCreateInput!){ createMemberships(input: $input){ id } }`,
			map[string]any{"input": map[string]any{
				"userId": asString(m["userId"]), "groupId": asString(m["groupId"]), "groupRoleId": targetRoleID,
			}}); err != nil {
			return nil, err
		}
		if _, err := c.mutate(ctx,
			`mutation($id: ID!){ deleteMemberships(id: $id) }`,
			map[string]any{"id": asString(m["id"])}); err != nil {
			return nil, err
		}
	}
	if _, err := c.mutate(ctx,
		`mutation($id: ID!){ deleteGroupRoles(id: $id) }`,
		map[string]any{"id": exceptionRoleID}); err != nil {
		return nil, err
	}
	return &FoldResult{Role: target.Name, RulesAdded: added, Members: members}, nil
}

func (c *Client) roleByID(ctx context.Context, roleID string) (*Role, error) {
	data, err := c.query(ctx,
		`{ groupRoles(filter: {id: {_eq: `+gqlStr(roleID)+`}}) { id groupId name template origin } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		GroupRoles []map[string]any `json:"groupRoles"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode role: %w", err)
	}
	if len(rows.GroupRoles) == 0 {
		return nil, fmt.Errorf("accessrequests: unknown role")
	}
	r := rows.GroupRoles[0]
	return &Role{ID: asString(r["id"]), GroupID: asString(r["groupId"]), Name: asString(r["name"]),
		Template: asString(r["template"]), Origin: asString(r["origin"])}, nil
}

func (c *Client) roleMemberships(ctx context.Context, roleID string) ([]map[string]any, error) {
	data, err := c.query(ctx,
		`{ memberships(filter: {groupRoleId: {_eq: `+gqlStr(roleID)+`}}) { id userId groupId groupRoleId } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		Memberships []map[string]any `json:"memberships"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode memberships: %w", err)
	}
	return rows.Memberships, nil
}
