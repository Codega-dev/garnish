package accessrequests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// ListRequests returns the access requests visible to the caller: one
// list for both origins (human and plugin), scoped by what the caller
// can see. state is "" for every request or a workflow state name to
// keep; the server has no filter on a state's name, so it applies here.
func (c *Client) ListRequests(ctx context.Context, state string) ([]Request, error) {
	data, err := c.query(ctx,
		`{ accessRequests { `+requestFields+` } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		Requests []map[string]any `json:"accessRequests"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode requests: %w", err)
	}
	out := make([]Request, 0, len(rows.Requests))
	for _, t := range rows.Requests {
		req := requestFromRow(t)
		if want := strings.TrimSpace(state); want != "" && req.State != want {
			continue
		}
		out = append(out, req)
	}
	c.namePlugins(ctx, out)
	return out, nil
}

// GetRequest loads one request with its comments, so the approval card
// can show who asked, what is asked, and the mode choice — plus the
// deny warning the server files on role requests for deny-carrying
// roles.
func (c *Client) GetRequest(ctx context.Context, id string) (*Request, error) {
	data, err := c.query(ctx,
		`{ accessRequests(filter: {id: {_eq: `+gqlStr(id)+`}}) { `+requestFields+` } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		Requests []map[string]any `json:"accessRequests"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode request: %w", err)
	}
	if len(rows.Requests) == 0 {
		return nil, fmt.Errorf("accessrequests: unknown request")
	}
	named := []Request{requestFromRow(rows.Requests[0])}
	c.namePlugins(ctx, named)
	req := named[0]
	comments, err := c.requestComments(ctx, id)
	if err != nil {
		return nil, err
	}
	req.Comments = comments
	return &req, nil
}

// requestFields selects one access request. The principal, role, grants and
// origin columns belong to the AccessRequests kind, so the read goes through
// its own accessRequests field: the shared tickets field has none of them
// and the server refuses the whole query. state is a relation, read by name.
const requestFields = `id groupId title state { name } principalId groupRoleId grants origin ` +
	`principal { name email } group { name } groupRole { name }`

func requestFromRow(t map[string]any) Request {
	raw := jsonText(t["grants"])
	state, _ := t["state"].(map[string]any)
	principal, _ := t["principal"].(map[string]any)
	group, _ := t["group"].(map[string]any)
	role, _ := t["groupRole"].(map[string]any)
	who := asString(principal["name"])
	if strings.TrimSpace(who) == "" {
		who = asString(principal["email"])
	}
	return Request{
		ID:          asString(t["id"]),
		GroupID:     asString(t["groupId"]),
		GroupName:   asString(group["name"]),
		Title:       asString(t["title"]),
		State:       asString(state["name"]),
		PrincipalID: asString(t["principalId"]),
		Principal:   who,
		RoleID:      asString(t["groupRoleId"]),
		RoleName:    asString(role["name"]),
		GrantsRaw:   raw,
		Grants:      parseGrants(raw),
		Origin:      asString(t["origin"]),
	}
}

// namePlugins fills PluginName on the plugin requests: the plugin whose
// account filed each one. A caller who may not read the plugins keeps the
// names empty, and the rows show their titles.
func (c *Client) namePlugins(ctx context.Context, reqs []Request) {
	var ids []string
	for _, r := range reqs {
		if r.Plugin() && r.PrincipalID != "" {
			ids = append(ids, gqlStr(r.PrincipalID))
		}
	}
	if len(ids) == 0 {
		return
	}
	data, err := c.query(ctx,
		`{ plugins(filter: {identity: {_in: [`+strings.Join(ids, ",")+`]}}) { name identity } }`, nil)
	if err != nil {
		return
	}
	var rows struct {
		Plugins []map[string]any `json:"plugins"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return
	}
	names := map[string]string{}
	for _, p := range rows.Plugins {
		names[asString(p["identity"])] = asString(p["name"])
	}
	for i, r := range reqs {
		if r.Plugin() {
			reqs[i].PluginName = names[r.PrincipalID]
		}
	}
}

// ExtendTargets lists the roles a person's grants request can be added to:
// the request's own group's roles, exception roles left out. A role request,
// or one with no group, has none. A plugin request has none either: it only
// ever goes to the plugin's own role, which ApprovePlugin finds.
func (c *Client) ExtendTargets(ctx context.Context, r Request) ([]Role, error) {
	if r.Plugin() || r.Shape() != "grants" || strings.TrimSpace(r.GroupID) == "" {
		return nil, nil
	}
	roles, err := c.ListRoles(ctx, r.GroupID)
	if err != nil {
		return nil, err
	}
	var out []Role
	for _, role := range roles {
		if !role.Exception() {
			out = append(out, role)
		}
	}
	return out, nil
}

// requestComments loads the ticket's comments for the approval card.
func (c *Client) requestComments(ctx context.Context, ticketID string) ([]Comment, error) {
	data, err := c.query(ctx,
		`{ ticketComments(filter: {ticketId: {_eq: `+gqlStr(ticketID)+`}}) { id body authorId } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		TicketComments []map[string]any `json:"ticketComments"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode comments: %w", err)
	}
	out := make([]Comment, 0, len(rows.TicketComments))
	for _, m := range rows.TicketComments {
		out = append(out, Comment{ID: asString(m["id"]), Body: asString(m["body"]), Author: asString(m["authorId"])})
	}
	return out, nil
}

// requestInput validates the create shape the server enforces: exactly
// one of group_role_id and grants. Both set or neither set is a caller
// bug, rejected here before the round trip.
func requestInput(groupID, title, roleID string, grants []Grant) (map[string]any, error) {
	hasRole := strings.TrimSpace(roleID) != ""
	hasGrants := len(grants) > 0
	if hasRole == hasGrants {
		return nil, fmt.Errorf("accessrequests: exactly one of group_role_id and grants must be set")
	}
	input := map[string]any{"groupId": groupID, "title": title, "origin": "human"}
	if hasRole {
		input["groupRoleId"] = roleID
	} else {
		raw, err := json.Marshal(grants)
		if err != nil {
			return nil, fmt.Errorf("accessrequests: encode grants: %w", err)
		}
		input["grants"] = string(raw)
	}
	return input, nil
}

// FileRoleRequest files an AccessRequests ticket asking to join a role
// in a group. The title names the role so the queue reads plainly.
func (c *Client) FileRoleRequest(ctx context.Context, groupID, roleID, roleName string) (string, error) {
	input, err := requestInput(groupID, "Request access: join "+roleName, roleID, nil)
	if err != nil {
		return "", err
	}
	rec, err := c.mutate(ctx,
		`mutation($input: AccessRequestsCreateInput!){ createAccessRequests(input: $input){ id } }`,
		map[string]any{"input": input})
	if err != nil {
		return "", err
	}
	return asString(rec["id"]), nil
}

// FileGrantsRequest files an AccessRequests ticket for grants no
// existing role covers: the "none of these fit" branch that collects a
// wanted resource and action list.
func (c *Client) FileGrantsRequest(ctx context.Context, groupID, title string, grants []Grant) (string, error) {
	input, err := requestInput(groupID, title, "", grants)
	if err != nil {
		return "", err
	}
	rec, err := c.mutate(ctx,
		`mutation($input: AccessRequestsCreateInput!){ createAccessRequests(input: $input){ id } }`,
		map[string]any{"input": input})
	if err != nil {
		return "", err
	}
	return asString(rec["id"]), nil
}
