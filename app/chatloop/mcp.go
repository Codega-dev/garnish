package chatloop

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"example.com/garnish/app/server/gql"
)

// mcpProtocolVersion is the MCP Streamable HTTP version omni serves.
const mcpProtocolVersion = "2025-06-18"

// mcpBodyLimit caps an MCP response body read; the server refuses
// requests over 4 MiB, and results are cut far below this — anything
// larger is a broken pipe, not a tool result.
const mcpBodyLimit = 8 << 20

// MCPSource is the production ToolSource: omni's /mcp (JSON-RPC 2.0
// over POST) called as the signed-in person. It initializes once,
// caches tools/list for the session, and calls tools/call per tool
// run. ReadOnly follows the annotations.readOnlyHint hint; an absent
// hint means the tool writes. Owner follows _meta "omni/owner"; an
// absent entry means no owner is reported. An isError result returns as
// text with isError true, so the model can read and correct it — only
// transport and protocol failures are Go errors.
type MCPSource struct {
	origin     string
	credential string
	http       *http.Client

	mu        sync.Mutex
	nextID    int64
	sessionID string
	inited    bool
	cached    []Tool
}

// NewMCPSource builds the /mcp tool source for origin (e.g.
// https://omni.example.com) authenticated as credential. The same
// source serves a whole session: the tool list is cached, refreshed on
// demand with Refresh.
func NewMCPSource(origin, credential string) *MCPSource {
	return &MCPSource{
		origin:     strings.TrimSuffix(origin, "/"),
		credential: credential,
		http:       &http.Client{Timeout: 30 * time.Second},
	}
}

// mcpRequest is one JSON-RPC 2.0 request envelope.
type mcpRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// mcpResponse is one JSON-RPC 2.0 response envelope.
type mcpResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// rpc POSTs one method and decodes its result into out (nil skips the
// decode). A JSON-RPC error becomes a Go error naming the method.
func (s *MCPSource) rpc(ctx context.Context, method string, params any, out any) error {
	id := atomic.AddInt64(&s.nextID, 1)
	body, err := json.Marshal(mcpRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params})
	if err != nil {
		return fmt.Errorf("chatloop: mcp %s: encode: %w", method, err)
	}
	// /mcp sits behind omni's rate limiter, which charges each tool call's
	// whole duration; a few long tools in one turn spend the budget, and
	// the 429 that follows is waited out rather than failing the turn.
	resp, err := gql.DoRateLimited(ctx, s.http, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.origin+"/mcp", bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("build: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if s.credential != "" {
			req.Header.Set("Authorization", "Bearer "+s.credential)
		}
		if s.sessionID != "" {
			req.Header.Set("Mcp-Session-Id", s.sessionID)
		}
		return req, nil
	})
	if err != nil {
		return fmt.Errorf("chatloop: mcp %s: %w", method, err)
	}
	defer resp.Body.Close()
	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
		s.sessionID = sid
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, mcpBodyLimit))
	if err != nil {
		return fmt.Errorf("chatloop: mcp %s: read: %w", method, err)
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("chatloop: mcp %s: HTTP %d: %s", method, resp.StatusCode, strings.TrimSpace(string(raw[:min(len(raw), 512)])))
	}
	var env mcpResponse
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("chatloop: mcp %s: decode: %w", method, err)
	}
	if env.Error != nil {
		return fmt.Errorf("chatloop: mcp %s: %s (code %d)", method, env.Error.Message, env.Error.Code)
	}
	if out != nil {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return fmt.Errorf("chatloop: mcp %s: decode result: %w", method, err)
		}
	}
	return nil
}

// notify sends one id-less JSON-RPC notification, best effort: the
// server answers nothing, so any failure is dropped.
func (s *MCPSource) notify(ctx context.Context, method string, params any) {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.origin+"/mcp", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if s.credential != "" {
		req.Header.Set("Authorization", "Bearer "+s.credential)
	}
	if s.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", s.sessionID)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
}

// ensureInit runs initialize once per source.
func (s *MCPSource) ensureInit(ctx context.Context) error {
	if s.inited {
		return nil
	}
	var out struct{}
	if err := s.rpc(ctx, "initialize", map[string]any{
		"protocolVersion": mcpProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "garnish-chatloop", "version": "1"},
	}, &out); err != nil {
		return err
	}
	s.inited = true
	s.notify(ctx, "notifications/initialized", map[string]any{})
	return nil
}

// listTools runs tools/list and converts the entries.
func (s *MCPSource) listTools(ctx context.Context) ([]Tool, error) {
	var out struct {
		Tools []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
			Meta        *struct {
				OmniOwner string `json:"omni/owner"`
			} `json:"_meta"`
			Annotations *struct {
				ReadOnlyHint bool `json:"readOnlyHint"`
			} `json:"annotations"`
		} `json:"tools"`
	}
	if err := s.rpc(ctx, "tools/list", map[string]any{}, &out); err != nil {
		return nil, err
	}
	tools := make([]Tool, 0, len(out.Tools))
	for _, t := range out.Tools {
		tool := Tool{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema}
		if t.Meta != nil {
			tool.Owner = t.Meta.OmniOwner
		}
		if t.Annotations != nil {
			tool.ReadOnly = t.Annotations.ReadOnlyHint
		}
		tools = append(tools, tool)
	}
	return tools, nil
}

