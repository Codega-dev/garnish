package chatloop

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/inputs"
)

// fakeStore is the in-memory Store: rows in a map, seq climbing per
// append, one shared watch channel the test fires by hand. flipAfter
// flips the fetched row to done/flipText from the nth Get on, which is
// how the missed-event test simulates a timer-only recovery.
type fakeStore struct {
	mu        sync.Mutex
	rows      map[string]Row
	seq       int
	sessionID string
	titles    []string
	watchCh   chan Row
	gets      int
	flipAfter int
	flipText  string
	outcomes  []Outcome
}

func newFakeStore() *fakeStore {
	return &fakeStore{rows: map[string]Row{}, watchCh: make(chan Row, 64)}
}

func (s *fakeStore) CreateSession(_ context.Context, title string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.titles = append(s.titles, title)
	s.sessionID = "sess-1"
	return "sess-1", nil
}

func (s *fakeStore) ListSessions(_ context.Context) ([]Session, error) { return nil, nil }

func (s *fakeStore) addRole(sessionID, role, status string) Row {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	id := fmt.Sprintf("row-%d", s.seq)
	r := Row{ID: id, SessionID: sessionID, Seq: s.seq, Role: role, Status: status}
	s.rows[id] = r
	return r
}

func (s *fakeStore) put(r Row) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[r.ID] = r
}

func (s *fakeStore) fire(r Row) {
	select {
	case s.watchCh <- r:
	default:
	}
}

func (s *fakeStore) Get(_ context.Context, id string) (Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gets++
	r, ok := s.rows[id]
	if !ok {
		return Row{}, fmt.Errorf("no row %s", id)
	}
	if s.flipAfter > 0 && s.gets >= s.flipAfter {
		r.Status = "done"
		r.Content = s.flipText
		s.rows[id] = r
	}
	return r, nil
}

func (s *fakeStore) List(_ context.Context, sessionID string) ([]Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Row
	for _, r := range s.rows {
		if r.SessionID == sessionID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out, nil
}

func (s *fakeStore) Watch(ctx context.Context, _ string) <-chan Row { return s.watchCh }

// fakeModel scripts turns: every StartTurn inserts a streaming
// assistant row, then onStart finalizes it (or leaves it streaming for
// the test's own driver). startedCh carries each message id for tests
// that drive from another goroutine.
type fakeModel struct {
	mu          sync.Mutex
	store       *fakeStore
	turns       int
	started     []string
	startedCh   chan string
	stopped     []string
	stopTickets []string
	models      []string
	tiers       []string
	systems     []string
	tools       [][]ToolDef
	requests    []TurnRequest
	onStart     func(n int, r *Row)
}

func newFakeModel(store *fakeStore) *fakeModel {
	return &fakeModel{store: store, startedCh: make(chan string, 16)}
}

func (m *fakeModel) Models(context.Context) (ModelList, error) { return ModelList{}, nil }

func (m *fakeModel) StartTurn(ctx context.Context, req TurnRequest) (string, error) {
	sessionID, model, system, tools := req.SessionID, req.Model, req.System, req.Tools
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Mimic the plugin's ticket path: the person's message and the tool
	// results become comment rows beside the streaming reply.
	if strings.TrimSpace(req.Content) != "" || len(req.Attachments) > 0 {
		u := m.store.addRole(sessionID, "user", "done")
		u.Content = req.Content
		u.Attachments = append([]Attachment(nil), req.Attachments...)
		m.store.put(u)
	}
	for _, tr := range req.ToolResults {
		t := m.store.addRole(sessionID, "tool", "done")
		t.Content = tr.Text
		t.ToolCallID = tr.CallID
		m.store.put(t)
		m.store.mu.Lock()
		m.store.outcomes = append(m.store.outcomes, tr.Outcome)
		m.store.mu.Unlock()
	}
	r := m.store.addRole(sessionID, "assistant", "streaming")
	m.mu.Lock()
	m.turns++
	n := m.turns
	m.started = append(m.started, r.ID)
	m.models = append(m.models, model)
	m.tiers = append(m.tiers, req.Tier)
	m.systems = append(m.systems, system)
	m.tools = append(m.tools, tools)
	req.ToolResults = append([]ToolResult(nil), req.ToolResults...)
	req.Attachments = append([]Attachment(nil), req.Attachments...)
	m.requests = append(m.requests, req)
	m.mu.Unlock()
	if m.onStart != nil {
		m.onStart(n, &r)
		m.store.put(r)
	}
	select {
	case m.startedCh <- r.ID:
	default:
	}
	return r.ID, nil
}

func (m *fakeModel) StopTurn(_ context.Context, sessionID, messageID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopTickets = append(m.stopTickets, sessionID)
	m.stopped = append(m.stopped, messageID)
	return nil
}

// fakeTools records calls and answers through handler.
type fakeTools struct {
	mu      sync.Mutex
	tools   []Tool
	calls   []string
	handler func(name string, args json.RawMessage) (string, bool, error)
}

func (f *fakeTools) Tools(context.Context) []Tool { return append([]Tool(nil), f.tools...) }

func (f *fakeTools) Call(_ context.Context, name string, args json.RawMessage) (string, bool, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name)
	f.mu.Unlock()
	if f.handler != nil {
		return f.handler(name, args)
	}
	return "ok", false, nil
}

// fakeApprover records proposals and answers allow/err.
type fakeApprover struct {
	mu       sync.Mutex
	requests []string
	allow    bool
}

func (f *fakeApprover) Approve(_ context.Context, name, _, _ string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, name)
	return f.allow, nil
}

// chunkSink collects sunk chunks.
type chunkSink struct {
	mu     sync.Mutex
	chunks []inputs.ChatChunk
}

func (s *chunkSink) fn(ch inputs.ChatChunk) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chunks = append(s.chunks, ch)
}

func (s *chunkSink) last() inputs.ChatChunk {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chunks[len(s.chunks)-1]
}

// toolRow finds a tool row by id across all sunk chunks, newest first.
func (s *chunkSink) toolRow(id string) (inputs.ChatMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.chunks) - 1; i >= 0; i-- {
		for _, m := range s.chunks[i].Rows {
			if m.ID == id && m.Role == inputs.ChatRoleTool {
				return m, true
			}
		}
	}
	return inputs.ChatMessage{}, false
}

