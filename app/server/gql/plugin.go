package gql

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// pluginMaxBody bounds one plugin answer. The channel behind the shim lets
// answers of up to 16 MiB through.
const pluginMaxBody = 32 << 20

// PluginStatusError is a plugin call the server answered with something other
// than 2xx. Code and Message are the plugin's own when it gave them
// (omni's {"code","message"} body); else Message is the answer's text.
type PluginStatusError struct {
	Handler string
	Status  int
	Code    string
	Message string
	text    string
}

// Error implements error.
func (e *PluginStatusError) Error() string {
	return fmt.Sprintf("plugin %s HTTP %d: %s", e.Handler, e.Status, e.text)
}

func pluginStatusError(handler string, status int, raw []byte) *PluginStatusError {
	text := strings.TrimSpace(string(raw[:min(len(raw), 4096)]))
	e := &PluginStatusError{Handler: handler, Status: status, Message: text, text: text}
	var coded struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &coded) == nil && coded.Message != "" {
		e.Code, e.Message = coded.Code, coded.Message
	}
	return e
}

// PluginCall POSTs body to the omni /plugin/<handler> reverse-RPC shim and
// returns the raw reply. It carries the same origin and bearer as Execute:
// the base URL is the client's endpoint with /query trimmed, so a client
// built for the GraphQL endpoint automatically targets the shim beside it.
// Non-2xx replies come back as a TransportError wrapping a
// *PluginStatusError, whose text carries the body's first 4KiB — the shim
// wraps the real failure (embedder down, repo missing, …) in JSON the status
// code alone hides. A 429 is waited out per Retry-After first
// (DoRateLimited).
//
// This is the second shared transport next to Execute (GraphQL documents).
// Skill code calls one of the two; nothing hand-rolls plugin HTTP.
func (c *Client) PluginCall(ctx context.Context, handler string, body any) (json.RawMessage, error) {
	if strings.TrimSpace(handler) == "" || strings.ContainsAny(handler, "/? ") {
		return nil, &TransportError{Cause: fmt.Errorf("bad plugin handler %q", handler)}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, &TransportError{Cause: fmt.Errorf("encoding plugin body: %w", err)}
	}
	url := strings.TrimSuffix(c.Endpoint, "/query") + "/plugin/" + handler
	resp, err := DoRateLimited(ctx, c.HTTP, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, fmt.Errorf("building plugin request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		if c.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.APIKey)
		}
		return req, nil
	})
	if err != nil {
		return nil, &TransportError{Cause: fmt.Errorf("contacting %s: %w", url, err)}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, pluginMaxBody))
	if err != nil {
		return nil, &TransportError{Cause: fmt.Errorf("reading plugin response: %w", err)}
	}
	if resp.StatusCode/100 != 2 {
		return nil, &TransportError{Cause: pluginStatusError(handler, resp.StatusCode, raw)}
	}
	raw = bytes.TrimSpace(raw)
	if !json.Valid(raw) {
		return nil, &TransportError{Cause: fmt.Errorf("plugin %s returned invalid JSON", handler)}
	}
	return json.RawMessage(raw), nil
}
