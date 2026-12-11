// Package omniembed reaches omni's search plugin for raw embedding vectors.
//
// It exists so the designer can rank its own compiled-in corpora — page
// templates today — against a free-text description without garnish growing a
// direct dependency on an embedding runtime. Garnish talks HTTP to omni and
// nothing else; which model is behind the endpoint, and whether it runs in
// process or over the network, is omni's business.
//
// **invariant:** Model() reports what the server said produced the last
// vectors, and is empty until a successful Embed. A caller comparing it with a
// precomputed corpus must treat empty as "not comparable" rather than as a
// match.
package omniembed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Client embeds text through omni's search plugin.
type Client struct {
	// BaseURL is the omni server root, without the /query suffix.
	BaseURL string
	// Token authenticates the call; empty sends no Authorization header.
	Token string
	// HTTP is the client to use. Nil means a default with a short timeout —
	// this sits behind a text box, so a slow embedder must not hang the UI.
	HTTP *http.Client

	mu    sync.Mutex
	model string
}

// New returns a client for the given omni server URL. serverURL may include
// the trailing /query the app settings carry; it is trimmed.
func New(serverURL, token string) *Client {
	return &Client{
		BaseURL: strings.TrimSuffix(strings.TrimSuffix(serverURL, "/"), "/query"),
		Token:   token,
	}
}

// Model reports the model the server used for the most recent Embed, empty
// before the first success.
func (c *Client) Model() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.model
}

type embedResponse struct {
	Model   string      `json:"model"`
	Dims    int         `json:"dims"`
	Vectors [][]float32 `json:"vectors"`
}

// Embed returns one vector per text.
func (c *Client) Embed(texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	if c.BaseURL == "" {
		return nil, fmt.Errorf("omniembed: no server configured")
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	body, err := json.Marshal(map[string]any{"texts": texts})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		c.BaseURL+"/plugin/search.embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}

	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("omniembed: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		// The plugin router wraps the real failure (embedder down, plugin not
		// registered) in a JSON error the status code alone hides.
		detail, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
		return nil, fmt.Errorf("omniembed: HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(detail)))
	}

	var parsed embedResponse
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("omniembed: decode: %w", err)
	}
	if len(parsed.Vectors) != len(texts) {
		return nil, fmt.Errorf("omniembed: asked for %d vectors, got %d", len(texts), len(parsed.Vectors))
	}
	// A response of the right shape carrying empty vectors is worse than an
	// error: every cosine against them is zero, so the caller ranks nothing and
	// concludes the query matched nothing.
	for i, v := range parsed.Vectors {
		if len(v) == 0 {
			return nil, fmt.Errorf("omniembed: vector %d is empty", i)
		}
		if parsed.Dims > 0 && len(v) != parsed.Dims {
			return nil, fmt.Errorf("omniembed: vector %d has %d dims, response declares %d",
				i, len(v), parsed.Dims)
		}
	}
	c.mu.Lock()
	c.model = parsed.Model
	c.mu.Unlock()
	return parsed.Vectors, nil
}