func testLoop(store *fakeStore, model *fakeModel, tools *fakeTools, approver *fakeApprover) *Loop {
	return &Loop{Store: store, Model: model, Tools: tools, Approver: approver}
}

func readOnlyTool() Tool {
	return Tool{Name: "search_docs", Description: "search", InputSchema: json.RawMessage(`{"type":"object"}`), ReadOnly: true, Owner: "omni"}
}

func writeTool() Tool {
	return Tool{Name: "mutate", Description: "write", InputSchema: json.RawMessage(`{"type":"object"}`)}
}

func TestRespondPlainAnswer(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(_ int, r *Row) {
		r.Status = "done"
		r.Content = "hello"
	}
	tools := &fakeTools{}
	approver := &fakeApprover{}
	sink := &chunkSink{}
	loop := testLoop(store, model, tools, approver)

	if err := loop.Respond(context.Background(), inputs.ChatRequest{Text: "Hi there"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if loop.SessionID != "sess-1" {
		t.Fatalf("session = %q", loop.SessionID)
	}
	if len(store.titles) != 1 || store.titles[0] != "Hi there" {
		t.Fatalf("titles = %q", store.titles)
	}
	rows, _ := store.List(context.Background(), "sess-1")
	if len(rows) != 2 || rows[0].Role != "user" || rows[0].Content != "Hi there" {
		t.Fatalf("stored rows = %+v", rows)
	}
	last := sink.last()
	if len(last.Rows) != 1 || last.Rows[0].Role != inputs.ChatRoleAssistant || last.Rows[0].Text != "hello" {
		t.Fatalf("last chunk = %+v", last.Rows)
	}
	if last.Rows[0].ID != model.started[0] {
		t.Fatalf("assistant row id = %q, want transcript row %q", last.Rows[0].ID, model.started[0])
	}
	if len(approver.requests) != 0 {
		t.Fatalf("approvals asked = %v", approver.requests)
	}
	if model.systems[0] != SystemPrompt {
		t.Fatalf("system = %q", model.systems[0])
	}
}

func TestRespondReadOnlyToolNeedsNoApproval(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(n int, r *Row) {
		r.Status = "done"
		if n == 1 {
			r.ToolCalls = []ToolCall{{ID: "call-1", Name: "search_docs", Arguments: `{"q":"x"}`}}
		} else {
			r.Content = "final"
		}
	}
	tools := &fakeTools{tools: []Tool{readOnlyTool()}}
	tools.handler = func(name string, _ json.RawMessage) (string, bool, error) {
		return "found it", false, nil
	}
	approver := &fakeApprover{}
	sink := &chunkSink{}

	if err := testLoop(store, model, tools, approver).Respond(context.Background(), inputs.ChatRequest{Text: "q"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if len(approver.requests) != 0 {
		t.Fatalf("approvals asked = %v", approver.requests)
	}
	if len(tools.calls) != 1 || tools.calls[0] != "search_docs" {
		t.Fatalf("tool calls = %v", tools.calls)
	}
	rows, _ := store.List(context.Background(), "sess-1")
	var tool *Row
	for i := range rows {
		if rows[i].Role == "tool" {
			tool = &rows[i]
		}
	}
	if tool == nil || tool.ToolCallID != "call-1" || tool.Content != "found it" {
		t.Fatalf("tool rows = %+v", rows)
	}
	if got := sink.last().Rows; len(got) == 0 || got[len(got)-1].Text != "final" {
		t.Fatalf("last chunk = %+v", got)
	}
	if len(model.started) != 2 {
		t.Fatalf("turns = %d", len(model.started))
	}
}

func TestRespondWriteToolApproved(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(n int, r *Row) {
		r.Status = "done"
		if n == 1 {
			r.ToolCalls = []ToolCall{{ID: "c1", Name: "mutate", Arguments: `{"x":1}`}}
		} else {
			r.Content = "done"
		}
	}
	tools := &fakeTools{tools: []Tool{writeTool()}}
	called := false
	tools.handler = func(_ string, args json.RawMessage) (string, bool, error) {
		called = true
		if string(args) != `{"x":1}` {
			t.Errorf("args = %s", args)
		}
		return "wrote", false, nil
	}
	approver := &fakeApprover{allow: true}
	sink := &chunkSink{}

	if err := testLoop(store, model, tools, approver).Respond(context.Background(), inputs.ChatRequest{Text: "go"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if !called {
		t.Fatal("tool was not called")
	}
	if len(approver.requests) != 1 || approver.requests[0] != "mutate" {
		t.Fatalf("approvals = %v", approver.requests)
	}
	row, ok := sink.toolRow("c1")
	if !ok || row.Meta["status"] != "done" || row.Detail != "wrote" {
		t.Fatalf("tool row = %+v", row)
	}
}

func TestRespondWriteToolDeclined(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(n int, r *Row) {
		r.Status = "done"
		if n == 1 {
			r.ToolCalls = []ToolCall{{ID: "c1", Name: "mutate", Arguments: `{"x":1}`}}
		} else {
			r.Content = "done"
		}
	}
	tools := &fakeTools{tools: []Tool{writeTool()}}
	tools.handler = func(string, json.RawMessage) (string, bool, error) {
		t.Error("tool must not run after a decline")
		return "", false, nil
	}
	approver := &fakeApprover{allow: false}
	sink := &chunkSink{}

	if err := testLoop(store, model, tools, approver).Respond(context.Background(), inputs.ChatRequest{Text: "go"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if len(tools.calls) != 0 {
		t.Fatalf("tool calls = %v", tools.calls)
	}
	rows, _ := store.List(context.Background(), "sess-1")
	found := false
	for _, r := range rows {
		if r.Role == "tool" && r.ToolCallID == "c1" && strings.Contains(r.Content, "declined") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no declined tool row in %+v", rows)
	}
	if len(model.started) != 2 {
		t.Fatalf("turns = %d, want the loop to continue after a decline", len(model.started))
	}
}

func TestRespondTwoCallsRunInOrder(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(n int, r *Row) {
		r.Status = "done"
		if n == 1 {
			r.ToolCalls = []ToolCall{
				{ID: "c1", Name: "search_docs", Arguments: `{}`},
				{ID: "c2", Name: "mutate", Arguments: `{}`},
			}
		} else {
			r.Content = "done"
		}
	}
	tools := &fakeTools{tools: []Tool{readOnlyTool(), writeTool()}}
	sink := &chunkSink{}
	loop := testLoop(store, model, tools, &fakeApprover{allow: true})
	loop.Uploader = &fakeUploader{fileID: "file-1"}

	req := inputs.ChatRequest{Text: "go", Attachments: []inputs.ChatAttachment{
		{Name: "pic.png", MIME: "image/png", Data: []byte{0x89, 0x50}},
	}}
	if err := loop.Respond(context.Background(), req, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if len(tools.calls) != 2 || tools.calls[0] != "search_docs" || tools.calls[1] != "mutate" {
		t.Fatalf("tool calls = %v", tools.calls)
	}
	if len(model.requests) != 2 {
		t.Fatalf("StartTurn calls = %d, want 2", len(model.requests))
	}
	first, second := model.requests[0], model.requests[1]
	at := []Attachment{{FileID: "file-1", Name: "pic.png", MIME: "image/png"}}
	if first.Content != "go" || len(first.Attachments) != 1 || first.Attachments[0] != at[0] {
		t.Fatalf("first request content/attachments = %q %+v", first.Content, first.Attachments)
	}
	if len(first.ToolResults) != 0 {
		t.Fatalf("first request tool results = %+v, want none", first.ToolResults)
	}
	if second.Content != "" || len(second.Attachments) != 0 {
		t.Fatalf("second request content/attachments = %q %+v, want empty", second.Content, second.Attachments)
	}
	want := []ToolResult{
		{CallID: "c1", Name: "search_docs", Text: "ok", Outcome: OutcomeOK},
		{CallID: "c2", Name: "mutate", Text: "ok", Outcome: OutcomeOK},
	}
	if len(second.ToolResults) != len(want) {
		t.Fatalf("second request tool results = %+v, want %+v", second.ToolResults, want)
	}
	for i := range want {
		if second.ToolResults[i] != want[i] {
			t.Fatalf("tool result %d = %+v, want %+v", i, second.ToolResults[i], want[i])
		}
	}
}

func TestRespondToolErrorFedBackThenAnswered(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(n int, r *Row) {
		r.Status = "done"
		if n == 1 {
			r.ToolCalls = []ToolCall{{ID: "c1", Name: "search_docs", Arguments: `{}`}}
		} else {
			r.Content = "recovered"
		}
	}
	tools := &fakeTools{tools: []Tool{readOnlyTool()}}
	tools.handler = func(string, json.RawMessage) (string, bool, error) { return "kaput", true, nil }
	sink := &chunkSink{}

	if err := testLoop(store, model, tools, &fakeApprover{}).Respond(context.Background(), inputs.ChatRequest{Text: "go"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	row, ok := sink.toolRow("c1")
	if !ok || row.Meta["status"] != "error" || row.Detail != "kaput" {
		t.Fatalf("tool row = %+v", row)
	}
	if len(model.started) != 2 {
		t.Fatalf("turns = %d, want the error fed back into a second turn", len(model.started))
	}
}

func TestRespondUnknownToolAndInvalidArgsAreErrorResults(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(n int, r *Row) {
		r.Status = "done"
		if n == 1 {
			r.ToolCalls = []ToolCall{
				{ID: "c-no", Name: "nope", Arguments: `{}`},
				{ID: "c-bad", Name: "search_docs", Arguments: `{bad`},
			}
		} else {
			r.Content = "recovered"
		}
	}
	tools := &fakeTools{tools: []Tool{readOnlyTool()}}
	sink := &chunkSink{}

	if err := testLoop(store, model, tools, &fakeApprover{}).Respond(context.Background(), inputs.ChatRequest{Text: "go"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if len(tools.calls) != 0 {
		t.Fatalf("tool calls = %v", tools.calls)
	}
	for id, want := range map[string]string{"c-no": "unknown tool", "c-bad": "invalid arguments"} {
		row, ok := sink.toolRow(id)
		if !ok || row.Meta["status"] != "error" || !strings.Contains(row.Detail, want) {
			t.Fatalf("tool row %s = %+v, want %q", id, row, want)
		}
	}
	if len(model.started) != 2 {
		t.Fatalf("turns = %d", len(model.started))
	}
}

func TestRespondStepLimit(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(_ int, r *Row) {
		r.Status = "done"
		r.ToolCalls = []ToolCall{{ID: "c1", Name: "search_docs", Arguments: `{}`}}
	}
	tools := &fakeTools{tools: []Tool{readOnlyTool()}}
	sink := &chunkSink{}
	loop := testLoop(store, model, tools, &fakeApprover{})
	loop.MaxSteps = 1

	err := loop.Respond(context.Background(), inputs.ChatRequest{Text: "go"}, sink.fn)
	if err == nil || !strings.Contains(err.Error(), "step limit") {
		t.Fatalf("err = %v, want a step-limit error", err)
	}
	if len(model.started) != 1 {
		t.Fatalf("turns = %d, want 1", len(model.started))
	}
	if len(loop.pending) != 1 || loop.pending[0].CallID != "c1" || loop.pending[0].Outcome != OutcomeOK {
		t.Fatalf("pending results = %+v, want the finished turn's c1 result kept", loop.pending)
	}
}

// Tool results produced but not sent when the step limit ends a message
// go with the next message's first StartTurn and are forgotten once it
// succeeds.
func TestRespondUnsentToolResultsGoWithNextTurn(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(n int, r *Row) {
		r.Status = "done"
		if n == 1 {
			r.ToolCalls = []ToolCall{{ID: "c1", Name: "search_docs", Arguments: `{}`}}
		} else {
			r.Content = "final"
		}
	}
	tools := &fakeTools{tools: []Tool{readOnlyTool()}}
	sink := &chunkSink{}
	loop := testLoop(store, model, tools, &fakeApprover{})
	loop.MaxSteps = 1

	if err := loop.Respond(context.Background(), inputs.ChatRequest{Text: "first"}, sink.fn); err == nil || !strings.Contains(err.Error(), "step limit") {
		t.Fatalf("first Respond err = %v, want a step-limit error", err)
	}
	if err := loop.Respond(context.Background(), inputs.ChatRequest{Text: "second"}, sink.fn); err != nil {
		t.Fatalf("second Respond: %v", err)
	}
	if err := loop.Respond(context.Background(), inputs.ChatRequest{Text: "third"}, sink.fn); err != nil {
		t.Fatalf("third Respond: %v", err)
	}
	if len(model.requests) != 3 {
		t.Fatalf("StartTurn calls = %d, want 3", len(model.requests))
	}
	carried := model.requests[1]
	if carried.Content != "second" || len(carried.ToolResults) != 1 {
		t.Fatalf("second message first turn = %+v, want its text plus the carried result", carried)
	}
	got := carried.ToolResults[0]
	if got.CallID != "c1" || got.Name != "search_docs" || got.Text != "ok" || got.Outcome != OutcomeOK {
		t.Fatalf("carried result = %+v", got)
	}
	if next := model.requests[2]; next.Content != "third" || len(next.ToolResults) != 0 {
		t.Fatalf("third message first turn = %+v, want the carried result forgotten", next)
	}
}

func TestRespondErrorRowEndsTheTurn(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(_ int, r *Row) {
		r.Status = "error"
		r.Error = "model exploded"
	}
	sink := &chunkSink{}

	err := testLoop(store, model, &fakeTools{}, &fakeApprover{}).Respond(context.Background(), inputs.ChatRequest{Text: "go"}, sink.fn)
	if err == nil || !strings.Contains(err.Error(), "model exploded") {
		t.Fatalf("err = %v", err)
	}
}

func TestRespondCancelCallsStopTurn(t *testing.T) {
	old := pollInterval
	pollInterval = 5 * time.Millisecond
	defer func() { pollInterval = old }()

	store := newFakeStore()
	model := newFakeModel(store)
	sink := &chunkSink{}
	loop := testLoop(store, model, &fakeTools{}, &fakeApprover{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-model.startedCh
		cancel()
	}()
	err := loop.Respond(ctx, inputs.ChatRequest{Text: "go"}, sink.fn)
	if err != context.Canceled {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if len(model.stopped) != 1 || model.stopped[0] != model.started[0] {
		t.Fatalf("stopped = %v, started = %v", model.stopped, model.started)
	}
	if len(model.stopTickets) != 1 || model.stopTickets[0] != "sess-1" {
		t.Fatalf("stopped tickets = %v, want [sess-1]", model.stopTickets)
	}
}

func TestRespondMissedEventRecoveredByTimer(t *testing.T) {
	old := pollInterval
	pollInterval = 5 * time.Millisecond
	defer func() { pollInterval = old }()

	store := newFakeStore()
	store.flipAfter = 3
	store.flipText = "late answer"
	model := newFakeModel(store)
	// Leave the row streaming: no watch event is ever fired, so only
	// the timer's refetch can observe the done flip.
	sink := &chunkSink{}

	if err := testLoop(store, model, &fakeTools{}, &fakeApprover{}).Respond(context.Background(), inputs.ChatRequest{Text: "go"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if got := sink.last().Rows; len(got) == 0 || got[len(got)-1].Text != "late answer" {
		t.Fatalf("last chunk = %+v", got)
	}
}

func TestRespondChunkRowsCarryStableIDs(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(_ int, r *Row) {
		r.Status = "done"
		r.Thinking = "hmm"
		r.Content = "ans"
		r.ToolCalls = []ToolCall{{ID: "c-1", Name: "search_docs", Arguments: `{"q":"x"}`}}
	}
	tools := &fakeTools{tools: []Tool{readOnlyTool()}}
	sink := &chunkSink{}
	loop := testLoop(store, model, tools, &fakeApprover{})
	loop.MaxSteps = 1
	_ = loop.Respond(context.Background(), inputs.ChatRequest{Text: "go"}, sink.fn)

	msgID := model.started[0]
	// The follow sinks the turn's rows while streaming (all running);
	// the post-execution sink flips the tool row to done. Find the
	// streaming chunk and check its stable ids.
	var rows []inputs.ChatMessage
	for _, ch := range sink.chunks {
		if len(ch.Rows) == 3 {
			rows = ch.Rows
			break
		}
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %+v", sink.chunks)
	}
	if rows[0].ID != msgID+"#thinking" || rows[0].Role != inputs.ChatRoleThinking || rows[0].Text != "hmm" {
		t.Fatalf("thinking row = %+v", rows[0])
	}
	if rows[1].ID != msgID || rows[1].Role != inputs.ChatRoleAssistant || rows[1].Text != "ans" {
		t.Fatalf("assistant row = %+v", rows[1])
	}
	if rows[2].ID != "c-1" || rows[2].Role != inputs.ChatRoleTool || rows[2].Meta["status"] != "running" {
		t.Fatalf("tool row = %+v", rows[2])
	}
}

func TestRespondModelFromRequestContext(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(_ int, r *Row) { r.Status = "done"; r.Content = "ok" }
	loop := testLoop(store, model, &fakeTools{}, &fakeApprover{})

	req := inputs.ChatRequest{Text: "go", Context: inputs.ChatContext{Values: map[string]string{"model": "m-shop"}}}
	if err := loop.Respond(context.Background(), req, (&chunkSink{}).fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if len(model.models) != 1 || model.models[0] != "m-shop" {
		t.Fatalf("models = %v", model.models)
	}

	store2 := newFakeStore()
	model2 := newFakeModel(store2)
	model2.onStart = func(_ int, r *Row) { r.Status = "done"; r.Content = "ok" }
	if err := testLoop(store2, model2, &fakeTools{}, &fakeApprover{}).Respond(context.Background(), inputs.ChatRequest{Text: "go"}, (&chunkSink{}).fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if len(model2.models) != 1 || model2.models[0] != "" {
		t.Fatalf("models = %v, want empty (the server default)", model2.models)
	}
}

func TestTitleOf(t *testing.T) {
	if got := TitleOf("Hello\nworld"); got != "Hello" {
		t.Fatalf("title = %q", got)
	}
	if got := TitleOf(""); got != "" {
		t.Fatalf("title = %q", got)
	}
	long := strings.Repeat("x", 200)
	if got := TitleOf(long); len([]rune(got)) != 80 {
		t.Fatalf("title runes = %d", len([]rune(got)))
	}
}

func TestLoadReturnsStoredTranscript(t *testing.T) {
	store := newFakeStore()
	put := func(seq int, role, status, content, thinking, callID string) {
		r := Row{ID: fmt.Sprintf("id-%d", seq), SessionID: "sess-9", Seq: seq, Role: role, Status: status, Content: content, Thinking: thinking, ToolCallID: callID}
		store.put(r)
	}
	put(1, "user", "done", "hi", "", "")
	put(2, "assistant", "done", "ans", "t", "")
	put(3, "tool", "done", "res", "", "c1")
	put(4, "system", "done", "note", "", "")
	loop := &Loop{Store: store, SessionID: "sess-9"}

	msgs, err := loop.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []struct {
		role inputs.ChatRole
		text string
		id   string
	}{
		{inputs.ChatRoleUser, "hi", "id-1"},
		{inputs.ChatRoleThinking, "t", "id-2#thinking"},
		{inputs.ChatRoleAssistant, "ans", "id-2"},
		{inputs.ChatRoleTool, "res", "id-3"},
		{inputs.ChatRoleSystem, "note", "id-4"},
	}
	if len(msgs) != len(want) {
		t.Fatalf("messages = %+v", msgs)
	}
	for i, w := range want {
		if msgs[i].Role != w.role || msgs[i].Text != w.text || msgs[i].ID != w.id {
			t.Fatalf("message %d = %+v", i, msgs[i])
		}
	}
	if msgs[3].Meta["status"] != "done" || msgs[3].Meta["tool_call_id"] != "c1" {
		t.Fatalf("tool meta = %v", msgs[3].Meta)
	}
}

func TestLoadEmptySessionLoadsNothing(t *testing.T) {
	msgs, err := (&Loop{Store: newFakeStore()}).Load(context.Background())
	if err != nil || len(msgs) != 0 {
		t.Fatalf("messages = %+v, err = %v", msgs, err)
	}
}

func TestSystemPromptCoversContract(t *testing.T) {
	for _, want := range []string{"search_", "schema_guide", "table:<Name>", "ticket-recipes", "tool fail"} {
		if !strings.Contains(SystemPrompt, want) {
			t.Fatalf("SystemPrompt is missing %q:\n%s", want, SystemPrompt)
		}
	}
}

func TestCombineRefusesDuplicateNames(t *testing.T) {
	a := &fakeTools{tools: []Tool{readOnlyTool()}}
	b := &fakeTools{tools: []Tool{readOnlyTool(), writeTool()}}
	if _, err := Combine(a, b); err == nil || !strings.Contains(err.Error(), "search_docs") {
		t.Fatalf("err = %v", err)
	}
	combined, err := Combine(a, &fakeTools{tools: []Tool{writeTool()}})
	if err != nil {
		t.Fatalf("Combine: %v", err)
	}
	if got := combined.Tools(context.Background()); len(got) != 2 {
		t.Fatalf("tools = %+v", got)
	}
	text, _, err := combined.Call(context.Background(), "mutate", json.RawMessage(`{}`))
	if err != nil || text != "ok" {
		t.Fatalf("call = %q, %v", text, err)
	}
	if _, _, err := combined.Call(context.Background(), "nope", json.RawMessage(`{}`)); err == nil {
		t.Fatal("unknown tool did not fail")
	}
}

// filedTurn runs one Respond whose first turn calls each of calls in order
// (answered by results, keyed by call id) and returns the sunk chunks.
func filedTurn(t *testing.T, calls []ToolCall, results map[string]string, errs map[string]bool, allow bool) *chunkSink {
	t.Helper()
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(n int, r *Row) {
		r.Status = "done"
		if n == 1 {
			r.ToolCalls = calls
		} else {
			r.Content = "done"
		}
	}
	tools := &fakeTools{tools: []Tool{readOnlyTool(), writeTool()}}
	byName := map[string]string{}
	for _, c := range calls {
		byName[c.Name] = c.ID
	}
	tools.handler = func(name string, _ json.RawMessage) (string, bool, error) {
		id := byName[name]
		return results[id], errs[id], nil
	}
	sink := &chunkSink{}
	if err := testLoop(store, model, tools, &fakeApprover{allow: allow}).Respond(context.Background(), inputs.ChatRequest{Text: "go"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	return sink
}

func TestRespondMutateCreateMarksItsToolRowOnEveryLaterChunk(t *testing.T) {
	sink := filedTurn(t,
		[]ToolCall{{ID: "c1", Name: "mutate", Arguments: `{}`}, {ID: "c2", Name: "search_docs", Arguments: `{}`}},
		map[string]string{"c1": `{"data":{"createTasks":{"id":"t1"}}}`, "c2": `{"hits":[]}`}, nil, true)
	sink.mu.Lock()
	chunks := append([]inputs.ChatChunk(nil), sink.chunks...)
	sink.mu.Unlock()
	after := 0
	executed := false
	for _, ch := range chunks {
		for _, m := range ch.Rows {
			if m.ID != "c1" {
				continue
			}
			if m.Meta["status"] == "done" {
				executed = true
			}
			if !executed {
				if _, ok := m.Meta["filed"]; ok {
					t.Errorf("running row already carries filed: %v", m.Meta)
				}
				continue
			}
			after++
			if m.Meta["filed"] != "t1" || m.Meta["status"] != "done" {
				t.Errorf("c1 meta after the call = %v, want filed=t1 status=done", m.Meta)
			}
		}
	}
	if after < 2 {
		t.Fatalf("c1 rode %d chunks after its call, want the call's chunk and the next call's", after)
	}
	if row, _ := sink.toolRow("c2"); row.Meta["filed"] != "" {
		t.Errorf("search_docs row carries filed: %v", row.Meta)
	}
}

func TestRespondMutateWithTwoCreatesAndAListFilesAllInOrder(t *testing.T) {
	sink := filedTurn(t,
		[]ToolCall{{ID: "c1", Name: "mutate", Arguments: `{}`}},
		map[string]string{"c1": `{"data":{"createTasks":[{"id":"t1"},{"id":"t2"}],"createBugs":{"id":"b1"}}}`}, nil, true)
	row, ok := sink.toolRow("c1")
	if !ok || row.Meta["filed"] != "t1,t2,b1" {
		t.Fatalf("tool row meta = %v, want filed=t1,t2,b1", row.Meta)
	}
}

func TestRespondFilesNothingForOtherResults(t *testing.T) {
	cases := []struct {
		name   string
		call   ToolCall
		result string
		isErr  bool
		allow  bool
		status string
	}{
		{"declined", ToolCall{ID: "c1", Name: "mutate"}, `{"data":{"createTasks":{"id":"t1"}}}`, false, false, "done"},
		{"error result", ToolCall{ID: "c1", Name: "mutate"}, `{"data":{"createTasks":{"id":"t1"}}}`, true, true, "error"},
		{"truncated", ToolCall{ID: "c1", Name: "mutate"}, "{\"data\": {\"createTasks\": {\"id\": \"t1\"\n[truncated 900 bytes]", false, true, "done"},
		{"update", ToolCall{ID: "c1", Name: "mutate"}, `{"data":{"updateTasks":{"id":"t1"}}}`, false, true, "done"},
		{"not mutate", ToolCall{ID: "c1", Name: "search_docs"}, `{"data":{"createTasks":{"id":"t1"}}}`, false, true, "done"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sink := filedTurn(t, []ToolCall{c.call},
				map[string]string{"c1": c.result}, map[string]bool{"c1": c.isErr}, c.allow)
			row, ok := sink.toolRow("c1")
			if !ok || row.Meta["status"] != c.status {
				t.Fatalf("tool row = %+v, want status %s", row, c.status)
			}
			if _, has := row.Meta["filed"]; has {
				t.Errorf("tool row meta = %v, want no filed key", row.Meta)
			}
		})
	}
}

func TestLoadMarksAStoredMutateRow(t *testing.T) {
	store := newFakeStore()
	store.put(Row{ID: "a1", SessionID: "s", Seq: 1, Role: "assistant", Status: "done",
		ToolCalls: []ToolCall{{ID: "c1", Name: "mutate"}, {ID: "c2", Name: "search_docs"}, {ID: "c3", Name: "mutate"}}})
	store.put(Row{ID: "t1", SessionID: "s", Seq: 2, Role: "tool", Status: "done", ToolCallID: "c1", Content: `{"data":{"createTasks":{"id":"tk-1"}}}`})
	store.put(Row{ID: "t2", SessionID: "s", Seq: 3, Role: "tool", Status: "done", ToolCallID: "c2", Content: `{"data":{"createTasks":{"id":"tk-2"}}}`})
	store.put(Row{ID: "t3", SessionID: "s", Seq: 4, Role: "tool", Status: "done", ToolCallID: "c3", Content: `{"data":{"updateTasks":{"id":"tk-3"}}}`})
	msgs, err := (&Loop{Store: store, SessionID: "s"}).Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got := map[string]map[string]string{}
	for _, m := range msgs {
		if m.Role == inputs.ChatRoleTool {
			got[m.ID] = m.Meta
		}
	}
	if got["t1"]["filed"] != "tk-1" || got["t1"]["status"] != "done" {
		t.Errorf("stored mutate row meta = %v, want filed=tk-1", got["t1"])
	}
	for _, id := range []string{"t2", "t3"} {
		if _, has := got[id]["filed"]; has {
			t.Errorf("%s meta = %v, want no filed key", id, got[id])
		}
	}
}

// twoToolTurns scripts every message as three turns: two that each
// call search_docs, then a plain answer.
func twoToolTurns(n int, r *Row) {
	r.Status = "done"
	if (n-1)%3 < 2 {
		r.ToolCalls = []ToolCall{{ID: fmt.Sprintf("call-%d", n), Name: "search_docs", Arguments: `{}`}}
	} else {
		r.Content = "final"
	}
}

// With Tier set, every turn of a message carries the tier and none
// carries a model, even when the request context names one.
func TestRespondTierSendsNoModel(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = twoToolTurns
	loop := testLoop(store, model, &fakeTools{tools: []Tool{readOnlyTool()}}, &fakeApprover{})
	loop.Tier = "strong"

	req := inputs.ChatRequest{Text: "plan it", Context: inputs.ChatContext{Values: map[string]string{"model": "small-1"}}}
	if err := loop.Respond(context.Background(), req, (&chunkSink{}).fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if len(model.tiers) != 3 {
		t.Fatalf("turns = %d, want 3", len(model.tiers))
	}
	for i := range model.tiers {
		if model.tiers[i] != "strong" || model.models[i] != "" {
			t.Fatalf("turn %d: tier %q model %q, want tier strong and no model", i+1, model.tiers[i], model.models[i])
		}
	}
}

// With Tier empty, the model comes from the request context as before
// and no tier is sent.
func TestRespondNoTierSendsContextModel(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = twoToolTurns
	loop := testLoop(store, model, &fakeTools{tools: []Tool{readOnlyTool()}}, &fakeApprover{})

	req := inputs.ChatRequest{Text: "hi", Context: inputs.ChatContext{Values: map[string]string{"model": "small-1"}}}
	if err := loop.Respond(context.Background(), req, (&chunkSink{}).fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	for i := range model.models {
		if model.models[i] != "small-1" || model.tiers[i] != "" {
			t.Fatalf("turn %d: model %q tier %q, want small-1 and no tier", i+1, model.models[i], model.tiers[i])
		}
	}
}

// rotatingTools lists its tools in a different order on every call, as
// a source with no stable order might.
type rotatingTools struct {
	fakeTools
	calls int
}

func (r *rotatingTools) Tools(context.Context) []Tool {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(r.tools)
	out := make([]Tool, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, r.tools[(i+r.calls)%n])
	}
	r.calls++
	return out
}

// The tool definitions reach the model sorted by name and identical on
// every turn of a message, whatever order the source lists them in.
func TestRespondToolListSortedAndStable(t *testing.T) {
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = twoToolTurns
	src := &rotatingTools{fakeTools: fakeTools{tools: []Tool{
		{Name: "zeta", ReadOnly: true},
		readOnlyTool(),
		{Name: "alpha", ReadOnly: true},
		{Name: "mid", ReadOnly: true},
	}}}
	src.calls = 1 // start unsorted
	loop := &Loop{Store: store, Model: model, Tools: src, Approver: &fakeApprover{}}

	for _, text := range []string{"first", "second"} {
		before := len(model.tools)
		if err := loop.Respond(context.Background(), inputs.ChatRequest{Text: text}, (&chunkSink{}).fn); err != nil {
			t.Fatalf("Respond: %v", err)
		}
		turns := model.tools[before:]
		if len(turns) != 3 {
			t.Fatalf("turns = %d, want 3", len(turns))
		}
		first, _ := json.Marshal(turns[0])
		var names []string
		for _, d := range turns[0] {
			names = append(names, d.Name)
		}
		if strings.Join(names, ",") != "alpha,mid,search_docs,zeta" {
			t.Fatalf("tool order = %v, want sorted by name", names)
		}
		for i, defs := range turns[1:] {
			got, _ := json.Marshal(defs)
			if string(got) != string(first) {
				t.Fatalf("turn %d tools differ from turn 1:\n%s\n%s", i+2, got, first)
			}
		}
	}
}

// outcomeRun drives one turn that requests calls, then answers.
func outcomeRun(t *testing.T, tl []Tool, calls []ToolCall, handler func(string, json.RawMessage) (string, bool, error), allow bool) []Outcome {
	t.Helper()
	store := newFakeStore()
	model := newFakeModel(store)
	model.onStart = func(n int, r *Row) {
		r.Status = "done"
		if n == 1 {
			r.ToolCalls = calls
		} else {
			r.Content = "done"
		}
	}
	tools := &fakeTools{tools: tl, handler: handler}
	sink := &chunkSink{}
	if err := testLoop(store, model, tools, &fakeApprover{allow: allow}).Respond(context.Background(), inputs.ChatRequest{Text: "go"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	return store.outcomes
}

// A read-only tool runs without asking only when its reported owner is
// one of the trusted plugins (omni, mci or search); writes, other
// owners and an absent owner all consult the approver, and a decline is
// reported as declined.
func TestRespondApprovalByOwner(t *testing.T) {
	cases := []struct {
		name        string
		tool        Tool
		allow       bool
		wantAsk     bool
		wantRun     bool
		wantOutcome Outcome
	}{
		{"read-only owned by omni", Tool{Name: "schema_get", ReadOnly: true, Owner: "omni"}, false, false, true, OutcomeOK},
		{"read-only owned by mci", Tool{Name: "mci_read", ReadOnly: true, Owner: "mci"}, false, false, true, OutcomeOK},
		{"read-only owned by search", Tool{Name: "search_docs", ReadOnly: true, Owner: "search"}, false, false, true, OutcomeOK},
		{"read-only named mci_read owned by other asks", Tool{Name: "mci_read", ReadOnly: true, Owner: "other"}, true, true, true, OutcomeOK},
		{"read-only owned by other declined", Tool{Name: "mci_read", ReadOnly: true, Owner: "other"}, false, true, false, OutcomeDeclined},
		{"read-only with no owner asks", Tool{Name: "search_docs", ReadOnly: true}, true, true, true, OutcomeOK},
		{"write owned by omni always asks", Tool{Name: "mutate", Owner: "omni"}, true, true, true, OutcomeOK},
		{"write owned by search always asks", Tool{Name: "search_docs", Owner: "search"}, true, true, true, OutcomeOK},
		{"write declined", Tool{Name: "mutate"}, false, true, false, OutcomeDeclined},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			store := newFakeStore()
			model := newFakeModel(store)
			model.onStart = func(n int, r *Row) {
				r.Status = "done"
				if n == 1 {
					r.ToolCalls = []ToolCall{{ID: "c1", Name: c.tool.Name, Arguments: `{}`}}
				} else {
					r.Content = "done"
				}
			}
			tools := &fakeTools{tools: []Tool{c.tool}}
			approver := &fakeApprover{allow: c.allow}
			sink := &chunkSink{}
			if err := testLoop(store, model, tools, approver).Respond(context.Background(), inputs.ChatRequest{Text: "go"}, sink.fn); err != nil {
				t.Fatalf("Respond: %v", err)
			}
			gotAsk := len(approver.requests) > 0
			if gotAsk != c.wantAsk {
				t.Fatalf("approver requests = %v, wantAsk %v", approver.requests, c.wantAsk)
			}
			if gotAsk && (len(approver.requests) != 1 || approver.requests[0] != c.tool.Name) {
				t.Fatalf("approver requests = %v, want [%s]", approver.requests, c.tool.Name)
			}
			gotRun := len(tools.calls) > 0
			if gotRun != c.wantRun {
				t.Fatalf("tool calls = %v, wantRun %v", tools.calls, c.wantRun)
			}
			if len(store.outcomes) != 1 || store.outcomes[0] != c.wantOutcome {
				t.Fatalf("outcomes = %v, want [%s]", store.outcomes, c.wantOutcome)
			}
			results := model.requests[len(model.requests)-1].ToolResults
			if len(results) != 1 {
				t.Fatalf("tool results sent = %d", len(results))
			}
			if c.wantOutcome == OutcomeDeclined && !strings.Contains(results[0].Text, "declined") {
				t.Fatalf("declined result text = %q, want it to say declined", results[0].Text)
			}
		})
	}
}

func TestRespondRecordsToolOutcomes(t *testing.T) {
	failing := func(string, json.RawMessage) (string, bool, error) { return "kaput", true, nil }
	cases := []struct {
		name    string
		tools   []Tool
		call    ToolCall
		handler func(string, json.RawMessage) (string, bool, error)
		allow   bool
		want    Outcome
	}{
		{"read-only success", []Tool{readOnlyTool()}, ToolCall{ID: "c1", Name: "search_docs", Arguments: `{}`}, nil, false, OutcomeOK},
		{"source reports error", []Tool{readOnlyTool()}, ToolCall{ID: "c1", Name: "search_docs", Arguments: `{}`}, failing, false, OutcomeError},
		{"source returns error", []Tool{readOnlyTool()}, ToolCall{ID: "c1", Name: "search_docs", Arguments: `{}`}, func(string, json.RawMessage) (string, bool, error) { return "", false, fmt.Errorf("boom") }, false, OutcomeError},
		{"unknown tool", []Tool{readOnlyTool()}, ToolCall{ID: "c1", Name: "nope", Arguments: `{}`}, nil, false, OutcomeError},
		{"invalid arguments", []Tool{readOnlyTool()}, ToolCall{ID: "c1", Name: "search_docs", Arguments: `{bad`}, nil, false, OutcomeError},
		{"write declined", []Tool{writeTool()}, ToolCall{ID: "c1", Name: "mutate", Arguments: `{}`}, nil, false, OutcomeDeclined},
		{"write approved", []Tool{writeTool()}, ToolCall{ID: "c1", Name: "mutate", Arguments: `{}`}, nil, true, OutcomeOK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := outcomeRun(t, c.tools, []ToolCall{c.call}, c.handler, c.allow)
			if len(got) != 1 || got[0] != c.want {
				t.Fatalf("outcomes = %v, want [%s]", got, c.want)
			}
		})
	}
}

func TestRespondTwoCallsRecordTheirOwnOutcomes(t *testing.T) {
	calls := []ToolCall{
		{ID: "c1", Name: "search_docs", Arguments: `{}`},
		{ID: "c2", Name: "mutate", Arguments: `{}`},
	}
	got := outcomeRun(t, []Tool{readOnlyTool(), writeTool()}, calls, nil, false)
	if len(got) != 2 || got[0] != OutcomeOK || got[1] != OutcomeDeclined {
		t.Fatalf("outcomes = %v, want [ok declined]", got)
	}
}

// fakeUploader records uploads and answers with a canned file id.
type fakeUploader struct {
	mu     sync.Mutex
	calls  int
	names  []string
	mimes  []string
	sizes  []int
	fileID string
}

func (f *fakeUploader) Upload(_ context.Context, name, mime string, data []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.names = append(f.names, name)
	f.mimes = append(f.mimes, mime)
	f.sizes = append(f.sizes, len(data))
	return f.fileID, nil
}

// plainTurnLoop runs Respond's turns to one clean answer.
func plainTurnLoop(store *fakeStore) (*Loop, *chunkSink) {
	model := newFakeModel(store)
	model.onStart = func(_ int, r *Row) {
		r.Status = "done"
		r.Content = "hello"
	}
	return testLoop(store, model, &fakeTools{}, &fakeApprover{}), &chunkSink{}
}

func TestRespondUploadsImagesAndRecordsThem(t *testing.T) {
	store := newFakeStore()
	loop, sink := plainTurnLoop(store)
	up := &fakeUploader{fileID: "file-7"}
	loop.Uploader = up
	data := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d}
	req := inputs.ChatRequest{Text: "look", Attachments: []inputs.ChatAttachment{
		{Name: "pic.png", MIME: "image/png", Data: data},
	}}
	if err := loop.Respond(context.Background(), req, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if up.calls != 1 || up.names[0] != "pic.png" || up.mimes[0] != "image/png" || up.sizes[0] != len(data) {
		t.Fatalf("uploads = %d %v %v %v", up.calls, up.names, up.mimes, up.sizes)
	}
	rows, _ := store.List(context.Background(), "sess-1")
	if len(rows) != 2 || rows[0].Role != "user" {
		t.Fatalf("stored rows = %+v", rows)
	}
	if rows[0].Content != "look" {
		t.Fatalf("user text = %q, want unchanged", rows[0].Content)
	}
	want := []Attachment{{FileID: "file-7", Name: "pic.png", MIME: "image/png"}}
	if len(rows[0].Attachments) != 1 || rows[0].Attachments[0] != want[0] {
		t.Fatalf("attachments = %+v, want %+v", rows[0].Attachments, want)
	}
}

func TestRespondInlinesTextFiles(t *testing.T) {
	store := newFakeStore()
	loop, sink := plainTurnLoop(store)
	content := "here is ``` fenced"
	req := inputs.ChatRequest{Text: "read", Attachments: []inputs.ChatAttachment{
		{Name: "notes.txt", MIME: "text/plain", Data: []byte(content)},
	}}
	if err := loop.Respond(context.Background(), req, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	rows, _ := store.List(context.Background(), "sess-1")
	if len(rows) != 2 || rows[0].Role != "user" {
		t.Fatalf("stored rows = %+v", rows)
	}
	want := "read\n\nFile notes.txt:\n````\n" + content + "\n````"
	if rows[0].Content != want {
		t.Fatalf("user text = %q, want %q", rows[0].Content, want)
	}
	if len(rows[0].Attachments) != 0 {
		t.Fatalf("attachments = %+v, want none", rows[0].Attachments)
	}
}

func TestRespondRefusesBinaryFile(t *testing.T) {
	store := newFakeStore()
	loop, sink := plainTurnLoop(store)
	req := inputs.ChatRequest{Text: "run", Attachments: []inputs.ChatAttachment{
		{Name: "blob.bin", MIME: "application/octet-stream", Data: []byte{0xff, 0xfe, 0x00, 'x'}},
	}}
	err := loop.Respond(context.Background(), req, sink.fn)
	if err == nil || !strings.Contains(err.Error(), "not an image or a text file") {
		t.Fatalf("err = %v, want the not-a-text-file refusal", err)
	}
	if loop.SessionID != "" || len(store.titles) != 0 {
		t.Fatalf("session was created: %q %q", loop.SessionID, store.titles)
	}
	rows, _ := store.List(context.Background(), "sess-1")
	if len(rows) != 0 {
		t.Fatalf("stored rows = %+v, want none", rows)
	}
}

func TestRespondRefusesImageWithoutUploader(t *testing.T) {
	store := newFakeStore()
	loop, sink := plainTurnLoop(store)
	req := inputs.ChatRequest{Text: "look", Attachments: []inputs.ChatAttachment{
		{Name: "pic.png", MIME: "image/png", Data: []byte{0x89, 0x50}},
	}}
	err := loop.Respond(context.Background(), req, sink.fn)
	if err == nil || !strings.Contains(err.Error(), "this chat cannot send images") {
		t.Fatalf("err = %v, want the no-images refusal", err)
	}
	if loop.SessionID != "" || len(store.titles) != 0 {
		t.Fatalf("session was created: %q %q", loop.SessionID, store.titles)
	}
	rows, _ := store.List(context.Background(), "sess-1")
	if len(rows) != 0 {
		t.Fatalf("stored rows = %+v, want none", rows)
	}
}

func TestLoadShowsAttachmentNames(t *testing.T) {
	store := newFakeStore()
	store.put(Row{ID: "id-1", SessionID: "sess-9", Seq: 1, Role: "user", Status: "done", Content: "hi",
		Attachments: []Attachment{
			{FileID: "f1", Name: "a.png", MIME: "image/png"},
			{FileID: "f2", Name: "b.txt", MIME: "text/plain"},
		}})
	loop := &Loop{Store: store, SessionID: "sess-9"}
	msgs, err := loop.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("messages = %+v", msgs)
	}
	if want := "hi\nAttached: a.png, b.txt"; msgs[0].Text != want {
		t.Fatalf("text = %q, want %q", msgs[0].Text, want)
	}
}
