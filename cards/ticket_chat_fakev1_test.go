package cards

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"example.com/garnish/app/chatbackend"
	"example.com/garnish/app/server/gql"
	"example.com/omni/omnichat"
	"github.com/ricochet2200/glimmer/inputs"
)

// fakeV1 is a fake omni: /v1/models, /v1/chat/completions (SSE),
// /plugin/chat.* and /mcp, plus the GraphQL endpoint. One harness
// drives the new built-in tests end to end.
type fakeV1 struct {
	server *httptest.Server
	mu     sync.Mutex

	modelsData []byte
	// completions is a script: one entry per /v1/chat/completions
	// call; each entry is the SSE chunks to send, or a tool call.
	scripts []fakeCompletion
	// completionStatus, when set, answers every /v1/chat/completions
	// with that status and completionBody instead of a stream.
	completionStatus int
	completionBody   string
	// requests records every chat completion request body.
	requests []json.RawMessage
	// convHeaders records the X-Omni-Conversation header of each request.
	convHeaders []string
	convSeq     int
	// created records chat.conversation.create titles.
	created []string

	// mcpTools is the /mcp tools/list answer.
	mcpTools []fakeMCPTool
	// mcpCalls records tools/call names.
	mcpCalls []string

	// stored is the conversation the GraphQL thread load answers for.
	stored fakeStored

	// approvals records mci.chat.approve bodies.
	approvals []map[string]any

	// uploads records the presigned-PUT bytes the files flow received.
	uploads   []uploadedFile
	uploadSeq int
}

type uploadedFile struct {
	ID, Name, MIME string
	Data           []byte
}

type fakeCompletion struct {
	// text, when set, is streamed as one content delta.
	text string
	// tool, when set, streams one tool call with these arguments.
	tool      string
	toolArgs  string
	toolID    string
	afterText string
}

type fakeMCPTool struct {
	Name     string
	ReadOnly bool
	Owner    string
	Result   string // tools/call text result
}

type fakeStored struct {
	ID       string
	Comments []fakeComment
	Turns    []fakeTurn
}

type fakeComment struct {
	ID, Body, Resolution, CreatedAt string
}

type fakeTurn struct {
	ID, CommentID   string
	Turn            int
	Role, Status    string
	ToolCalls       string // JSON, or ""
	ToolCallID      string
	ToolName        string
	ToolOutput      string
	ToolOutcome     string
	ProposalID      string
	ProposalName    string
	ProposalSummary string
	ProposalDetail  string
}

func newFakeV1(t *testing.T) *fakeV1 {
	t.Helper()
	f := &fakeV1{
		modelsData: []byte(`{"data":[
			{"id":"m1","name":"M One","owned_by":"omni","reasoning":{"supported_efforts":["low","high"],"default_effort":"high"}},
			{"id":"m2","name":"M Two","owned_by":"omni","reasoning":{"supported_efforts":["low","medium"],"default_effort":"medium"}}
		]}`),
	}
	srv := httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(srv.Close)
	f.server = srv
	return f
}

func (f *fakeV1) handle(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/upload/"):
		f.uploadPut(w, r)
	case r.URL.Path == "/v1/models":
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(f.modelsData)
	case r.URL.Path == "/v1/chat/completions":
		f.chatCompletion(w, r)
	case r.URL.Path == "/mcp":
		f.mcp(w, r)
	case strings.HasPrefix(r.URL.Path, "/plugin/"):
		f.plugin(w, r)
	case r.Method == http.MethodGet:
		w.WriteHeader(http.StatusUpgradeRequired)
	default:
		f.graphql(w, r)
	}
}

func (f *fakeV1) uploadPut(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.uploads = append(f.uploads, uploadedFile{ID: strings.TrimPrefix(r.URL.Path, "/upload/"), Data: data})
	f.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (f *fakeV1) uploadCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.uploads)
}

func (f *fakeV1) lastUpload() uploadedFile {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.uploads) == 0 {
		return uploadedFile{}
	}
	return f.uploads[len(f.uploads)-1]
}

