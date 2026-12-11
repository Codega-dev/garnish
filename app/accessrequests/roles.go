package accessrequests

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ListRoles returns the roles defined in a group with their template tag
// and deny flag resolved: roles carrying deny rules report HasDeny with
// the sorted "action resource" pairs, so the request dialog can badge
// them before the user picks.
func (c *Client) ListRoles(ctx context.Context, groupID string) ([]Role, error) {
	data, err := c.query(ctx,
		`{ groupRoles(filter: {groupId: {_eq: `+gqlStr(groupID)+`}}) { id groupId name template origin } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		GroupRoles []map[string]any `json:"groupRoles"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode roles: %w", err)
	}
	roles := make([]Role, 0, len(rows.GroupRoles))
	for _, r := range rows.GroupRoles {
		roles = append(roles, Role{
			ID:       asString(r["id"]),
			GroupID:  asString(r["groupId"]),
			Name:     asString(r["name"]),
			Template: asString(r["template"]),
			Origin:   asString(r["origin"]),
		})
	}
	if len(roles) == 0 {
		return roles, nil
	}
	ids := make([]string, 0, len(roles))
	for _, r := range roles {
		ids = append(ids, r.ID)
	}
	denies, err := c.denyRules(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, r := range roles {
		if d := denies[r.ID]; len(d) > 0 {
			roles[i].HasDeny = true
			roles[i].Denies = d
		}
	}
	sort.Slice(roles, func(i, j int) bool { return roles[i].Name < roles[j].Name })
	return roles, nil
}

// denyRules returns the sorted "action resource" deny pairs per role id.
func (c *Client) denyRules(ctx context.Context, roleIDs []string) (map[string][]string, error) {
	lits := make([]string, 0, len(roleIDs))
	for _, id := range roleIDs {
		lits = append(lits, gqlStr(id))
	}
	data, err := c.query(ctx,
		`{ rolePermissions(filter: {groupRoleId: {_in: [`+strings.Join(lits, ",")+`]}, effect: {_eq: "deny"}}) { groupRoleId resource action } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		RolePermissions []map[string]any `json:"rolePermissions"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode deny rules: %w", err)
	}
	out := map[string][]string{}
	for _, r := range rows.RolePermissions {
		id := asString(r["groupRoleId"])
		out[id] = append(out[id], asString(r["action"])+" "+asString(r["resource"]))
	}
	for id := range out {
		sort.Strings(out[id])
	}
	return out, nil
}

// RoleRules returns every {resource, action} rule on a role (both
// effects), for the fold preview and the grants-request card.
func (c *Client) RoleRules(ctx context.Context, roleID string) ([]Grant, error) {
	data, err := c.query(ctx,
		`{ rolePermissions(filter: {groupRoleId: {_eq: `+gqlStr(roleID)+`}}) { resource action effect } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		RolePermissions []Grant `json:"rolePermissions"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode role rules: %w", err)
	}
	return rows.RolePermissions, nil
}

// Member is one membership: who holds the role, resolved to a display name.
type Member struct {
	ID     string
	UserID string
	Name   string
}

// MyMemberships returns the caller's memberships in a group (rows are
// scoped by the server, so this is what the caller holds there). Empty
// means the caller holds no role in the group — the state that offers
// "Request access" and nothing else that would be a dead control.
func (c *Client) MyMemberships(ctx context.Context, groupID string) ([]Member, error) {
	data, err := c.query(ctx,
		`{ memberships(filter: {groupId: {_eq: `+gqlStr(groupID)+`}}) { id userId } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		Memberships []map[string]any `json:"memberships"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode memberships: %w", err)
	}
	out := make([]Member, 0, len(rows.Memberships))
	for _, m := range rows.Memberships {
		out = append(out, Member{ID: asString(m["id"]), UserID: asString(m["userId"])})
	}
	return out, nil
}

// RoleMembers resolves a role's memberships to display names, for the
// exceptions list (an exception role has a single member) and the fold
// confirmation.
func (c *Client) RoleMembers(ctx context.Context, roleID string) ([]Member, error) {
	memberships, err := c.roleMemberships(ctx, roleID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(memberships))
	seen := map[string]bool{}
	for _, m := range memberships {
		uid := asString(m["userId"])
		if uid == "" || seen[uid] {
			continue
		}
		seen[uid] = true
		ids = append(ids, uid)
	}
	names := map[string]string{}
	if len(ids) > 0 {
		lits := make([]string, 0, len(ids))
		for _, id := range ids {
			lits = append(lits, gqlStr(id))
		}
		data, err := c.query(ctx,
			`{ users(filter: {id: {_in: [`+strings.Join(lits, ",")+`]}}) { id name email } }`, nil)
		if err != nil {
			return nil, err
		}
		var users struct {
			Users []map[string]any `json:"users"`
		}
		if err := json.Unmarshal(data, &users); err != nil {
			return nil, fmt.Errorf("accessrequests: decode users: %w", err)
		}
		for _, u := range users.Users {
			name := asString(u["name"])
			if name == "" {
				name = asString(u["email"])
			}
			names[asString(u["id"])] = name
		}
	}
	out := make([]Member, 0, len(memberships))
	for _, m := range memberships {
		uid := asString(m["userId"])
		name := names[uid]
		if name == "" {
			name = uid
		}
		out = append(out, Member{ID: asString(m["id"]), UserID: uid, Name: name})
	}
	return out, nil
}

// MemberCount reports how many memberships a role has — the number the
// approval UI quotes before the admin confirms an extend or a fold.
func (c *Client) MemberCount(ctx context.Context, roleID string) (int, error) {
	data, err := c.query(ctx,
		`{ memberships(filter: {groupRoleId: {_eq: `+gqlStr(roleID)+`}}) { id } }`, nil)
	if err != nil {
		return 0, err
	}
	var rows struct {
		Memberships []map[string]any `json:"memberships"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return 0, fmt.Errorf("accessrequests: decode member count: %w", err)
	}
	return len(rows.Memberships), nil
}

// BlastRadiusLine renders the confirmation line for extending (or
// folding into) a role: "adds <rules> to <role>, held by <n> users".
// The count is read live so the admin confirms against the current
// membership, not a stale list row.
func (c *Client) BlastRadiusLine(ctx context.Context, grants []Grant, roleID, roleName string) (string, error) {
	n, err := c.MemberCount(ctx, roleID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("adds %d rule(s) to %s, held by %d user(s)", len(grants), roleName, n), nil
}
