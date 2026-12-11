// Package pluginadmin is garnish's client for the omni server's operator
// plugin endpoints. Every endpoint addresses the pluginregistrations row
// uuid the page holds — never the plugin name: POST /plugins/kill bounces
// a registered plugin (the server sends a terminal shutdown frame down
// the plugin's registration WebSocket; systemd's Restart=on-failure — or
// the dev supervisor — then starts a fresh process), while POST
// /plugins/enable|disable flips the row's switch the supervisor converges
// toward and POST /plugins/restart bounces an enabled plugin, while POST
// /plugins/approve flips the row's trust verdict (approval starts the
// supervisor converging toward it, rejection stops a live session now). The server
// resolves rows to names internally (sessions, audit narrative); the
// config/describe/set calls below are the exception — reverse-RPC routing
// is name-prefixed by protocol, so those keep taking the plugin name.
//
// The endpoint is gated by the same adminGate as /schema/*: it accepts the
// API key of a signed-in person holding the system_admin role. This mirrors
// app/server/schemaadmin deliberately —
// a separate small client per operator surface rather than folding plugin
// control into the schema client.
//
// **invariant:** HTTP and BaseURL are non-empty/non-nil after New;
// BaseURL is the server origin only (scheme+host), since the /plugins
// routes live there regardless of the GraphQL path app settings point at.
package pluginadmin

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
	defaultTimeout = 15 * time.Second
	maxBody        = 1 << 20
)

// ErrUnauthorized is returned when the server rejects the token (401):
// the DataToken is not a system_admin user's key. The GUI surfaces this
// as "not authorized" rather than a
// generic failure, since re-auth won't help a user who lacks the role.
var ErrUnauthorized = errors.New("not authorized to manage plugins (needs the system_admin role)")

// ErrNotConnected is returned when no live plugin serves the requested
// config handler: the plugin is offline, or it exposes no configuration
// schema. Callers fall back to the cached registration row (which the
// server keeps from the plugin's last announcement) instead of failing.
var ErrNotConnected = errors.New("plugin not connected or exposes no configuration")

// ErrUnknownPlugin is returned when no row matches the id — a plugin
// the server has never heard of, or a stale id from before a restore.
var ErrUnknownPlugin = errors.New("unknown plugin (no row for this id)")

// ErrDisabled is returned when a restart targets a disabled plugin —
// enable it first instead of fighting the operator's switch.
var ErrDisabled = errors.New("plugin is disabled (enable it first)")

// Client talks to one omni server's /plugins endpoints.
type Client struct {
	BaseURL string // server origin, e.g. http://localhost:8080
	Token   string // bearer: the API key of a signed-in person; omni admits operator routes for one who holds system_admin
	HTTP    *http.Client
}

// New derives a plugin-admin client from the app-settings server URL
// (which points at the GraphQL path, e.g. http://host:8080/query) and the
// admin token. The /plugins routes share the server origin, so only the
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

// KillResult reports the outcome of a kill request. Killed is true when
// the server delivered the shutdown to a live registration. Killed is
// false with a nil error when the plugin was not connected (a 404 — a
// benign race with a crash, not a failure).
type KillResult struct {
	Killed bool
	Reason string
}