func (f *fakeV1) chatCompletion(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	status, respBody := f.completionStatus, f.completionBody
	f.mu.Unlock()
	if status != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, respBody)
		return
	}
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.requests = append(f.requests, body)
	f.convHeaders = append(f.convHeaders, r.Header.Get("X-Omni-Conversation"))
	var script fakeCompletion
	if len(f.scripts) > 0 {
		script = f.scripts[0]
		f.scripts = f.scripts[1:]
	} else {
		script = fakeCompletion{text: "ok"}
	}
	f.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	flush := func(chunk map[string]any) {
		raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": chunk}}})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
	}
	if script.tool != "" {
		flush(map[string]any{"tool_calls": []any{map[string]any{
			"index": 0, "id": script.toolID, "type": "function",
			"function": map[string]any{"name": script.tool, "arguments": script.toolArgs},
		}}})
	} else if script.text != "" {
		flush(map[string]any{"content": script.text})
	}
	if script.afterText != "" {
		flush(map[string]any{"content": script.afterText})
	}
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
}

func (f *fakeV1) mcp(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req struct {
		Method string `json:"method"`
		Params struct {
			Name string `json:"name"`
		} `json:"params"`
	}
	_ = json.Unmarshal(body, &req)
	var result json.RawMessage
	switch req.Method {
	case "initialize":
		result = json.RawMessage(`{"protocolVersion":"2025-06-18","capabilities":{}}`)
	case "tools/list":
		f.mu.Lock()
		tools := f.mcpTools
		f.mu.Unlock()
		var list []any
		for _, t := range tools {
			entry := map[string]any{
				"name": t.Name, "description": t.Name,
				"inputSchema": map[string]any{"type": "object"},
			}
			if t.ReadOnly {
				entry["annotations"] = map[string]any{"readOnlyHint": true}
			}
			if t.Owner != "" {
				entry["_meta"] = map[string]any{"omni/owner": t.Owner}
			}
			list = append(list, entry)
		}
		raw, _ := json.Marshal(map[string]any{"tools": list})
		result = raw
	case "tools/call":
		f.mu.Lock()
		f.mcpCalls = append(f.mcpCalls, req.Params.Name)
		f.mu.Unlock()
		text := "done"
		for _, t := range f.mcpTools {
			if t.Name == req.Params.Name && t.Result != "" {
				text = t.Result
			}
		}
		raw, _ := json.Marshal(map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}})
		result = raw
	default:
		result = json.RawMessage(`{}`)
	}
	raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "result": json.RawMessage(result)})
	_, _ = w.Write(raw)
}

func (f *fakeV1) plugin(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/plugin/chat.conversation.create":
		f.mu.Lock()
		f.convSeq++
		id := fmt.Sprintf("conv-%d", f.convSeq)
		f.mu.Unlock()
		_, _ = io.WriteString(w, `{"ticket_id":"`+id+`"}`)
	case "/plugin/chat.conversation.stop":
		_, _ = io.WriteString(w, `{}`)
	case "/plugin/chat.models":
		_, _ = io.WriteString(w, `{"tiers":["strong"]}`)
	case "/plugin/mci.chat.approve":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.approvals = append(f.approvals, body)
		f.mu.Unlock()
		_, _ = io.WriteString(w, `{}`)
	default:
		_, _ = io.WriteString(w, `{}`)
	}
}

