package access

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"example.com/garnish/app/server/schemaadmin"
	"github.com/ricochet2200/glimmer/predicate"
)

// LoadCatalogInputs reads the schema fragments (their DSL), the plugins'
// handler lists and the declared channels, returning the catalog inputs.
// Schema fragments give the tables (Describe per fragment) and channels
// (parsed from each fragment's DSL); plugins come from the plugins table.
func (c *Client) LoadCatalogInputs(ctx context.Context, schema *schemaadmin.Client) (CatalogInput, error) {
	if schema == nil {
		return CatalogInput{}, fmt.Errorf("access: schema client is nil")
	}
	frags, err := schema.Fragments(ctx)
	if err != nil {
		return CatalogInput{}, err
	}
	var in CatalogInput
	for _, f := range frags {
		resp, err := schema.Describe(ctx, f.DSL)
		if err != nil {
			return CatalogInput{}, err
		}
		for _, td := range resp.Tables {
			in.Tables = append(in.Tables, SchemaTable{Name: td.Name, IsTicket: td.IsTicket, Fragment: f.Name})
			ct := ConditionTable{Name: td.Name}
			for _, fd := range td.Fields {
				ct.Columns = append(ct.Columns, TableColumn{Name: fd.Name, Type: fd.Type, EnumValues: fd.EnumValues})
			}
			if in.ConditionTables == nil {
				in.ConditionTables = map[string]ConditionTable{}
			}
			in.ConditionTables[strings.ToLower(td.Name)] = ct
		}
		for _, ch := range parseChannels(f.DSL) {
			in.Channels = append(in.Channels, ch)
		}
	}
	data, err := c.query(ctx, `{ plugins { name handlers } }`, nil)
	if err != nil {
		return CatalogInput{}, err
	}
	var rows struct {
		Plugins []map[string]any `json:"plugins"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return CatalogInput{}, fmt.Errorf("access: decode plugins: %w", err)
	}
	for _, p := range rows.Plugins {
		in.Plugins = append(in.Plugins, PluginHandlers{Plugin: asString(p["name"]), Handlers: stringList(p["handlers"])})
	}
	sort.Slice(in.Plugins, func(i, j int) bool { return in.Plugins[i].Plugin < in.Plugins[j].Plugin })
	return in, nil
}

// parseChannels extracts channel declarations from a fragment's DSL:
// lines `channel <name> ...` with an `access open` block marking open ones.
func parseChannels(dsl string) []ChannelDecl {
	var out []ChannelDecl
	lines := strings.Split(dsl, "\n")
	for i := 0; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(t, "channel ") {
			continue
		}
		rest := strings.TrimPrefix(t, "channel ")
		name := strings.Fields(rest)[0]
		open := false
		for j := i + 1; j < len(lines) && j <= i+6; j++ {
			b := strings.TrimSpace(lines[j])
			if strings.HasPrefix(b, "access open") {
				open = true
			}
			if strings.HasPrefix(b, "}") {
				break
			}
		}
		out = append(out, ChannelDecl{Name: name, Open: open})
	}
	return out
}

func stringList(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			out = append(out, asString(e))
		}
		return out
	case []string:
		return append([]string(nil), x...)
	case string:
		var arr []string
		if json.Unmarshal([]byte(x), &arr) == nil {
			return arr
		}
		return []string{x}
	}
	return nil
}

// ListRoles returns the roles defined in a group, with member counts and
// deny flags.
func (c *Client) ListRoles(ctx context.Context, groupID string) ([]RoleSummary, error) {
	data, err := c.query(ctx,
		`{ groupRoles(filter: {groupId: {_eq: `+gqlStr(groupID)+`}}) { id groupId name template origin } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		GroupRoles []map[string]any `json:"groupRoles"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("access: decode roles: %w", err)
	}
	roles := make([]RoleSummary, 0, len(rows.GroupRoles))
	for _, r := range rows.GroupRoles {
		roles = append(roles, RoleSummary{
			ID:       asString(r["id"]),
			GroupID:  asString(r["groupId"]),
			Name:     asString(r["name"]),
			Template: asString(r["template"]),
			Origin:   asString(r["origin"]),
		})
	}
	sort.Slice(roles, func(i, j int) bool { return roles[i].Name < roles[j].Name })
	if len(roles) == 0 {
		return roles, nil
	}
	ids := make([]string, 0, len(roles))
	for _, r := range roles {
		ids = append(ids, r.ID)
	}
	// Member counts.
	mdata, err := c.query(ctx,
		`{ memberships(filter: {groupRoleId: {_in: [`+quoteList(ids)+`]}}) { groupRoleId } }`, nil)
	if err != nil {
		return nil, err
	}
	var mrows struct {
		Memberships []map[string]any `json:"memberships"`
	}
	if err := json.Unmarshal(mdata, &mrows); err != nil {
		return nil, fmt.Errorf("access: decode role memberships: %w", err)
	}
	counts := map[string]int{}
	for _, m := range mrows.Memberships {
		counts[asString(m["groupRoleId"])]++
	}
	for i := range roles {
		roles[i].MemberCount = counts[roles[i].ID]
	}
	// Deny flags.
	ddata, err := c.query(ctx,
		`{ rolePermissions(filter: {groupRoleId: {_in: [`+quoteList(ids)+`]}, effect: {_eq: "deny"}}) { groupRoleId } }`, nil)
	if err != nil {
		return nil, err
	}
	var drows struct {
		RolePermissions []map[string]any `json:"rolePermissions"`
	}
	if err := json.Unmarshal(ddata, &drows); err != nil {
		return nil, fmt.Errorf("access: decode role denies: %w", err)
	}
	for _, d := range drows.RolePermissions {
		for i := range roles {
			if roles[i].ID == asString(d["groupRoleId"]) {
				roles[i].HasDeny = true
			}
		}
	}
	return roles, nil
}

// LoadRole loads one role with its rules and member count.
func (c *Client) LoadRole(ctx context.Context, roleID string) (RoleDetail, error) {
	data, err := c.query(ctx,
		`{ groupRoles(filter: {id: {_eq: `+gqlStr(roleID)+`}}) { id groupId name template origin } }`, nil)
	if err != nil {
		return RoleDetail{}, err
	}
	var rows struct {
		GroupRoles []map[string]any `json:"groupRoles"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return RoleDetail{}, fmt.Errorf("access: decode role: %w", err)
	}
	if len(rows.GroupRoles) == 0 {
		return RoleDetail{}, fmt.Errorf("access: role %s not found", roleID)
	}
	r := rows.GroupRoles[0]
	detail := RoleDetail{
		ID:       asString(r["id"]),
		GroupID:  asString(r["groupId"]),
		Name:     asString(r["name"]),
		Template: asString(r["template"]),
		Origin:   asString(r["origin"]),
	}
	rdata, err := c.query(ctx,
		`{ rolePermissions(filter: {groupRoleId: {_eq: `+gqlStr(roleID)+`}}) { id resource action effect conditions } }`, nil)
	if err != nil {
		return RoleDetail{}, err
	}
	var rrows struct {
		RolePermissions []map[string]any `json:"rolePermissions"`
	}
	if err := json.Unmarshal(rdata, &rrows); err != nil {
		return RoleDetail{}, fmt.Errorf("access: decode role rules: %w", err)
	}
	for _, ru := range rrows.RolePermissions {
		var cond *predicate.Node
		if raw, ok := ru["conditions"].(map[string]any); ok {
			var n predicate.Node
			if b, err := json.Marshal(raw); err == nil && json.Unmarshal(b, &n) == nil {
				cond = &n
			}
		}
		detail.Rules = append(detail.Rules, Rule{
			ID:          asString(ru["id"]),
			Resource:    asString(ru["resource"]),
			Action:      asString(ru["action"]),
			Effect:      asString(ru["effect"]),
			Conditional: ru["conditions"] != nil,
			Condition:   cond,
		})
	}
	mdata, err := c.query(ctx,
		`{ memberships(filter: {groupRoleId: {_eq: `+gqlStr(roleID)+`}}) { id } }`, nil)
	if err != nil {
		return RoleDetail{}, err
	}
	var mrows struct {
		Memberships []map[string]any `json:"memberships"`
	}
	if err := json.Unmarshal(mdata, &mrows); err != nil {
		return RoleDetail{}, fmt.Errorf("access: decode role members: %w", err)
	}
	detail.MemberCount = len(mrows.Memberships)
	return detail, nil
}

// ApplyChanges applies changes one after another, stopping at the first
// refusal and returning which were applied.
func (c *Client) ApplyChanges(ctx context.Context, roleID string, changes []Change) (applied []Change, err error) {
	for _, ch := range changes {
		var e error
		switch ch.Kind {
		case ChangeCreate:
			input := map[string]any{"groupRoleId": roleID, "resource": ch.Resource, "action": ch.Action, "effect": ch.Effect}
			if ch.HasCondition {
				input["conditions"] = ch.Condition
			}
			_, e = c.query(ctx,
				`mutation($input: RolePermissionsCreateInput!){ createRolePermissions(input: $input){ id } }`,
				map[string]any{"input": input})
		case ChangeUpdate:
			input := map[string]any{"effect": ch.Effect}
			if ch.HasCondition {
				input["conditions"] = ch.Condition
			} else {
				input["conditions"] = nil
			}
			_, e = c.query(ctx,
				`mutation($id: ID!, $input: RolePermissionsUpdateInput!){ updateRolePermissions(id: $id, input: $input){ id } }`,
				map[string]any{"id": ch.RuleID, "input": input})
		case ChangeDelete:
			_, e = c.query(ctx, `mutation($id: ID!){ deleteRolePermissions(id: $id) }`,
				map[string]any{"id": ch.RuleID})
		}
		if e != nil {
			return applied, e
		}
		applied = append(applied, ch)
	}
	return applied, nil
}

// CreateRole creates a role in a group and returns its id.
func (c *Client) CreateRole(ctx context.Context, groupID, name string) (string, error) {
	data, err := c.query(ctx,
		`mutation($input: GroupRolesCreateInput!){ createGroupRoles(input: $input){ id } }`,
		map[string]any{"input": map[string]any{"groupId": groupID, "name": name}})
	if err != nil {
		return "", err
	}
	var out struct {
		CreateGroupRoles struct {
			ID string `json:"id"`
		} `json:"createGroupRoles"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("access: decode create role: %w", err)
	}
	return out.CreateGroupRoles.ID, nil
}

// DeleteRole deletes a role by id.
func (c *Client) DeleteRole(ctx context.Context, roleID string) error {
	_, err := c.query(ctx, `mutation($id: ID!){ deleteGroupRoles(id: $id) }`,
		map[string]any{"id": roleID})
	return err
}
