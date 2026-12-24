package access

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	clientTimeout = 30 * time.Second
	maxBody       = 8 << 20
)

// Client talks to one omni server's GraphQL endpoint for the Access page:
// groups, memberships, the users and group roles behind them, their deny
// rules, and deleting one membership.
type Client struct {
	GQL    string // GraphQL endpoint, e.g. http://host:8080/query
	APIKey string
	HTTP   *http.Client
}

// New derives a client from the app-settings server URL (which points at
// the GraphQL path) and the data token.
func New(serverURL, apiKey string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil {
		return nil, fmt.Errorf("access: parse server URL %q: %w", serverURL, err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("access: server URL %q needs a scheme and host", serverURL)
	}
	return &Client{
		GQL:    u.String(),
		APIKey: apiKey,
		HTTP:   &http.Client{Timeout: clientTimeout},
	}, nil
}

type gqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// query POSTs a GraphQL document and returns the raw data payload. A
// server refusal (a GraphQL error) comes back as an error whose text is
// the server's reason.
func (c *Client) query(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error) {
	body, err := json.Marshal(gqlRequest{Query: document, Variables: vars})
	if err != nil {
		return nil, fmt.Errorf("access: encode query: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.GQL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("access: build query: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("access: query %s: %w", c.GQL, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("access: read query response: %w", err)
	}
	var gr gqlResponse
	if err := json.Unmarshal(raw, &gr); err != nil {
		if resp.StatusCode != http.StatusOK {
			var refusal struct {
				Error   string `json:"error"`
				Message string `json:"message"`
			}
			if json.Unmarshal(raw, &refusal) == nil {
				if refusal.Error != "" {
					return nil, errors.New(refusal.Error)
				}
				if refusal.Message != "" {
					return nil, errors.New(refusal.Message)
				}
			}
			return nil, fmt.Errorf("access: server returned HTTP %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("access: decode query response: %w", err)
	}
	if len(gr.Errors) > 0 {
		return nil, errors.New(gr.Errors[0].Message)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("access: server returned HTTP %d", resp.StatusCode)
	}
	return gr.Data, nil
}

// ListGroups returns every group the caller can see, leaving out personal
// groups (kind = personal).
func (c *Client) ListGroups(ctx context.Context) ([]Group, error) {
	data, err := c.query(ctx, `{ groups { id name path kind } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		Groups []map[string]any `json:"groups"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("access: decode groups: %w", err)
	}
	out := make([]Group, 0, len(rows.Groups))
	for _, g := range rows.Groups {
		kind := asString(g["kind"])
		if kind == "personal" {
			continue
		}
		out = append(out, Group{
			ID:   asString(g["id"]),
			Name: asString(g["name"]),
			Path: asString(g["path"]),
			Kind: kind,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// ListMemberships returns the memberships in the given groups, with each
// membership's user, role (including whether it is an exception role and
// whether it carries deny rules) and group resolved.
func (c *Client) ListMemberships(ctx context.Context, groupIDs []string) ([]Member, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	groupLits := quoteList(groupIDs)
	data, err := c.query(ctx,
		`{ memberships(filter: {groupId: {_in: [`+groupLits+`]}}) { id userId groupId groupRoleId origin } }`, nil)
	if err != nil {
		return nil, err
	}
	var mrows struct {
		Memberships []map[string]any `json:"memberships"`
	}
	if err := json.Unmarshal(data, &mrows); err != nil {
		return nil, fmt.Errorf("access: decode memberships: %w", err)
	}
	if len(mrows.Memberships) == 0 {
		return nil, nil
	}

	userIDs := uniqueField(mrows.Memberships, "userId")
	roleIDs := uniqueField(mrows.Memberships, "groupRoleId")
	groupIDs = append([]string(nil), groupIDs...)
	seenGroups := map[string]bool{}
	for _, id := range groupIDs {
		seenGroups[id] = true
	}
	for _, m := range mrows.Memberships {
		if id := asString(m["groupId"]); id != "" && !seenGroups[id] {
			seenGroups[id] = true
			groupIDs = append(groupIDs, id)
		}
	}

	users := map[string]map[string]any{}
	if len(userIDs) > 0 {
		data, err := c.query(ctx,
			`{ users(filter: {id: {_in: [`+quoteList(userIDs)+`]}}) { id name email kind disabled } }`, nil)
		if err != nil {
			return nil, err
		}
		var rows struct {
			Users []map[string]any `json:"users"`
		}
		if err := json.Unmarshal(data, &rows); err != nil {
			return nil, fmt.Errorf("access: decode users: %w", err)
		}
		for _, u := range rows.Users {
			users[asString(u["id"])] = u
		}
	}

	roles := map[string]map[string]any{}
	if len(roleIDs) > 0 {
		data, err := c.query(ctx,
			`{ groupRoles(filter: {id: {_in: [`+quoteList(roleIDs)+`]}}) { id groupId name origin } }`, nil)
		if err != nil {
			return nil, err
		}
		var rows struct {
			GroupRoles []map[string]any `json:"groupRoles"`
		}
		if err := json.Unmarshal(data, &rows); err != nil {
			return nil, fmt.Errorf("access: decode group roles: %w", err)
		}
		for _, r := range rows.GroupRoles {
			roles[asString(r["id"])] = r
		}
	}

	denies := map[string]bool{}
	if len(roleIDs) > 0 {
		data, err := c.query(ctx,
			`{ rolePermissions(filter: {groupRoleId: {_in: [`+quoteList(roleIDs)+`]}, effect: {_eq: "deny"}}) { groupRoleId } }`, nil)
		if err != nil {
			return nil, err
		}
		var rows struct {
			RolePermissions []map[string]any `json:"rolePermissions"`
		}
		if err := json.Unmarshal(data, &rows); err != nil {
			return nil, fmt.Errorf("access: decode deny rules: %w", err)
		}
		for _, r := range rows.RolePermissions {
			denies[asString(r["groupRoleId"])] = true
		}
	}

	groups := map[string]map[string]any{}
	data, err = c.query(ctx,
		`{ groups(filter: {id: {_in: [`+quoteList(groupIDs)+`]}}) { id name path } }`, nil)
	if err != nil {
		return nil, err
	}
	var grows struct {
		Groups []map[string]any `json:"groups"`
	}
	if err := json.Unmarshal(data, &grows); err != nil {
		return nil, fmt.Errorf("access: decode membership groups: %w", err)
	}
	for _, g := range grows.Groups {
		groups[asString(g["id"])] = g
	}

	out := make([]Member, 0, len(mrows.Memberships))
	for _, m := range mrows.Memberships {
		uid := asString(m["userId"])
		gid := asString(m["groupId"])
		rid := asString(m["groupRoleId"])
		u := users[uid]
		r := roles[rid]
		g := groups[gid]
		origin := asString(r["origin"])
		out = append(out, Member{
			MembershipID:  asString(m["id"]),
			UserID:        uid,
			Name:          asString(u["name"]),
			Email:         asString(u["email"]),
			Kind:          asString(u["kind"]),
			Disabled:      asBool(u["disabled"]),
			GroupID:       gid,
			GroupName:     asString(g["name"]),
			GroupPath:     asString(g["path"]),
			RoleID:        rid,
			RoleName:      asString(r["name"]),
			RoleException: origin != "",
			RoleDenies:    denies[rid],
			Origin:        asString(m["origin"]),
		})
	}
	return out, nil
}

// DeleteMembership removes one membership by id.
func (c *Client) DeleteMembership(ctx context.Context, membershipID string) error {
	_, err := c.query(ctx,
		`mutation($id: ID!){ deleteMemberships(id: $id) }`,
		map[string]any{"id": membershipID})
	return err
}

func quoteList(ids []string) string {
	lits := make([]string, 0, len(ids))
	for _, id := range ids {
		lits = append(lits, gqlStr(id))
	}
	return strings.Join(lits, ",")
}

func uniqueField(rows []map[string]any, field string) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range rows {
		id := asString(r[field])
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func gqlStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	case json.Number:
		return x.String()
	default:
		return fmt.Sprint(x)
	}
}

func asBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.EqualFold(x, "true")
	default:
		return false
	}
}