func (f *fakeV1) graphql(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	_ = json.Unmarshal(body, &req)
	f.mu.Lock()
	stored := f.stored
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.Contains(req.Query, "ticketComments") && !strings.Contains(req.Query, "mutation"):
		var rows []string
		for _, c := range stored.Comments {
			rows = append(rows, fmt.Sprintf(`{"id":%q,"body":%q,"resolution":%q,"createdAt":%q}`, c.ID, c.Body, c.Resolution, c.CreatedAt))
		}
		_, _ = io.WriteString(w, `{"data":{"ticketComments":[`+strings.Join(rows, ",")+`]}}`)
	case strings.Contains(req.Query, "ticketCommentTurns"):
		var rows []string
		for _, t := range stored.Turns {
			tc := "null"
			if t.ToolCalls != "" {
				tc = t.ToolCalls
			}
			rows = append(rows, fmt.Sprintf(`{"id":%q,"commentId":%q,"turn":%d,"role":%q,"status":%q,"toolCalls":%s,"toolCallId":%q,"toolName":%q,"toolOutput":%q,"toolOutcome":%q,"proposalId":%q,"proposalName":%q,"proposalSummary":%q,"proposalDetail":%q}`,
				t.ID, t.CommentID, t.Turn, t.Role, t.Status, tc, t.ToolCallID, t.ToolName, t.ToolOutput, t.ToolOutcome, t.ProposalID, t.ProposalName, t.ProposalSummary, t.ProposalDetail))
		}
		_, _ = io.WriteString(w, `{"data":{"ticketCommentTurns":[`+strings.Join(rows, ",")+`]}}`)
	case strings.Contains(req.Query, "requestUploadFiles"):
		f.mu.Lock()
		f.uploadSeq++
		id := fmt.Sprintf("file-%d", f.uploadSeq)
		f.mu.Unlock()
		_, _ = w.Write([]byte(fmt.Sprintf(`{"data":{"requestUploadFiles":{"id":%q,"presignedURL":%q,"method":"PUT","headers":[],"formParams":[]}}}`, id, f.server.URL+"/upload/"+id)))
	case strings.Contains(req.Query, "confirmUploadFiles"):
		_, _ = w.Write([]byte(`{"data":{"confirmUploadFiles":{"id":"file-1"}}}`))
	case strings.Contains(req.Query, "createFolders"):
		_, _ = w.Write([]byte(`{"data":{"createFolders":{"id":"folder-1"}}}`))
	case strings.Contains(req.Query, "groups"):
		_, _ = w.Write([]byte(`{"data":{"groups":[{"id":"group-1"}]}}`))
	case strings.Contains(req.Query, "plugins"):
		_, _ = io.WriteString(w, `{"data":{"plugins":[{"connected":true,"status":"ready","statusMessage":""}]}}`)
	case strings.Contains(req.Query, "tickets") && strings.Contains(req.Query, "conversations"):
		_, _ = io.WriteString(w, `{"data":{"tickets":[]}}`)
	case strings.Contains(req.Query, "workflowStates"):
		_, _ = io.WriteString(w, `{"data":{"workflowStates":[]}}`)
	default:
		_, _ = io.WriteString(w, `{"data":{}}`)
	}
}

func (f *fakeV1) lastRequest() json.RawMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		return nil
	}
	return f.requests[len(f.requests)-1]
}

func (f *fakeV1) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

// fakeV1Panel builds a panel on the fake omni: presence off, the model
// model list faked synchronously, and the built-in service built
// over the fake's origin through builtinConfigFn.
func fakeV1Panel(t *testing.T, id string, f *fakeV1) *TicketChatPanel {
	t.Helper()
	p := NewTicketChatPanel(id)
	t.Cleanup(p.Close)
	p.listModelsFn = func(context.Context) ([]inputs.ChatModel, error) {
		return []inputs.ChatModel{
			{ID: "m1", Label: "M One", Efforts: []string{"low", "high"}, DefaultEffort: "high"},
			{ID: "m2", Label: "M Two", Efforts: []string{"low", "medium"}, DefaultEffort: "medium"},
		}, nil
	}
	p.pluginStatusFn = func(context.Context) (chatbackend.PluginStatus, error) {
		return chatbackend.PluginStatus{Registered: true, Connected: true, Status: "ready"}, nil
	}
	p.builtinConfigFn = func(endpoint, token string) omnichat.Config {
		return fakeV1Config(endpoint, token, f)
	}
	p.SetEndpointURL(f.server.URL + "/query")
	p.SetAPIToken("tok")
	p.refreshBuiltinModelsAsync()
	p.Update()
	return p
}

// fakeV1Config builds the omnichat.Config for the fake's origin: the
// Transport queries the fake's GraphQL endpoint, while /v1 and /mcp
// hit the fake directly through the Origin.
func fakeV1Config(endpoint, token string, f *fakeV1) omnichat.Config {
	return omnichat.Config{
		Origin:    strings.TrimSuffix(endpoint, "/query"),
		Bearer:    token,
		Transport: chatbackend.NewTransport(gql.New(endpoint, token)),
	}
}
