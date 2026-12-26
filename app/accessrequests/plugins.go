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

// PluginSummary is what the plugins page shows per plugin: the declared
// manifest and what of it is granted (granted, pending, with the open
// request linked), the role templates it ships, and the trust/status
// state (needs-permissions renders like needs-schema).
type PluginSummary struct {
	Name          string
	Status        string
	StatusMessage string
	Declared      []Grant
	Granted       []Grant
	Pending       []Grant
	Templates     []RoleTemplate
	OpenRequestID string
}

// Group is one group row the caller can see: the enable picker lists
// these, and the module gate (a grant reaching the group) decides.
type Group struct {
	ID   string
	Name string
}

// PluginSummary loads one plugin's access summary: the declared manifest
// from its registration row, the templates it ships, its open request, and
// the granted/pending split read off its plugin:<name> role.
func (c *Client) PluginSummary(ctx context.Context, pluginName string) (*PluginSummary, error) {
	data, err := c.query(ctx,
		`{ plugins(filter: {name: {_eq: `+gqlStr(pluginName)+`}}) { name status statusMessage identity declaredPermissions declaredRoles } }`, nil)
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
		Declared:      parseGrants(jsonText(p["declaredPermissions"])),
		Templates:     parseTemplates(jsonText(p["declaredRoles"])),
		OpenRequestID: parseOpenRequest(asString(p["statusMessage"])),
	}
	if sum.OpenRequestID == "" {
		sum.OpenRequestID = c.openPluginRequestID(ctx, asString(p["identity"]))
	}
	held, err := c.roleGrantsByName(ctx, "plugin:"+pluginName)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, g := range held {
		have[strings.ToLower(g.Action)+" "+strings.ToLower(g.Resource)] = true
	}
	for _, g := range sum.Declared {
		if have[strings.ToLower(g.Action)+" "+strings.ToLower(g.Resource)] {
			sum.Granted = append(sum.Granted, g)
		} else {
			sum.Pending = append(sum.Pending, g)
		}
	}
	return sum, nil
}

// roleGrantsByName returns the allow-rules on the named role, or nil when
// the role does not exist yet (nothing granted).
func (c *Client) roleGrantsByName(ctx context.Context, roleName string) ([]Grant, error) {
	data, err := c.query(ctx,
		`{ groupRoles(filter: {name: {_eq: `+gqlStr(roleName)+`}}) { id } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		GroupRoles []map[string]any `json:"groupRoles"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode plugin role: %w", err)
	}
	if len(rows.GroupRoles) == 0 {
		return nil, nil
	}
	return c.RoleRules(ctx, asString(rows.GroupRoles[0]["id"]))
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

// openPluginRequestID finds the open request the server filed for a
// plugin's account. The status message links it only while the status is
// needs-permissions; a needs-schema plugin has a request too, and its
// message says something else. A caller who may not read the requests gets
// "", the same as none open, so the rest of the summary still loads.
func (c *Client) openPluginRequestID(ctx context.Context, identity string) string {
	if strings.TrimSpace(identity) == "" {
		return ""
	}
	open, err := c.ListRequests(ctx, "requested")
	if err != nil {
		return ""
	}
	for _, r := range open {
		if r.Origin == "plugin" && r.PrincipalID == identity {
			return r.ID
		}
	}
	return ""
}

// parseOpenRequest reads the open request id the server links in the
// plugin's status message ("… access request <id>"), or "".
func parseOpenRequest(statusMessage string) string {
	const marker = "access request "
	i := strings.LastIndex(statusMessage, marker)
	if i < 0 {
		return ""
	}
	rest := strings.TrimSpace(statusMessage[i+len(marker):])
	if rest == "" {
		return ""
	}
	return strings.Fields(rest)[0]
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
