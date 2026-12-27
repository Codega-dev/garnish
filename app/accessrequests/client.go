package accessrequests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	clientTimeout = 30 * time.Second
	maxBody       = 8 << 20
)

// Approval modes, mirroring the server's ValidateAccessRequestTransition:
// membership answers a role request, extend_role folds a grants request
// into an existing role, new_role answers a grants request with an
// exception role. A plugin request (origin plugin) only ever extends its
// plugin:<name> role.
const (
	ModeMembership = "membership"
	ModeExtendRole = "extend_role"
	ModeNewRole    = "new_role"
)

// Grant is one {resource, action} rule, as carried by a grants request
// and by RolePermissions rows.
type Grant struct {
	Resource string `json:"resource"`
	Action   string `json:"action"`
}

// Role is one GroupRoles row in a group, with its deny flag resolved: a
// role carrying deny rules gets a warning badge in the request dialog,
// since approving the membership puts the principal under those denies.
type Role struct {
	ID       string
	GroupID  string
	Name     string
	Template string
	Origin   string
	HasDeny  bool
	Denies   []string // "action resource" pairs, sorted
}

// Exception reports whether the role is an exception role (origin set):
// it lists separately under the group with the request that created it.
func (r Role) Exception() bool { return strings.TrimSpace(r.Origin) != "" }

// Comment is one ticket comment on an access request.
type Comment struct {
	ID     string
	Body   string
	Author string
}

// Request is one AccessRequests ticket: the anchor's group/title/state
// plus the extension's typed columns and the request's comments. Shape
// classifies it the way the server does: "role" when group_role_id is
// set, "grants" otherwise.
type Request struct {
	ID          string
	GroupID     string
	GroupName   string
	Title       string
	State       string
	PrincipalID string
	Principal   string
	PluginName  string // the plugin a plugin request is for, e.g. "git"
	RoleID      string
	RoleName    string
	GrantsRaw   string
	Grants      []Grant
	Origin      string
	Comments    []Comment
}

// Shape classifies the request: "role" when group_role_id is set,
// "grants" when grants is set — mirroring the server's
// AccessRequestShape.
func (r Request) Shape() string {
	if strings.TrimSpace(r.RoleID) != "" {
		return "role"
	}
	return "grants"
}

// Plugin reports whether the request was filed by the server from a
// plugin manifest (origin plugin): always a grants request whose only
// mode is extend_role onto its plugin:<name> role.
func (r Request) Plugin() bool { return r.Origin == "plugin" }

// The states an access request moves through, as the server names them.
const (
	StateRequested = "requested"
	StateApproved  = "approved"
	StateDenied    = "denied"
)

// Open reports whether the request still waits for a decision. A row that
// carries no state (a pushed ticket row without the column) counts as open:
// the server checks again before it decides anything.
func (r Request) Open() bool { return r.State == "" || r.State == StateRequested }

// Subject names what the request is for: the plugin, or the person asking.
// It falls back to the title when the name is not readable.
func (r Request) Subject() string {
	name := r.Principal
	if r.Plugin() {
		name = r.PluginName
	}
	if strings.TrimSpace(name) == "" {
		return r.Title
	}
	return name
}

// Asks says in a few words what an approval gives: the role to join, or
// how many permissions.
func (r Request) Asks() string {
	n := len(r.Grants)
	switch {
	case r.Shape() == "role" && r.RoleName != "":
		return "Join " + r.RoleName
	case r.Shape() == "role":
		return "Join a role"
	case n == 1:
		return "1 permission"
	}
	return fmt.Sprintf("%d permissions", n)
}

// StateText is the state in the words the list shows.
func (r Request) StateText() string {
	switch r.State {
	case StateRequested:
		return "Open"
	case StateApproved:
		return "Approved"
	case StateDenied:
		return "Denied"
	}
	return r.State
}

// Warning returns the deny-warning comment the server files on a role
// request for a role carrying deny rules (see warnAccessRequestDenyRules),
// or "" when no comment reads as one.
func (r Request) Warning() string {
	for _, c := range r.Comments {
		if strings.HasPrefix(c.Body, "Warning: this role carries deny rules") {
			return c.Body
		}
	}
	return ""
}

// TransitionResult reports what an approval changed, including the member
// count for extend_role — the number the UI quotes before the admin
// confirms ("adds <rules> to <role>, held by <n> users").
type TransitionResult struct {
	Approved bool
	Mode     string
	Role     string
	Added    int
	Members  int
}

// EnableResult reports a module enable: how many role templates were
// instantiated (or re-synced) for the group and how many grants written.
type EnableResult struct {
	Enabled bool
	Roles   int
	Grants  int
}

// FoldResult reports folding an exception role into a regular one: the
// rules copied, the membership moved, and the target role's member count
// the UI confirmed against.
type FoldResult struct {
	Role       string
	RulesAdded int
	Members    int
}

