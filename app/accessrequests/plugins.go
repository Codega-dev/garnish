package accessrequests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// RoleTemplate is one role template a plugin ships: instantiated per
// group by POST /plugins/enable.
type RoleTemplate struct {
	Name   string  `json:"name"`
	Grants []Grant `json:"grants"`
}

// PluginSummary is what the plugins page shows per plugin: the permissions
// it declares and where each stands, the role templates it ships, and the
// status (needs-permissions renders like needs-schema).
type PluginSummary struct {
	Name          string
	Status        string
	StatusMessage string
	Permissions   []Permission
	Templates     []RoleTemplate
}

// Group is one group row the caller can see: the enable picker lists
// these, and the module gate (a grant reaching the group) decides.
type Group struct {
	ID   string
	Name string
}

// PluginSummary loads one plugin's access summary: the declared manifest and
// the templates from its registration row, and each permission's state from
// its plugin:<name> role.
func (c *Client) PluginSummary(ctx context.Context, pluginName string) (*PluginSummary, error) {
	data, err := c.query(ctx,
		`{ plugins(filter: {name: {_eq: `+gqlStr(pluginName)+`}}) { name status statusMessage declaredPermissions declaredRoles } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		Plugins []map[string]any `json:"plugins"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode plugin: %w", err)
	}
	if len(rows.Plugins) == 0 {
		return nil, fmt.Errorf("accessrequests: unknown plugin %q", pluginName)
	}
	p := rows.Plugins[0]
	sum := &PluginSummary{
		Name:          asString(p["name"]),
		Status:        asString(p["status"]),
		StatusMessage: asString(p["statusMessage"]),
		Templates:     parseTemplates(jsonText(p["declaredRoles"])),
	}
	states, err := c.pluginRuleStates(ctx, pluginName)
	if err != nil {
		return nil, err
	}
	for _, g := range parseGrants(jsonText(p["declaredPermissions"])) {
		state := states[g.fold()]
		if state == "" {
			state = Waiting
		}
		sum.Permissions = append(sum.Permissions, Permission{Grant: g, State: state})
	}
	return sum, nil
}

func parseTemplates(raw string) []RoleTemplate {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []RoleTemplate
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

// ListGroups returns the groups the caller can see: the enable picker
// lists these (the /plugins/enable module gate — a grant reaching the
// group — decides each attempt).
func (c *Client) ListGroups(ctx context.Context) ([]Group, error) {
	data, err := c.query(ctx, `{ groups { id name } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		Groups []map[string]any `json:"groups"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode groups: %w", err)
	}
	out := make([]Group, 0, len(rows.Groups))
	for _, g := range rows.Groups {
		out = append(out, Group{ID: asString(g["id"]), Name: asString(g["name"])})
	}
	return out, nil
}