// Kill asks the server to bounce the plugin row id.
// Returns ErrUnauthorized on a 401; a transport/decode error otherwise.
// A "not connected" 404 is not an error — it comes back as
// KillResult{Killed: false}.
func (c *Client) Kill(ctx context.Context, id string) (KillResult, error) {
	if strings.TrimSpace(c.Token) == "" {
		return KillResult{}, fmt.Errorf("plugin admin token is not set")
	}
	raw, _ := json.Marshal(struct {
		ID string `json:"id"`
	}{ID: id})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/plugins/kill", bytes.NewReader(raw))
	if err != nil {
		return KillResult{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return KillResult{}, fmt.Errorf("contacting %s: %w", c.BaseURL+"/plugins/kill", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return KillResult{}, fmt.Errorf("read response: %w", err)
	}

	// Both the success (200) and not-connected (404) responses carry the
	// same {"killed": bool, "error": string} body; other statuses are
	// plain-text or {"error": ...}.
	var body struct {
		Killed bool   `json:"killed"`
		Error  string `json:"error"`
	}
	_ = json.Unmarshal(payload, &body)

	switch resp.StatusCode {
	case http.StatusOK:
		return KillResult{Killed: body.Killed}, nil
	case http.StatusNotFound:
		reason := strings.TrimSpace(body.Error)
		if reason == "" {
			reason = "plugin not connected"
		}
		return KillResult{Killed: false, Reason: reason}, nil
	case http.StatusUnauthorized:
		return KillResult{}, ErrUnauthorized
	default:
		msg := strings.TrimSpace(body.Error)
		if msg == "" {
			msg = strings.TrimSpace(string(payload))
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return KillResult{}, fmt.Errorf("server returned %d: %s", resp.StatusCode, msg)
	}
}

// SwitchResult reports a lifecycle switch flip. Enabled echoes the new
// roster state; Stopped (disable only) reports a live session was stopped
// now alongside the flip.
type SwitchResult struct {
	Enabled bool
	Stopped bool
}

// RestartResult reports a restart request. Restarted is true when the
// server delivered the shutdown to a live registration; false with a nil
// error when the plugin was not connected (a 404 — a benign race with a
// crash, not a failure, mirroring KillResult).
type RestartResult struct {
	Restarted bool
	Reason    string
}

// Enable flips the row's switch on for id. The supervisor starts the
// plugin — no process control happens inline. Returns ErrUnknownPlugin on
// a 404 and ErrUnauthorized on a 401.
func (c *Client) Enable(ctx context.Context, id string) (SwitchResult, error) {
	status, payload, err := c.postLifecycle(ctx, "/plugins/enable", id)
	if err != nil {
		return SwitchResult{}, err
	}
	var body struct {
		Enabled bool   `json:"enabled"`
		Error   string `json:"error"`
	}
	_ = json.Unmarshal(payload, &body)
	switch status {
	case http.StatusOK:
		return SwitchResult{Enabled: body.Enabled}, nil
	case http.StatusNotFound:
		return SwitchResult{}, fmt.Errorf("%s: %w", switchMessage(payload, body.Error), ErrUnknownPlugin)
	case http.StatusUnauthorized:
		return SwitchResult{}, ErrUnauthorized
	default:
		return SwitchResult{}, fmt.Errorf("server returned %d: %s", status, switchMessage(payload, body.Error))
	}
}

// Disable flips the row's switch off for id, stopping a live session
// now (Stopped) and asking the converger to keep it stopped. Returns
// ErrUnknownPlugin on a 404 and ErrUnauthorized on a 401.
func (c *Client) Disable(ctx context.Context, id string) (SwitchResult, error) {
	status, payload, err := c.postLifecycle(ctx, "/plugins/disable", id)
	if err != nil {
		return SwitchResult{}, err
	}
	var body struct {
		Enabled bool   `json:"enabled"`
		Stopped bool   `json:"stopped"`
		Error   string `json:"error"`
	}
	_ = json.Unmarshal(payload, &body)
	switch status {
	case http.StatusOK:
		return SwitchResult{Enabled: body.Enabled, Stopped: body.Stopped}, nil
	case http.StatusNotFound:
		return SwitchResult{}, fmt.Errorf("%s: %w", switchMessage(payload, body.Error), ErrUnknownPlugin)
	case http.StatusUnauthorized:
		return SwitchResult{}, ErrUnauthorized
	default:
		return SwitchResult{}, fmt.Errorf("server returned %d: %s", status, switchMessage(payload, body.Error))
	}
}

// Restart bounces the enabled plugin row id: the server
// delivers the shutdown and the supervisor (systemd in prod, the dev
// supervisor in dev) starts a fresh process. A "not connected" 404 is not
// an error — RestartResult{Restarted: false} — while a disabled target is
// a 409 mapping to ErrDisabled, and a 401 to ErrUnauthorized.
func (c *Client) Restart(ctx context.Context, id string) (RestartResult, error) {
	status, payload, err := c.postLifecycle(ctx, "/plugins/restart", id)
	if err != nil {
		return RestartResult{}, err
	}
	var body struct {
		Restarted bool   `json:"restarted"`
		Error     string `json:"error"`
	}
	_ = json.Unmarshal(payload, &body)
	switch status {
	case http.StatusOK:
		return RestartResult{Restarted: body.Restarted}, nil
	case http.StatusNotFound:
		reason := strings.TrimSpace(body.Error)
		if reason == "" {
			reason = "plugin not connected"
		}
		return RestartResult{Restarted: false, Reason: reason}, nil
	case http.StatusConflict:
		return RestartResult{}, ErrDisabled
	case http.StatusUnauthorized:
		return RestartResult{}, ErrUnauthorized
	default:
		return RestartResult{}, fmt.Errorf("server returned %d: %s", status, switchMessage(payload, body.Error))
	}
}

// VerdictResult reports a trust-verdict flip. Approved echoes the new
// verdict; Stopped (reject only) reports a live session was stopped now
// alongside the flip.
type VerdictResult struct {
	Approved bool
	Stopped  bool
}

// SetApproved flips the row's trust verdict for id: true approves (the
// supervisor picks the plugin up, converge runs on its next start),
// false rejects (a live session stops now, re-registrations are refused
// with a message). Returns ErrUnknownPlugin on a 404 and
// ErrUnauthorized on a 401.
func (c *Client) SetApproved(ctx context.Context, id string, approved bool) (VerdictResult, error) {
	status, payload, err := c.postVerdict(ctx, id, approved)
	if err != nil {
		return VerdictResult{}, err
	}
	var body struct {
		Approved bool   `json:"approved"`
		Stopped  bool   `json:"stopped"`
		Error    string `json:"error"`
	}
	_ = json.Unmarshal(payload, &body)
	switch status {
	case http.StatusOK:
		return VerdictResult{Approved: body.Approved, Stopped: body.Stopped}, nil
	case http.StatusNotFound:
		return VerdictResult{}, fmt.Errorf("%s: %w", switchMessage(payload, body.Error), ErrUnknownPlugin)
	case http.StatusUnauthorized:
		return VerdictResult{}, ErrUnauthorized
	default:
		return VerdictResult{}, fmt.Errorf("server returned %d: %s", status, switchMessage(payload, body.Error))
	}
}

// RebindResult reports an unregister. Stopped is true when the plugin's
// live session was stopped along with it.
type RebindResult struct {
	Stopped bool
}

// Rebind unregisters the row id: the server forgets the identity the row
// is bound to, returns its verdict to pending, and stops a live session.
// The plugin's next registration binds whatever identity it then
// presents, and the operator approves that one afresh. It is the recovery
// when an approval is tied to the wrong identity. Returns
// ErrUnknownPlugin on a 404 and ErrUnauthorized on a 401.
func (c *Client) Rebind(ctx context.Context, id string) (RebindResult, error) {
	status, payload, err := c.postApprove(ctx, struct {
		ID     string `json:"id"`
		Rebind bool   `json:"rebind"`
	}{ID: id, Rebind: true})
	if err != nil {
		return RebindResult{}, err
	}
	var body struct {
		Rebound bool   `json:"rebound"`
		Stopped bool   `json:"stopped"`
		Error   string `json:"error"`
	}
	_ = json.Unmarshal(payload, &body)
	switch {
	case status == http.StatusOK && body.Rebound:
		return RebindResult{Stopped: body.Stopped}, nil
	case status == http.StatusOK:
		// A server predating rebind ignores the field and demands a verdict.
		return RebindResult{}, fmt.Errorf("server does not support unregistering plugins; update omni")
	case status == http.StatusNotFound:
		return RebindResult{}, fmt.Errorf("%s: %w", switchMessage(payload, body.Error), ErrUnknownPlugin)
	case status == http.StatusUnauthorized:
		return RebindResult{}, ErrUnauthorized
	case status == http.StatusBadRequest:
		return RebindResult{}, fmt.Errorf("server does not support unregistering plugins; update omni")
	default:
		return RebindResult{}, fmt.Errorf("server returned %d: %s", status, switchMessage(payload, body.Error))
	}
}

// postVerdict POSTs {"id":...,"approved":...} to /plugins/approve.
func (c *Client) postVerdict(ctx context.Context, id string, approved bool) (int, []byte, error) {
	return c.postApprove(ctx, struct {
		ID       string `json:"id"`
		Approved bool   `json:"approved"`
	}{ID: id, Approved: approved})
}

// postApprove POSTs body to /plugins/approve and returns the status plus
// the capped raw body for decoding. Transport and request-construction
// failures are errors; HTTP statuses are not.
func (c *Client) postApprove(ctx context.Context, body any) (int, []byte, error) {
	if strings.TrimSpace(c.Token) == "" {
		return 0, nil, fmt.Errorf("plugin admin token is not set")
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/plugins/approve", bytes.NewReader(raw))
	if err != nil {
		return 0, nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("contacting %s: %w", c.BaseURL+"/plugins/approve", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, fmt.Errorf("read response: %w", err)
	}
	return resp.StatusCode, payload, nil
}

// postLifecycle POSTs {"id":...} to one lifecycle path and returns the
// status plus the capped raw body for per-method decoding. Transport and
// request-construction failures are errors; HTTP statuses are not.
func (c *Client) postLifecycle(ctx context.Context, path, id string) (int, []byte, error) {
	if strings.TrimSpace(c.Token) == "" {
		return 0, nil, fmt.Errorf("plugin admin token is not set")
	}
	raw, _ := json.Marshal(struct {
		ID string `json:"id"`
	}{ID: id})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("contacting %s: %w", c.BaseURL+path, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, fmt.Errorf("read response: %w", err)
	}
	return resp.StatusCode, payload, nil
}

// switchMessage prefers the body's {"error": ...} over the raw payload,
// falling back to the status text.
func switchMessage(payload []byte, bodyError string) string {
	if msg := strings.TrimSpace(bodyError); msg != "" {
		return msg
	}
	if msg := strings.TrimSpace(string(payload)); msg != "" {
		return msg
	}
	return "unexpected response"
}

// PluginConfigField mirrors one entry of a plugin's owned-configuration
// schema - the wire form of the SDK's ConfigField. Type is one of
// string, int, float, bool, enum, secret; Options serves enum;
// Format is orthogonal presentation ("csv" renders a string as an inline
// item list while the wire value stays a string); SecretsSet (on the
// describe response) names the secret fields holding a value, since
// secret values never cross the wire.
type PluginConfigField struct {
	Name            string   `json:"name"`
	Label           string   `json:"label"`
	Type            string   `json:"type"`
	Default         any      `json:"default"`
	Doc             string   `json:"doc"`
	Options         []string `json:"options"`
	Required        bool     `json:"required"`
	RestartRequired bool     `json:"restartRequired"`
	Format          string   `json:"format"`
}

// PluginConfigDescribe is a plugin's "<name>.config.describe" answer:
// the schema it declares plus its redacted current values.
type PluginConfigDescribe struct {
	Fields     []PluginConfigField `json:"fields"`
	Values     map[string]any      `json:"values"`
	SecretsSet map[string]bool     `json:"secretsSet"`
}

// PluginConfigResult is a plugin's "<name>.config.set" answer: the
// redacted values after the write, and whether a restart is needed
// (the UI then offers the existing Kill affordance).
type PluginConfigResult struct {
	Values          map[string]any  `json:"values"`
	SecretsSet      map[string]bool `json:"secretsSet"`
	RestartRequired bool            `json:"restartRequired"`
	Message         string          `json:"message"`
}

// DescribeConfig asks the live plugin for its owned configuration. The
// call goes through the server's existing /plugin/<handler> reverse-RPC
// shim to "<name>.config.describe" — no new server endpoint, so the
// server stays out of config semantics. Returns ErrNotConnected when no
// live plugin serves the handler; the caller then falls back to the
// cached registration row.
func (c *Client) DescribeConfig(ctx context.Context, pluginName string) (PluginConfigDescribe, error) {
	var out PluginConfigDescribe
	handler, err := configHandler(pluginName, "describe")
	if err != nil {
		return out, err
	}
	if err := c.callPluginHandler(ctx, handler, map[string]any{}, &out); err != nil {
		return out, err
	}
	if out.Values == nil {
		out.Values = map[string]any{}
	}
	return out, nil
}

// SetConfig writes values through the live plugin's "<name>.config.set"
// handler. Only changed values need be sent; an absent secret keeps the
// current one. Returns ErrNotConnected when the plugin is offline.
func (c *Client) SetConfig(ctx context.Context, pluginName string, values map[string]any) (PluginConfigResult, error) {
	var out PluginConfigResult
	handler, err := configHandler(pluginName, "set")
	if err != nil {
		return out, err
	}
	if values == nil {
		values = map[string]any{}
	}
	if err := c.callPluginHandler(ctx, handler, map[string]any{"values": values}, &out); err != nil {
		return out, err
	}
	if out.Values == nil {
		out.Values = map[string]any{}
	}
	return out, nil
}

// configHandler names the conventional per-plugin config handler. The
// per-plugin prefix keeps exclusive registrations from colliding — a
// global "config.describe" would let the second plugin's registration
// be rejected.
func configHandler(pluginName, verb string) (string, error) {
	name := strings.TrimSpace(pluginName)
	if name == "" || strings.ContainsAny(name, "/? ") {
		return "", fmt.Errorf("bad plugin name %q", pluginName)
	}
	return name + ".config." + verb, nil
}

// callPluginHandler POSTs body to the /plugin/<handler> shim on the
// server origin and decodes the JSON reply into into. 401 maps to
// ErrUnauthorized; 404/503 (no plugin serves the handler) maps to
// ErrNotConnected; anything else carries the body's message.
func (c *Client) callPluginHandler(ctx context.Context, handler string, body any, into any) error {
	if strings.TrimSpace(c.Token) == "" {
		return fmt.Errorf("plugin admin token is not set")
	}
	payload, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/plugin/"+handler, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("contacting %s: %w", c.BaseURL+"/plugin/"+handler, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	switch resp.StatusCode {
	case http.StatusOK:
		if err := json.Unmarshal(raw, into); err != nil {
			return fmt.Errorf("decode %s response: %w", handler, err)
		}
		return nil
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusNotFound, http.StatusServiceUnavailable:
		return fmt.Errorf("%s: %w", handler, ErrNotConnected)
	default:
		msg := strings.TrimSpace(string(raw))
		var envelope struct {
			Message string `json:"message"`
			Error   string `json:"error"`
		}
		if json.Unmarshal(raw, &envelope) == nil {
			if envelope.Message != "" {
				msg = envelope.Message
			} else if envelope.Error != "" {
				msg = envelope.Error
			}
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("%s: server returned %d: %s", handler, resp.StatusCode, msg)
	}
}
