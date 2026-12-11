package accessrequests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// ListRequests returns the access requests visible to the caller: one
// list for both origins (human and plugin), scoped by what the caller
// can see. state is "" for open (requested) requests or a workflow
// state name to filter to.
func (c *Client) ListRequests(ctx context.Context, state string) ([]Request, error) {
	filter := ""
	if strings.TrimSpace(state) != "" {
		filter = `(filter: {state: {_eq: ` + gqlStr(state) + `}})`
	}
	data, err := c.query(ctx,
		`{ tickets`+filter+` { id groupId title kind state principalId groupRoleId grants origin } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		Tickets []map[string]any `json:"tickets"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode requests: %w", err)
	}
	out := make([]Request, 0, len(rows.Tickets))
	for _, t := range rows.Tickets {
		if asString(t["kind"]) != "" && asString(t["kind"]) != "accessrequests" {
			continue
		}
		out = append(out, requestFromRow(t))
	}
	return out, nil
}

// GetRequest loads one request with its comments, so the approval card
// can show who asked, what is asked, and the mode choice — plus the
// deny warning the server files on role requests for deny-carrying
// roles.
func (c *Client) GetRequest(ctx context.Context, id string) (*Request, error) {
	data, err := c.query(ctx,
		`{ tickets(filter: {id: {_eq: `+gqlStr(id)+`}}) { id groupId title kind state principalId groupRoleId grants origin } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		Tickets []map[string]any `json:"tickets"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("accessrequests: decode request: %w", err)
	}
	if len(rows.Tickets) == 0 {
		return nil, fmt.Errorf("accessrequests: unknown request")
	}
	req := requestFromRow(rows.Tickets[0])
	comments, err := c.requestComments(ctx, id)
	if err != nil {
		return nil, err
	}
	req.Comments = comments
	return &req, nil
}

func requestFromRow(t map[string]any) Request {
	raw := jsonText(t["grants"])
	return Request{
		ID:          asString(t["id"]),
		GroupID:     asString(t["groupId"]),
		Title:       asString(t["title"]),
		State:       asString(t["state"]),
		PrincipalID: asString(t["principalId"]),
		RoleID:      asString(t["groupRoleId"]),
		GrantsRaw:   raw,
		Grants:      parseGrants(raw),
		Origin:      asString(t["origin"]),
	}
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
