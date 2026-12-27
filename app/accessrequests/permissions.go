package accessrequests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// PermissionState is where one declared permission stands, in the word the
// list shows.
type PermissionState string

// A plugin's role answers for each permission it declares: an allow rule
// grants it, a deny rule remembers a denial, and neither means it waits.
const (
	Waiting PermissionState = "Waiting"
	Granted PermissionState = "Granted"
	Denied  PermissionState = "Denied"
)

// Permission is one permission a plugin declares and where it stands.
type Permission struct {
	Grant
	State PermissionState
}

// CountPermissions says how many permissions stand where: "5 waiting, 1
// granted". States with none are left out.
func CountPermissions(perms []Permission) string {
	n := map[PermissionState]int{}
	for _, p := range perms {
		n[p.State]++
	}
	var parts []string
	for _, s := range []PermissionState{Waiting, Granted, Denied} {
		if n[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n[s], strings.ToLower(string(s))))
		}
	}
	if len(parts) == 0 {
		return "No permissions declared"
	}
	return strings.Join(parts, ", ")
}

// PluginPermissions lists what one plugin declares, in the manifest's order,
// with the state its plugin:<name> role gives each.
func (c *Client) PluginPermissions(ctx context.Context, pluginName string) ([]Permission, error) {
	sum, err := c.PluginSummary(ctx, pluginName)
	if err != nil {
		return nil, err
	}
	return sum.Permissions, nil
}

// DecidePermissions approves or denies some of a plugin's declared
// permissions. The server remembers a denial, so the plugin does not ask
// again; deciding again reverses it.
func (c *Client) DecidePermissions(ctx context.Context, pluginName string, approve bool, grants []Grant) error {
	decision := "deny"
	if approve {
		decision = "approve"
	}
	return c.postJSON(ctx, "/plugins/permissions/decide",
		map[string]any{"plugin": pluginName, "decision": decision, "grants": grants}, nil)
}

// pluginRuleStates reads the rules on the plugin's own role: what each
// (action, resource) stands at. A role that does not exist yet has none.
// A conditional deny is not an answer to the whole permission, so it is
// skipped, as the server does.
func (c *Client) pluginRuleStates(ctx context.Context, pluginName string) (map[Grant]PermissionState, error) {
	data, err := c.query(ctx,
		`{ groupRoles(filter: {name: {_eq: `+gqlStr("plugin:"+pluginName)+`}}) { id } }`, nil)
	if err != nil {
		return nil, err
	}
	var roles struct {
		GroupRoles []map[string]any `json:"groupRoles"`
	}
	if err := json.Unmarshal(data, &roles); err != nil {
		return nil, fmt.Errorf("accessrequests: decode plugin role: %w", err)
	}
	if len(roles.GroupRoles) == 0 {
		return nil, nil
	}
	data, err = c.query(ctx,
		`{ rolePermissions(filter: {groupRoleId: {_eq: `+gqlStr(asString(roles.GroupRoles[0]["id"]))+`}}) { resource action effect conditions } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		RolePermissions []struct {
			Grant
			Effect     string `json:"effect"`
			Conditions any    `json:"conditions"`
		} `json:"rolePermissions"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode plugin rules: %w", err)
	}
	out := map[Grant]PermissionState{}
	for _, r := range rows.RolePermissions {
		g := r.Grant.fold()
		switch {
		case r.Effect == "deny" && r.Conditions == nil:
			out[g] = Denied // deny wins over an allow beside it
		case r.Effect == "allow" && out[g] == "":
			out[g] = Granted
		}
	}
	return out, nil
}

func (g Grant) fold() Grant {
	return Grant{Resource: strings.ToLower(g.Resource), Action: strings.ToLower(g.Action)}
}
