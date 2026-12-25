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

// ListResources returns the distinct resource values of the
// rolePermissions rows the caller can read, sorted.
func (c *Client) ListResources(ctx context.Context) ([]string, error) {
	data, err := c.query(ctx, `{ rolePermissions { resource } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		RolePermissions []map[string]any `json:"rolePermissions"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("access: decode rolePermissions: %w", err)
	}
	return uniqueField(rows.RolePermissions, "resource"), nil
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

// Identity is one linked sign-in method (OAuthIdentities row).
type Identity struct {
	Provider string
	Created  string
}

// APIKey is one ApiKeys row, never its key or hash.
type APIKey struct {
	ID       string
	Name     string
	LastUsed string
	Expires  string
}

// OAuthGrant is one non-revoked OAuthGrants row, with the client's
// registered name resolved from OAuthClients.
type OAuthGrant struct {
	ClientName string
	Created    string
	Expires    string
}

// Person is everything one account holds: the account itself, its
// memberships across all groups, and its sign-in methods, API keys and
// AI client grants. Each list carries an availability flag: a server
// refusal of one list marks it not available without failing the others.
type Person struct {
	ID                  string
	Name                string
	Email               string
	Kind                string
	Disabled            bool
	Created             string
	Memberships         []Member
	Identities          []Identity
	IdentitiesAvailable bool
	Keys                []APIKey
	KeysAvailable       bool
	Grants              []OAuthGrant
	GrantsAvailable     bool
}

// Person loads one account by id. The four lists are fetched separately;
// a refusal of one list marks it not available without failing the
// others. Only a failure to load the account itself is an error.
func (c *Client) Person(ctx context.Context, userID string) (Person, error) {
	data, err := c.query(ctx,
		`{ users(filter: {id: {_eq: `+gqlStr(userID)+`}}) { id name email kind disabled createdAt } }`, nil)
	if err != nil {
		return Person{}, err
	}
	var rows struct {
		Users []map[string]any `json:"users"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return Person{}, fmt.Errorf("access: decode person: %w", err)
	}
	if len(rows.Users) == 0 {
		return Person{}, fmt.Errorf("access: no user with id %s", userID)
	}
	u := rows.Users[0]
	p := Person{
		ID: asString(u["id"]), Name: asString(u["name"]), Email: asString(u["email"]),
		Kind: asString(u["kind"]), Disabled: asBool(u["disabled"]), Created: asString(u["createdAt"]),
	}
	p.Memberships, _ = c.personMemberships(ctx, userID)
	p.Identities, p.IdentitiesAvailable = c.personIdentities(ctx, userID)
	p.Keys, p.KeysAvailable = c.personKeys(ctx, userID)
	p.Grants, p.GrantsAvailable = c.personGrants(ctx, userID)
	return p, nil
}

func (c *Client) personMemberships(ctx context.Context, userID string) ([]Member, error) {
	data, err := c.query(ctx,
		`{ memberships(filter: {userId: {_eq: `+gqlStr(userID)+`}}) { id userId groupId groupRoleId origin } }`, nil)
	if err != nil {
		return nil, err
	}
	var mrows struct {
		Memberships []map[string]any `json:"memberships"`
	}
	if err := json.Unmarshal(data, &mrows); err != nil {
		return nil, fmt.Errorf("access: decode person memberships: %w", err)
	}
	if len(mrows.Memberships) == 0 {
		return nil, nil
	}
	roleIDs := uniqueField(mrows.Memberships, "groupRoleId")
	groupIDs := uniqueField(mrows.Memberships, "groupId")
	roles := map[string]map[string]any{}
	if len(roleIDs) > 0 {
		data, err := c.query(ctx,
			`{ groupRoles(filter: {id: {_in: [`+quoteList(roleIDs)+`]}}) { id name origin } }`, nil)
		if err != nil {
			return nil, err
		}
		var rrows struct {
			GroupRoles []map[string]any `json:"groupRoles"`
		}
		if err := json.Unmarshal(data, &rrows); err != nil {
			return nil, fmt.Errorf("access: decode person roles: %w", err)
		}
		for _, r := range rrows.GroupRoles {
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
		var drows struct {
			RolePermissions []map[string]any `json:"rolePermissions"`
		}
		if err := json.Unmarshal(data, &drows); err != nil {
			return nil, fmt.Errorf("access: decode person deny rules: %w", err)
		}
		for _, r := range drows.RolePermissions {
			denies[asString(r["groupRoleId"])] = true
		}
	}
	groups := map[string]map[string]any{}
	if len(groupIDs) > 0 {
		data, err := c.query(ctx,
			`{ groups(filter: {id: {_in: [`+quoteList(groupIDs)+`]}}) { id name path } }`, nil)
		if err != nil {
			return nil, err
		}
		var grows struct {
			Groups []map[string]any `json:"groups"`
		}
		if err := json.Unmarshal(data, &grows); err != nil {
			return nil, fmt.Errorf("access: decode person groups: %w", err)
		}
		for _, g := range grows.Groups {
			groups[asString(g["id"])] = g
		}
	}
	out := make([]Member, 0, len(mrows.Memberships))
	for _, m := range mrows.Memberships {
		rid := asString(m["groupRoleId"])
		gid := asString(m["groupId"])
		r := roles[rid]
		g := groups[gid]
		out = append(out, Member{
			MembershipID:  asString(m["id"]),
			UserID:        asString(m["userId"]),
			GroupID:       gid,
			GroupName:     asString(g["name"]),
			GroupPath:     asString(g["path"]),
			RoleID:        rid,
			RoleName:      asString(r["name"]),
			RoleException: asString(r["origin"]) != "",
			RoleDenies:    denies[rid],
			Origin:        asString(m["origin"]),
		})
	}
	sortMembers(out)
	return out, nil
}

func (c *Client) personIdentities(ctx context.Context, userID string) ([]Identity, bool) {
	data, err := c.query(ctx,
		`{ oAuthIdentities(filter: {userId: {_eq: `+gqlStr(userID)+`}}) { provider createdAt } }`, nil)
	if err != nil {
		return nil, false
	}
	var rows struct {
		OAuthIdentities []map[string]any `json:"oAuthIdentities"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, false
	}
	out := make([]Identity, 0, len(rows.OAuthIdentities))
	for _, r := range rows.OAuthIdentities {
		out = append(out, Identity{Provider: asString(r["provider"]), Created: asString(r["createdAt"])})
	}
	return out, true
}

func (c *Client) personKeys(ctx context.Context, userID string) ([]APIKey, bool) {
	data, err := c.query(ctx,
		`{ apiKeys(filter: {userId: {_eq: `+gqlStr(userID)+`}}) { id name lastUsed expiresAt } }`, nil)
	if err != nil {
		return nil, false
	}
	var rows struct {
		ApiKeys []map[string]any `json:"apiKeys"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, false
	}
	out := make([]APIKey, 0, len(rows.ApiKeys))
	for _, r := range rows.ApiKeys {
		out = append(out, APIKey{ID: asString(r["id"]), Name: asString(r["name"]), LastUsed: asString(r["lastUsed"]), Expires: asString(r["expiresAt"])})
	}
	return out, true
}

func (c *Client) personGrants(ctx context.Context, userID string) ([]OAuthGrant, bool) {
	data, err := c.query(ctx,
		`{ oAuthGrants(filter: {userId: {_eq: `+gqlStr(userID)+`}, revokedAt: {_is_null: true}}) { clientId createdAt expiresAt } }`, nil)
	if err != nil {
		return nil, false
	}
	var rows struct {
		OAuthGrants []map[string]any `json:"oAuthGrants"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, false
	}
	clientIDs := uniqueField(rows.OAuthGrants, "clientId")
	names := map[string]string{}
	if len(clientIDs) > 0 {
		data, err := c.query(ctx,
			`{ oAuthClients(filter: {clientId: {_in: [`+quoteList(clientIDs)+`]}}) { clientId name } }`, nil)
		if err != nil {
			return nil, false
		}
		var crows struct {
			OAuthClients []map[string]any `json:"oAuthClients"`
		}
		if err := json.Unmarshal(data, &crows); err != nil {
			return nil, false
		}
		for _, r := range crows.OAuthClients {
			names[asString(r["clientId"])] = asString(r["name"])
		}
	}
	out := make([]OAuthGrant, 0, len(rows.OAuthGrants))
	for _, r := range rows.OAuthGrants {
		out = append(out, OAuthGrant{ClientName: names[asString(r["clientId"])], Created: asString(r["createdAt"]), Expires: asString(r["expiresAt"])})
	}
	return out, true
}

// SetDisabled sets a user's disabled flag.
func (c *Client) SetDisabled(ctx context.Context, userID string, disabled bool) error {
	_, err := c.query(ctx,
		`mutation($id: ID!, $disabled: Boolean!){ updateUsers(id: $id, input: {disabled: $disabled}) { id } }`,
		map[string]any{"id": userID, "disabled": disabled})
	return err
}

// RevokeKey deletes one API key by id.
func (c *Client) RevokeKey(ctx context.Context, keyID string) error {
	_, err := c.query(ctx,
		`mutation($id: ID!){ deleteApiKeys(id: $id) }`,
		map[string]any{"id": keyID})
	return err
}

// DeleteMembership removes one membership by id.
func (c *Client) DeleteMembership(ctx context.Context, membershipID string) error {
	_, err := c.query(ctx,
		`mutation($id: ID!){ deleteMemberships(id: $id) }`,
		map[string]any{"id": membershipID})
	return err
}

// FindAccounts returns the user rows whose email matches one of addresses.
func (c *Client) FindAccounts(ctx context.Context, addresses []string) ([]Account, error) {
	if len(addresses) == 0 {
		return nil, nil
	}
	data, err := c.query(ctx,
		`{ users(filter: {email: {_in: [`+quoteList(addresses)+`]}}) { id name email kind } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		Users []map[string]any `json:"users"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("access: decode accounts: %w", err)
	}
	out := make([]Account, 0, len(rows.Users))
	for _, u := range rows.Users {
		out = append(out, Account{
			ID:    asString(u["id"]),
			Name:  asString(u["name"]),
			Email: asString(u["email"]),
			Kind:  asString(u["kind"]),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Email != out[j].Email {
			return out[i].Email < out[j].Email
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// ListSignupRules returns the sign-up rules for the given groups and the
// global rules with no group, with each rule's role name resolved.
func (c *Client) ListSignupRules(ctx context.Context, groupIDs []string) ([]SignupRule, error) {
	filter := `{groupId: {_is_null: true}}`
	if len(groupIDs) > 0 {
		filter = `{_or: [{groupId: {_in: [` + quoteList(groupIDs) + `]}}, {groupId: {_is_null: true}}]}`
	}
	data, err := c.query(ctx,
		`{ signupRules(filter: `+filter+`) { id groupId domain effect roleId } }`, nil)
	if err != nil {
		return nil, err
	}
	var rows struct {
		SignupRules []map[string]any `json:"signupRules"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("access: decode signup rules: %w", err)
	}
	roleIDs := uniqueField(rows.SignupRules, "roleId")
	roleNames := map[string]string{}
	if len(roleIDs) > 0 {
		data, err := c.query(ctx,
			`{ groupRoles(filter: {id: {_in: [`+quoteList(roleIDs)+`]}}) { id name } }`, nil)
		if err != nil {
			return nil, err
		}
		var rrows struct {
			GroupRoles []map[string]any `json:"groupRoles"`
		}
		if err := json.Unmarshal(data, &rrows); err != nil {
			return nil, fmt.Errorf("access: decode signup rule roles: %w", err)
		}
		for _, r := range rrows.GroupRoles {
			roleNames[asString(r["id"])] = asString(r["name"])
		}
	}
	out := make([]SignupRule, 0, len(rows.SignupRules))
	for _, r := range rows.SignupRules {
		rid := asString(r["roleId"])
		out = append(out, SignupRule{
			ID:       asString(r["id"]),
			GroupID:  asString(r["groupId"]),
			Domain:   asString(r["domain"]),
			Effect:   asString(r["effect"]),
			RoleID:   rid,
			RoleName: roleNames[rid],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].GroupID != out[j].GroupID {
			return out[i].GroupID < out[j].GroupID
		}
		if out[i].Domain != out[j].Domain {
			return out[i].Domain < out[j].Domain
		}
		if out[i].Effect != out[j].Effect {
			return out[i].Effect < out[j].Effect
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// CreateMembership adds a membership of userID in groupID holding roleID.
func (c *Client) CreateMembership(ctx context.Context, groupID, userID, roleID string) error {
	_, err := c.query(ctx,
		`mutation { createMemberships(input: {userId: `+gqlStr(userID)+`, groupId: `+gqlStr(groupID)+`, groupRoleId: `+gqlStr(roleID)+`}) { id } }`,
		nil)
	return err
}

// CreateSignupRule adds an allow sign-up rule enrolling domain (an exact
// address or a bare email domain) into roleID in groupID.
func (c *Client) CreateSignupRule(ctx context.Context, groupID, domain, roleID string) error {
	_, err := c.query(ctx,
		`mutation { createSignupRules(input: {groupId: `+gqlStr(groupID)+`, domain: `+gqlStr(domain)+`, effect: "allow", roleId: `+gqlStr(roleID)+`}) { id } }`,
		nil)
	return err
}

// UpdateSignupRuleRole changes an existing sign-up rule's role.
func (c *Client) UpdateSignupRuleRole(ctx context.Context, ruleID, roleID string) error {
	_, err := c.query(ctx,
		`mutation { updateSignupRules(id: `+gqlStr(ruleID)+`, input: {roleId: `+gqlStr(roleID)+`}) { id } }`,
		nil)
	return err
}

// Apply carries out the planned steps in order. Already-member and blocked
// steps are skipped. done reports the steps actually written, in order:
// steps already written stay written and are returned when a later step is
// refused, with the refusal naming the entry it belongs to.
func (c *Client) Apply(ctx context.Context, steps []Step) (done []Step, err error) {
	for _, s := range steps {
		switch s.Kind {
		case StepAlreadyMember, StepBlocked:
			continue
		case StepMembership:
			if err := c.CreateMembership(ctx, s.GroupID, s.AccountID, s.RoleID); err != nil {
				return done, fmt.Errorf("%s: %w", s.Entry.String(), err)
			}
		case StepInvite, StepDomainRule:
			if s.RuleID != "" {
				if err := c.UpdateSignupRuleRole(ctx, s.RuleID, s.RoleID); err != nil {
					return done, fmt.Errorf("%s: %w", s.Entry.String(), err)
				}
			} else {
				domain := s.Domain
				if domain == "" {
					if s.Entry.IsDomain() {
						domain = s.Entry.Domain
					} else {
						domain = s.Entry.Address
					}
				}
				if err := c.CreateSignupRule(ctx, s.GroupID, domain, s.RoleID); err != nil {
					return done, fmt.Errorf("%s: %w", s.Entry.String(), err)
				}
			}
		default:
			continue
		}
		done = append(done, s)
	}
	return done, nil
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
