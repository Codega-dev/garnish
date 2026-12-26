// Package schemaadmin is garnish's client for the omni server's schema
// endpoints: POST /schema/plan (preview the migration a DSL would require),
// POST /schema/apply (run it + hot-reload the live engine), POST
// /schema/describe (parse a DSL into a table+field structure), and GET
// /schema/dsl (read the schema the server is currently serving).
//
// All endpoints accept the API key of a signed-in person holding the
// system_admin role (the per-user SSO token). This is deliberately
// a separate client from app/server/gql.
//
// **invariant:** HTTP and BaseURL are non-empty/non-nil after New; BaseURL is
// the server origin only (scheme+host), since the /schema routes live there
// regardless of the GraphQL path the app settings point at.
package schemaadmin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultTimeout = 30 * time.Second
	maxBody        = 8 << 20 // 8 MiB
)

// ApplyTimeout bounds one schema apply. The server may first wait for a
// database backup, up to 10 minutes by default (OMNI_BACKUP_TIMEOUT), and it
// abandons the change when the caller hangs up. So an apply waits longer
// than that, and callers give its context at least this long.
const ApplyTimeout = 12 * time.Minute

// Step is one migration operation the server would run (plan) or ran (apply).
type Step struct {
	Description string `json:"description"`
	SQL         string `json:"sql"`
	Destructive bool   `json:"destructive"`
}

// Result mirrors the server's schemaResponse: the ordered steps, whether any
// is destructive, whether the migration was a no-op, and — for apply — whether
// the live engine hot-reloaded in place (or needs a restart, with the reason).
type Result struct {
	Steps          []Step `json:"steps"`
	Destructive    bool   `json:"destructive"`
	NoOp           bool   `json:"noOp"`
	Reloaded       bool   `json:"reloaded"`
	ReloadRequired bool   `json:"reloadRequired"`
	ReloadError    string `json:"reloadError"`
}

// Client talks to one omni server's /schema endpoints.
type Client struct {
	BaseURL string // server origin, e.g. http://localhost:8080
	Token   string // bearer: the API key of a signed-in person; omni admits operator routes for one who holds system_admin
	HTTP    *http.Client
}