// Refresh re-runs tools/list now, replacing the cache. The loop calls
// it when the deployment may have gained tools (a plugin enabled
// mid-session); Tools serves the cache between refreshes.
func (s *MCPSource) Refresh(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureInit(ctx); err != nil {
		return err
	}
	tools, err := s.listTools(ctx)
	if err != nil {
		return err
	}
	s.cached = tools
	return nil
}

// Tools implements ToolSource: the cached list, warming it (initialize
// plus tools/list) on first use. The signature carries no error, so a
// failed warm serves the last cache — possibly empty — and the turn
// runs without tools rather than failing the person's message.
func (s *MCPSource) Tools(ctx context.Context) []Tool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cached == nil {
		if err := s.ensureInit(ctx); err != nil {
			return nil
		}
		if tools, err := s.listTools(ctx); err == nil {
			s.cached = tools
		}
	}
	return append([]Tool(nil), s.cached...)
}

// Call implements ToolSource.
func (s *MCPSource) Call(ctx context.Context, name string, args json.RawMessage) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureInit(ctx); err != nil {
		return "", false, err
	}
	var decoded any
	if trimmed := bytes.TrimSpace(args); len(trimmed) > 0 {
		if err := json.Unmarshal(trimmed, &decoded); err != nil {
			return "", false, fmt.Errorf("chatloop: mcp tools/call %s: arguments: %w", name, err)
		}
	} else {
		decoded = map[string]any{}
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := s.rpc(ctx, "tools/call", map[string]any{"name": name, "arguments": decoded}, &out); err != nil {
		return "", false, err
	}
	parts := make([]string, 0, len(out.Content))
	for _, c := range out.Content {
		if c.Type == "text" || c.Text != "" {
			parts = append(parts, c.Text)
		}
	}
	if len(parts) == 0 {
		raw, err := json.Marshal(out.Content)
		if err != nil {
			return "", out.IsError, nil
		}
		return string(raw), out.IsError, nil
	}
	return strings.Join(parts, "\n"), out.IsError, nil
}

// combinedSource presents several tool sources as one.
type combinedSource struct {
	sources []ToolSource
	owners  map[string]ToolSource
}

// Combine presents sources as one ToolSource and refuses duplicate
// tool names: the first source naming a tool owns it, and a second
// source naming it is an error naming the tool. Lists are snapshotted
// at construction for the duplicate check; Tools concatenates the live
// lists in source order.
func Combine(sources ...ToolSource) (ToolSource, error) {
	owners := map[string]ToolSource{}
	for _, src := range sources {
		if src == nil {
			continue
		}
		for _, t := range src.Tools(context.Background()) {
			if prev, dup := owners[t.Name]; dup && prev != src {
				return nil, fmt.Errorf("chatloop: duplicate tool %q", t.Name)
			}
			owners[t.Name] = src
		}
	}
	return &combinedSource{sources: append([]ToolSource(nil), sources...), owners: owners}, nil
}

// firstWinsSource presents several tool sources as one with first-wins
// overlap: the first source naming a tool owns it, and a later source
// naming it is left out of the tool list. Each clash is logged once.
type firstWinsSource struct {
	sources []ToolSource

	mu     sync.Mutex
	logged map[string]bool
}

// CombineFirstWins presents sources as one ToolSource and lets the first
// source keep a duplicated name: a later source naming it is left out of
// the tool list, logged once. Unlike Combine it never errors, so the
// built-in backend's omni source combined with its action source keeps
// serving when an action id maps onto an omni tool name — the omni tool
// wins.
func CombineFirstWins(sources ...ToolSource) ToolSource {
	return &firstWinsSource{sources: append([]ToolSource(nil), sources...), logged: map[string]bool{}}
}

// Tools implements ToolSource.
func (c *firstWinsSource) Tools(ctx context.Context) []Tool {
	var out []Tool
	seen := map[string]bool{}
	for _, src := range c.sources {
		if src == nil {
			continue
		}
		for _, t := range src.Tools(ctx) {
			if seen[t.Name] {
				c.logOnce(t.Name)
				continue
			}
			seen[t.Name] = true
			out = append(out, t)
		}
	}
	return out
}

// Call implements ToolSource, routing by the live first owner.
func (c *firstWinsSource) Call(ctx context.Context, name string, args json.RawMessage) (string, bool, error) {
	for _, src := range c.sources {
		if src == nil {
			continue
		}
		for _, t := range src.Tools(ctx) {
			if t.Name == name {
				return src.Call(ctx, name, args)
			}
		}
	}
	return "", false, fmt.Errorf("chatloop: unknown tool %q", name)
}

// logOnce records one shadowing per tool name: the first clash logs, a
// name that keeps clashing every turn does not pile up.
func (c *firstWinsSource) logOnce(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.logged[name] {
		return
	}
	c.logged[name] = true
	log.Printf("chatloop: tool %q is shadowed: the first source keeps the name", name)
}

// Call implements ToolSource, routing by the construction-time owner.
func (c *combinedSource) Call(ctx context.Context, name string, args json.RawMessage) (string, bool, error) {
	owner, ok := c.owners[name]
	if !ok || owner == nil {
		return "", false, fmt.Errorf("chatloop: unknown tool %q", name)
	}
	return owner.Call(ctx, name, args)
}

// Tools implements ToolSource.
func (c *combinedSource) Tools(ctx context.Context) []Tool {
	var out []Tool
	for _, src := range c.sources {
		if src == nil {
			continue
		}
		out = append(out, src.Tools(ctx)...)
	}
	return out
}
