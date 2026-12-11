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

// PluginCall POSTs body to the omni /plugin/<handler> reverse-RPC shim and
// returns the raw reply. It carries the same origin and bearer as Execute:
// the base URL is the client's endpoint with /query trimmed, so a client
// built for the GraphQL endpoint automatically targets the shim beside it.
// Non-2xx replies come back as TransportError carrying the body's first
// 4KiB — the shim wraps the real failure (embedder down, repo missing, …)
// in JSON the status code alone hides. A 429 is waited out per
// Retry-After first (DoRateLimited).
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
	raw, err := io.ReadAll(io.LimitReader(resp.Body, clientMaxBody))
	if err != nil {
		return nil, &TransportError{Cause: fmt.Errorf("reading plugin response: %w", err)}
	}
	if resp.StatusCode/100 != 2 {
		return nil, &TransportError{Cause: fmt.Errorf("plugin %s HTTP %d: %s",
			handler, resp.StatusCode, strings.TrimSpace(string(raw[:min(len(raw), 4096)])))}
	}
	raw = bytes.TrimSpace(raw)
	if !json.Valid(raw) {
		return nil, &TransportError{Cause: fmt.Errorf("plugin %s returned invalid JSON", handler)}
	}
	return json.RawMessage(raw), nil
}
