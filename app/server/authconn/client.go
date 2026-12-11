// Package authconn is garnish's client for the omni server's GET
// /auth/connections endpoint: the login page's connection list. The
// endpoint is unauthenticated (it is the login path), so this client
// carries no token — like schemaadmin it keeps only the server origin,
// since the /auth routes live there regardless of the GraphQL path the
// app settings point at.
//
// **invariant:** HTTP and BaseURL are non-empty/non-nil after New; BaseURL
// is the server origin only (scheme+host).
package authconn

import (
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
	defaultTimeout = 15 * time.Second
	maxBody        = 1 << 20 // 1 MiB
)

// Connection is one login-page connection: the server's auth plugin owns
// the list (auth.describe, enabled only); with no plugin connected the
// server lists its legacy env providers instead.
type Connection struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	DisplayName string `json:"display_name"`
	Login       string `json:"login"`
}

// Display resolves the login-button label, falling back to the name when
// the server did not send one (an older server, never in practice).
func (c Connection) Display() string {
	if strings.TrimSpace(c.DisplayName) == "" {
		return c.Name
	}
	return c.DisplayName
}

// IsOIDC reports whether this connection starts the browser
// authorization-code flow (one button per such connection).
func (c Connection) IsOIDC() bool {
	if c.Login != "" {
		return c.Login == "oidc"
	}
	return c.Type == "oidc"
}

// IsEmail reports whether this connection is an email-OTP connection,
// rendered as a note only (no form in this client).
func (c Connection) IsEmail() bool {
	if c.Login != "" {
		return c.Login == "email"
	}
	return c.Type == "email"
}

// Client talks to one omni server's /auth/connections endpoint.
type Client struct {
	BaseURL string // server origin, e.g. http://localhost:8080
	HTTP    *http.Client
}

// New derives a connections client from the app-settings server URL (which
// points at the GraphQL path, e.g. http://host:8080/query). The /auth
// routes share the server's origin, so only the scheme+host is kept.
func New(serverURL string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(serverURL))
	if err != nil {
		return nil, fmt.Errorf("parse server URL %q: %w", serverURL, err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("server URL %q needs a scheme and host", serverURL)
	}
	return &Client{
		BaseURL: u.Scheme + "://" + u.Host,
		HTTP:    &http.Client{Timeout: defaultTimeout},
	}, nil
}

// List returns the server's login connections in server order. An empty
// (non-nil) slice means the server offers no sign-in method; an error
// means the server could not be asked (old server, unreachable) and the
// caller keeps its default single-button layout.
func (c *Client) List(ctx context.Context) ([]Connection, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/auth/connections", nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contacting /auth/connections: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server returned %d", resp.StatusCode)
	}
	var out struct {
		Connections []Connection `json:"connections"`
	}
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if out.Connections == nil {
		out.Connections = []Connection{}
	}
	return out.Connections, nil
}
