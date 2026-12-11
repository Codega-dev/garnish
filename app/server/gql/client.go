package gql

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
)

const (
	clientDefaultTimeout = 30 * time.Second
	clientMaxBody        = 8 << 20 // 8 MiB
)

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

// Client wraps a GraphQL HTTP endpoint with authentication credentials.
// Use New or ClientFromAppSettings to construct one.
//
// **invariant:** HTTP is non-nil after any construction method.
// **invariant:** Loader is non-nil after New / ClientFromAppSettings;
// BatchedOp instances routed through Run automatically coalesce into
// shared HTTP roundtrips. Set to nil to opt out of batching.
type Client struct {
	Endpoint string
	APIKey   string
	HTTP     *http.Client
	Loader   *Loader
}

// New returns a Client for endpoint authenticated with apiKey, using a
// 30-second default timeout. A default Loader is installed so any
// BatchedOp passed through Run coalesces with its peers automatically.
func New(endpoint, apiKey string) *Client {
	c := &Client{
		Endpoint: endpoint,
		APIKey:   apiKey,
		HTTP:     &http.Client{Timeout: clientDefaultTimeout},
	}
	c.Loader = NewLoader(c)
	return c
}

// ClientFromAppSettings loads the current app settings and constructs a
// Client for that server. The open project's configs/server.json binding
// wins over the global ServerURL; the bearer always comes from settings.
func ClientFromAppSettings() *Client {
	cfg := appsettings.Load()
	url := cfg.ServerURL
	if dir := ProjectDir(); dir != "" {
		if bound := ServerURLForProject(dir); bound != "" {
			url = bound
		}
	}
	return New(url, cfg.DataToken())
}

// Execute POSTs document with vars to the endpoint and returns the raw
// "data" payload. TransportError wraps network and decode failures;
// GraphQLError wraps errors from the server's "errors" array. A 429 is
// waited out per Retry-After (DoRateLimited); one that outlasts the wait
// is a TransportError wrapping *RateLimitedError.
func (c *Client) Execute(ctx context.Context, document string, vars map[string]any) (json.RawMessage, error) {
	body, err := json.Marshal(gqlRequest{Query: document, Variables: vars})
	if err != nil {
		return nil, &TransportError{Cause: fmt.Errorf("encoding request: %w", err)}
	}
	resp, err := DoRateLimited(ctx, c.HTTP, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("building request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		if c.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.APIKey)
		}
		return req, nil
	})
	if err != nil {
		return nil, &TransportError{Cause: fmt.Errorf("contacting %s: %w", c.Endpoint, err)}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, clientMaxBody))
	if err != nil {
		return nil, &TransportError{Cause: fmt.Errorf("reading response: %w", err)}
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, AuthError(strings.TrimSpace(string(raw)))
	}
	var gr gqlResponse
	if err := json.Unmarshal(raw, &gr); err != nil {
		return nil, &TransportError{Cause: fmt.Errorf("HTTP %d with unreadable body: %s",
			resp.StatusCode, strings.TrimSpace(string(raw)))}
	}
	if len(gr.Errors) > 0 {
		return nil, &GraphQLError{Message: gr.Errors[0].Message}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &TransportError{Cause: fmt.Errorf("server returned HTTP %d", resp.StatusCode)}
	}
	return gr.Data, nil
}
