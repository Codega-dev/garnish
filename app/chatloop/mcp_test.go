package chatloop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// mcpHarness is a fake omni /mcp: initialize (minting a session id),
// tools/list (one read-only, one write tool), and tools/call (isError
// for "boom"). It counts methods and records auth and session headers.
type mcpHarness struct {
	mu        sync.Mutex
	inits     int
	lists     int
	auth      []string
	sessions  []string
	server    *httptest.Server
	arguments map[string]any
}

func newMCPHarness() *mcpHarness {
	h := &mcpHarness{arguments: map[string]any{}}
	h.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var msg map[string]json.RawMessage
		_ = json.Unmarshal(body, &msg)
		var method struct {
			Method string `json:"method"`
		}
		_ = json.Unmarshal(body, &method)
		h.mu.Lock()
		h.auth = append(h.auth, r.Header.Get("Authorization"))
		_, hasID := msg["id"]
		h.mu.Unlock()
		if !hasID {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		reply := func(result any) {
			raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(msg["id"]), "result": result})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(raw)
		}
		switch method.Method {
		case "initialize":
			h.mu.Lock()
			h.inits++
			h.mu.Unlock()
			w.Header().Set("Mcp-Session-Id", "sess-abc")
			reply(map[string]any{"protocolVersion": mcpProtocolVersion})
		case "tools/list":
			h.mu.Lock()
			h.lists++
			h.sessions = append(h.sessions, r.Header.Get("Mcp-Session-Id"))
			h.mu.Unlock()
			reply(map[string]any{"tools": []any{
				map[string]any{
					"name": "search_docs", "description": "search",
					"inputSchema": map[string]any{"type": "object"},
					"_meta":       map[string]any{"omni/owner": "search"},
					"annotations": map[string]any{"readOnlyHint": true},
				},
				map[string]any{
					"name": "mutate", "description": "write",
					"inputSchema": map[string]any{"type": "object"},
				},
			}})
		case "tools/call":
			var params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(msg["params"], &params)
			h.mu.Lock()
			h.arguments[params.Name] = params.Arguments
			h.mu.Unlock()
			if params.Name == "boom" {
				reply(map[string]any{"content": []any{map[string]any{"type": "text", "text": "kaput"}}, "isError": true})
				return
			}
			reply(map[string]any{"content": []any{map[string]any{"type": "text", "text": "ran " + params.Name}}, "isError": false})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	return h
}

func TestMCPSourceListCallAndHints(t *testing.T) {
	h := newMCPHarness()
	defer h.server.Close()
	src := NewMCPSource(h.server.URL, "key-1")
	ctx := context.Background()

	tools := src.Tools(ctx)
	if len(tools) != 2 {
		t.Fatalf("tools = %+v", tools)
	}
	if !tools[0].ReadOnly || tools[0].Name != "search_docs" || tools[0].Owner != "search" {
		t.Fatalf("tool 0 = %+v", tools[0])
	}
	if tools[1].ReadOnly || tools[1].Name != "mutate" || tools[1].Owner != "" {
		t.Fatalf("an absent readOnlyHint must mean not read-only and an absent _meta no owner: %+v", tools[1])
	}

	text, isErr, err := src.Call(ctx, "mutate", json.RawMessage(`{"a":1}`))
	if err != nil || isErr || text != "ran mutate" {
		t.Fatalf("call = %q, %v, %v", text, isErr, err)
	}
	text, isErr, err = src.Call(ctx, "boom", json.RawMessage(`{}`))
	if err != nil || !isErr || text != "kaput" {
		t.Fatalf("error call = %q, %v, %v", text, isErr, err)
	}
	if got, ok := h.arguments["mutate"].(map[string]any); !ok || len(got) != 1 {
		t.Fatalf("arguments = %v", h.arguments)
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.inits != 1 {
		t.Fatalf("initializes = %d, want 1", h.inits)
	}
	if h.lists != 1 {
		t.Fatalf("lists = %d, want 1 (cached)", h.lists)
	}
	for _, a := range h.auth {
		if a != "Bearer key-1" {
			t.Fatalf("auth = %q", a)
		}
	}
	for _, s := range h.sessions {
		if s != "sess-abc" {
			t.Fatalf("session = %q", s)
		}
	}
}

func TestMCPSourceRefreshRelists(t *testing.T) {
	h := newMCPHarness()
	defer h.server.Close()
	src := NewMCPSource(h.server.URL, "key-1")
	ctx := context.Background()

	_ = src.Tools(ctx)
	if err := src.Refresh(ctx); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lists != 2 {
		t.Fatalf("lists = %d, want 2", h.lists)
	}
}

func TestMCPSourceProtocolError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"no such method"}}`)
	}))
	defer srv.Close()
	src := NewMCPSource(srv.URL, "key-1")
	if _, _, err := src.Call(context.Background(), "x", json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(), "no such method") {
		t.Fatalf("err = %v", err)
	}
}