// New derives a schema-admin client from the app-settings server URL (which
// points at the GraphQL path, e.g. http://host:8080/query) and the schema
// admin token. The /schema endpoints share the server's origin, so only the
// scheme+host is kept.
func New(serverURL, token string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil {
		return nil, fmt.Errorf("parse server URL %q: %w", serverURL, err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("server URL %q needs a scheme and host", serverURL)
	}
	return &Client{
		BaseURL: u.Scheme + "://" + u.Host,
		Token:   token,
		HTTP:    &http.Client{Timeout: defaultTimeout},
	}, nil
}

// Plan previews the migration the DSL would require — read-only on the server.
func (c *Client) Plan(ctx context.Context, dsl string) (Result, error) {
	return c.post(ctx, "/schema/plan", request{DSL: dsl})
}

// PlanInFragment previews the migration the DSL would require when it
// replaces exactly the named fragment (see schemafragments.go on the
// server): the plan is of the resulting merge. Empty fragment reads as a
// whole-schema submission — the historical behaviour.
func (c *Client) PlanInFragment(ctx context.Context, dsl, fragment string) (Result, error) {
	return c.post(ctx, "/schema/plan", request{DSL: dsl, Fragment: fragment})
}

// FragmentInfo is one row of GET /schema/fragments: the fragment's text and
// whether the caller may alter it. Operators may alter everything; a group
// caller may alter exactly the fragments their schema/write grant reaches.
// Anything else (core without a grant) is read-only in the GUI.
type FragmentInfo struct {
	Name     string  `json:"name"`
	Kind     string  `json:"kind"` // core | plugin | group
	GroupID  *string `json:"groupId,omitempty"`
	DSL      string  `json:"dsl"`
	CanAlter bool    `json:"canAlter"`
}

// Fragments lists every recorded schema fragment with its text and, for the
// caller, whether the schema gate would let them alter it. Served behind
// normal auth like /schema/dsl.
func (c *Client) Fragments(ctx context.Context) ([]FragmentInfo, error) {
	if strings.TrimSpace(c.Token) == "" {
		return nil, fmt.Errorf("schema admin token is not set")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/schema/fragments", nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contacting /schema/fragments: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(payload, &e)
		if msg := strings.TrimSpace(e.Error); msg != "" {
			return nil, fmt.Errorf("server returned %d: %s", resp.StatusCode, msg)
		}
		return nil, fmt.Errorf("server returned %d", resp.StatusCode)
	}
	var out []FragmentInfo
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return out, nil
}

// FragmentDSL fetches the DSL text of the named fragment — the base the
// server-side patch flow edits. It reads the fragments listing (which
// carries each fragment's text) rather than a per-fragment endpoint, so
// there is exactly one round-trip and no new route to gate.
func (c *Client) FragmentDSL(ctx context.Context, name string) (string, error) {
	frags, err := c.Fragments(ctx)
	if err != nil {
		return "", err
	}
	for _, f := range frags {
		if f.Name == name {
			return f.DSL, nil
		}
	}
	return "", fmt.Errorf("fragment %q not found", name)
}

// Describe parses the DSL on the server and returns a structured description
// of every table and its fields. Read-only — no DB access. The response is
// the wire format for garnish's schema browser and data-binding column lists;
// it decouples garnish from importing omni as a Go library.
func (c *Client) Describe(ctx context.Context, dsl string) (DescribeResponse, error) {
	if strings.TrimSpace(c.Token) == "" {
		return DescribeResponse{}, fmt.Errorf("schema admin token is not set")
	}
	raw, err := json.Marshal(struct {
		DSL string `json:"dsl"`
	}{DSL: dsl})
	if err != nil {
		return DescribeResponse{}, fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/schema/describe", bytes.NewReader(raw))
	if err != nil {
		return DescribeResponse{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return DescribeResponse{}, fmt.Errorf("contacting /schema/describe: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return DescribeResponse{}, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(payload, &e)
		if e.Error != "" {
			return DescribeResponse{}, fmt.Errorf("server returned %d: %s", resp.StatusCode, e.Error)
		}
		return DescribeResponse{}, fmt.Errorf("server returned %d", resp.StatusCode)
	}
	var dr DescribeResponse
	if err := json.Unmarshal(payload, &dr); err != nil {
		return DescribeResponse{}, fmt.Errorf("decode response: %w", err)
	}
	return dr, nil
}

// CurrentDSL fetches the schema DSL the server is currently serving — omni's
// canonical source of truth from its schema_versions table — via GET
// /schema/dsl. The body is the DSL verbatim. Unlike Plan/Apply/Describe this
// route is open to any authenticated client; the per-user API key this
// client carries is accepted by the server's authenticator, with operator
// routes admitted for a caller holding system_admin.
func (c *Client) CurrentDSL(ctx context.Context) (string, error) {
	if strings.TrimSpace(c.Token) == "" {
		return "", fmt.Errorf("schema admin token is not set")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/schema/dsl", nil)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("contacting /schema/dsl: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(payload, &e)
		if msg := strings.TrimSpace(e.Error); msg != "" {
			return "", fmt.Errorf("server returned %d: %s", resp.StatusCode, msg)
		}
		return "", fmt.Errorf("server returned %d", resp.StatusCode)
	}
	return string(payload), nil
}

// DescribeResponse is the table+field description returned by /schema/describe.
type DescribeResponse struct {
	Tables []TableDesc `json:"tables"`
}

// TableDesc is one table block from the DSL.
type TableDesc struct {
	Name     string      `json:"name"`
	IsFile   bool        `json:"isFile"`
	IsSeries bool        `json:"isSeries"`
	IsTicket bool        `json:"isTicket"` // `ticket Foo { … }` typed-kind block
	Fields   []FieldDesc `json:"fields"`
}

// FieldDesc is one column within a table.
type FieldDesc struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	PK          bool     `json:"pk"`
	Nullable    bool     `json:"nullable"`
	Unique      bool     `json:"unique"`
	FK          *FKRef   `json:"fk,omitempty"`
	Hidden      bool     `json:"hidden"`
	Filterable  bool     `json:"filterable"`
	Sortable    bool     `json:"sortable"`
	EnumValues  []string `json:"enumValues,omitempty"`
	Default     string   `json:"default,omitempty"`
	Check       string   `json:"check,omitempty"`
	Description string   `json:"description,omitempty"`
}

// FKRef is the target of a foreign-key reference.
type FKRef struct {
	Table string `json:"table"`
	Field string `json:"field"`
}

// Apply runs the migration and hot-reloads the live engine. allowDestructive
// must be true for the server to run any data-dropping step; without it a
// destructive plan is refused (HTTP 423), surfaced here as an error.
func (c *Client) Apply(ctx context.Context, dsl string, allowDestructive bool) (Result, error) {
	return c.forApply().post(ctx, "/schema/apply", request{DSL: dsl, AllowDestructive: allowDestructive})
}

// ApplyInFragment runs the migration for a DSL that replaces exactly the
// named fragment (see PlanInFragment for the scoping rule). allowDestructive
// must be true for the server to run any data-dropping step, and then only
// after the caller confirmed the planned steps.
func (c *Client) ApplyInFragment(ctx context.Context, dsl, fragment string, allowDestructive bool) (Result, error) {
	return c.forApply().post(ctx, "/schema/apply", request{DSL: dsl, Fragment: fragment, AllowDestructive: allowDestructive})
}

// forApply is the client with an apply's longer time limit.
func (c *Client) forApply() *Client {
	hc := *c.HTTP
	hc.Timeout = ApplyTimeout
	return &Client{BaseURL: c.BaseURL, Token: c.Token, HTTP: &hc}
}

type request struct {
	DSL              string `json:"dsl"`
	Fragment         string `json:"fragment,omitempty"`
	AllowDestructive bool   `json:"allowDestructive,omitempty"`
}

func (c *Client) post(ctx context.Context, path string, body request) (Result, error) {
	if strings.TrimSpace(c.Token) == "" {
		return Result{}, fmt.Errorf("schema admin token is not set")
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return Result{}, fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, bytes.NewReader(raw))
	if err != nil {
		return Result{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("contacting %s: %w", c.BaseURL+path, err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return Result{}, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		// The server returns {"error": "..."} on every non-200 (writeJSONError).
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(payload, &e)
		msg := strings.TrimSpace(e.Error)
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		if resp.StatusCode == http.StatusLocked { // 423 — destructive refused
			return Result{}, fmt.Errorf("destructive change refused — turn on \"allow destructive\" to apply it: %s", msg)
		}
		return Result{}, fmt.Errorf("server returned %d: %s", resp.StatusCode, msg)
	}
	var res Result
	if err := json.Unmarshal(payload, &res); err != nil {
		return Result{}, fmt.Errorf("decode response: %w", err)
	}
	return res, nil
}