// Client talks to one omni server: GraphQL for reads and ticket/role
// mutations, the server origin for /accessrequests/approve|deny,
// /plugins/permissions/decide and /plugins/enable.
type Client struct {
	GQL     string // GraphQL endpoint, e.g. http://host:8080/query
	BaseURL string // server origin, e.g. http://host:8080
	APIKey  string
	HTTP    *http.Client
}

// New derives a client from the app-settings server URL (which points at
// the GraphQL path) and the data token. The /accessrequests and /plugins
// routes share the server origin, so only the scheme+host is kept.
func New(serverURL, apiKey string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil {
		return nil, fmt.Errorf("accessrequests: parse server URL %q: %w", serverURL, err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("accessrequests: server URL %q needs a scheme and host", serverURL)
	}
	return &Client{
		GQL:     strings.TrimRight(strings.TrimSpace(serverURL), "/"),
		BaseURL: u.Scheme + "://" + u.Host,
		APIKey:  apiKey,
		HTTP:    &http.Client{Timeout: clientTimeout},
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

// query POSTs a GraphQL document and returns the raw data payload.
func (c *Client) query(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error) {
	body, err := json.Marshal(gqlRequest{Query: document, Variables: vars})
	if err != nil {
		return nil, fmt.Errorf("accessrequests: encode query: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.GQL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("accessrequests: build query: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("accessrequests: query %s: %w", c.GQL, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("accessrequests: read query response: %w", err)
	}
	var gr gqlResponse
	if err := json.Unmarshal(raw, &gr); err != nil {
		return nil, fmt.Errorf("accessrequests: decode query response: %w", err)
	}
	if len(gr.Errors) > 0 {
		return nil, fmt.Errorf("accessrequests: %s", gr.Errors[0].Message)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("accessrequests: server returned HTTP %d", resp.StatusCode)
	}
	return gr.Data, nil
}

// mutate runs one uniform create/update/delete mutation and returns the
// payload record (typically just the id).
func (c *Client) mutate(ctx context.Context, document string, vars map[string]any) (map[string]any, error) {
	data, err := c.query(ctx, document, vars)
	if err != nil {
		return nil, err
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("accessrequests: decode mutation response: %w", err)
	}
	for _, raw := range out {
		var rec map[string]any
		if err := json.Unmarshal(raw, &rec); err != nil {
			// Scalar payloads (delete* returns a boolean) carry no
			// record — success is the absence of GraphQL errors.
			return map[string]any{}, nil
		}
		return rec, nil
	}
	return map[string]any{}, nil
}

// postJSON POSTs a JSON body to a REST endpoint and decodes the JSON
// reply into out (when non-nil).
func (c *Client) postJSON(ctx context.Context, path string, body any, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("accessrequests: encode %s body: %w", path, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("accessrequests: build %s request: %w", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("accessrequests: POST %s: %w", path, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return fmt.Errorf("accessrequests: read %s response: %w", path, err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("accessrequests: not authorized for %s", path)
	}
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("accessrequests: %s: %s", path, strings.TrimSpace(string(payload)))
	}
	if resp.StatusCode == http.StatusForbidden {
		return &RefusedError{Status: resp.StatusCode, Body: strings.TrimSpace(string(payload))}
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusBadRequest {
		return fmt.Errorf("accessrequests: POST %s: HTTP %d", path, resp.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(payload, out); err != nil {
			return fmt.Errorf("accessrequests: decode %s response: %w", path, err)
		}
	}
	if resp.StatusCode == http.StatusBadRequest {
		return &RefusedError{Status: resp.StatusCode, Body: strings.TrimSpace(string(payload))}
	}
	return nil
}

// RefusedError is a 400 or 403 from an approval endpoint: a payload the
// server rejected for that request's shape, or a caller who may not decide.
// Callers surface the body, which says why.
type RefusedError struct {
	Status int
	Body   string
}

func (e *RefusedError) Error() string { return "accessrequests: approval refused: " + e.Body }

// Reason is an error in the words a person reads: the server's own
// sentence for a refusal, and no package prefix on anything else.
func Reason(err error) string {
	if err == nil {
		return ""
	}
	var refused *RefusedError
	if errors.As(err, &refused) {
		var body struct {
			Error string `json:"error"`
		}
		if json.Unmarshal([]byte(refused.Body), &body) == nil && body.Error != "" {
			return strings.TrimPrefix(body.Error, "accessrequests: ")
		}
		return refused.Body
	}
	return strings.TrimPrefix(err.Error(), "accessrequests: ")
}

// gqlStr quotes a string for inline GraphQL.
func gqlStr(s string) string { return fmt.Sprintf("%q", s) }

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// jsonText returns a jsonb column's value as JSON text. omni serves jsonb
// as structured JSON (arrays and objects), not as a string, so asString's
// fmt.Sprint would turn it into Go map syntax that no JSON parser reads.
// A string value is passed through for a server that sends text.
func jsonText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// parseGrants decodes a grants JSON array of {resource, action}.
func parseGrants(raw string) []Grant {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var grants []Grant
	if err := json.Unmarshal([]byte(raw), &grants); err != nil {
		return nil
	}
	return grants
}
