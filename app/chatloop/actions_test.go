package chatloop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

func inlineDispatch(fn func()) { fn() }

func actionTestRegistry(t *testing.T) (*action.Registry, *[]action.Args) {
	t.Helper()
	reg := action.New()
	var got []action.Args
	handle := func(id string, run func(action.Args) (action.Result, error)) {
		t.Helper()
		if _, err := reg.Handle(nil, id, action.Handler{Run: func(_ context.Context, args action.Args) (action.Result, error) {
			return run(args)
		}}); err != nil {
			t.Fatalf("Handle %q: %v", id, err)
		}
	}
	if err := reg.Declare(action.Action{
		ID:    "note.add",
		Label: "Add note",
		Doc:   "Adds a note to the project.",
		Params: []action.Param{
			{Name: "title", Type: catalog.FieldString, Required: true, Doc: "The note title."},
			{Name: "priority", Type: catalog.FieldInt},
			{Name: "notify", Type: catalog.FieldBool},
			{Name: "score", Type: catalog.FieldFloat},
			{Name: "mode", Type: catalog.FieldEnum, Options: func() []catalog.FieldOption {
				return []catalog.FieldOption{{Value: "s", Label: "Small"}, {Value: "l", Label: "Large"}}
			}},
		},
	}); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	handle("note.add", func(args action.Args) (action.Result, error) {
		got = append(got, args)
		return action.Result{Message: "saved"}, nil
	})
	// Declared but never bound: the source must omit it.
	if err := reg.Declare(action.Action{ID: "hidden.thing", Label: "Hidden"}); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	// Bound but disabled: the source must omit it too.
	if err := reg.Declare(action.Action{ID: "off.switch", Label: "Off"}); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	if _, err := reg.Handle(nil, "off.switch", action.Handler{
		Run:     func(context.Context, action.Args) (action.Result, error) { return action.Result{}, nil },
		Enabled: func() bool { return false },
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	return reg, &got
}

// The source lists an available action with the expected schema and
// omits declared-but-unavailable ones.
func TestActionSourceListsAvailableWithSchema(t *testing.T) {
	reg, _ := actionTestRegistry(t)
	src := NewActionSource(reg, nil, inlineDispatch)
	tools := src.Tools(context.Background())
	if len(tools) != 1 {
		names := make([]string, 0, len(tools))
		for _, tl := range tools {
			names = append(names, tl.Name)
		}
		t.Fatalf("tools = %q, want exactly [note_add]", names)
	}
	tool := tools[0]
	if tool.Name != "note_add" {
		t.Fatalf("name = %q, want note_add (dots become underscores)", tool.Name)
	}
	if tool.ReadOnly {
		t.Fatal("action tool must report ReadOnly false, so each call asks first")
	}
	if !strings.Contains(tool.Description, "Add note") || !strings.Contains(tool.Description, "Adds a note") {
		t.Fatalf("description = %q, want the label then the doc line", tool.Description)
	}
	var schema struct {
		Type       string `json:"type"`
		Properties map[string]struct {
			Type        string   `json:"type"`
			Description string   `json:"description"`
			Enum        []string `json:"enum"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Fatalf("schema: %v", err)
	}
	for name, want := range map[string]string{
		"title": "string", "priority": "integer", "notify": "boolean", "score": "number", "mode": "string",
	} {
		prop, ok := schema.Properties[name]
		if !ok {
			t.Fatalf("schema properties = %v, missing %q", schema.Properties, name)
		}
		if prop.Type != want {
			t.Fatalf("property %q type = %q, want %q", name, prop.Type, want)
		}
	}
	if got := schema.Properties["mode"].Enum; len(got) != 2 || got[0] != "Small" || got[1] != "Large" {
		t.Fatalf("mode enum = %v, want the option labels", schema.Properties["mode"].Enum)
	}
	if len(schema.Required) != 1 || schema.Required[0] != "title" {
		t.Fatalf("required = %v, want [title]", schema.Required)
	}
}

// A call runs on the UI goroutine with parsed arguments and returns the
// result message; an empty message reads as "done".
func TestActionSourceCallRunsThroughUIWithParsedArgs(t *testing.T) {
	reg, got := actionTestRegistry(t)
	// The fake UI goroutine drains a queue; dispatch enqueues and waits.
	// The handler records its call, so a call landing inside a drained
	// closure proves the action ran there, not on the caller.
	queue := make(chan func())
	t.Cleanup(func() { close(queue) })
	var uiRuns, ranInside int
	go func() {
		for fn := range queue {
			fn()
		}
	}()
	dispatch := func(fn func()) {
		done := make(chan struct{})
		queue <- func() {
			before := len(*got)
			fn()
			uiRuns++
			ranInside += len(*got) - before
			close(done)
		}
		<-done
	}
	src := NewActionSource(reg, nil, dispatch)
	text, isErr, err := src.Call(context.Background(), "note_add",
		json.RawMessage(`{"title":"hi","priority":3,"notify":true,"score":1.5,"mode":"Large"}`))
	if err != nil || isErr {
		t.Fatalf("call = %q, %v, %v", text, isErr, err)
	}
	if text != "saved" {
		t.Fatalf("text = %q, want the result message", text)
	}
	if uiRuns != 1 || ranInside != 1 {
		t.Fatalf("ui runs = %d, handler calls inside = %d; want the action run through the UI queue", uiRuns, ranInside)
	}
	if len(*got) != 1 {
		t.Fatalf("handler calls = %d", len(*got))
	}
	args := (*got)[0]
	if s, _ := args.String("title"); s != "hi" {
		t.Fatalf("title = %q", s)
	}
	if n, _ := args.Int("priority"); n != 3 {
		t.Fatalf("priority = %d", n)
	}
	if b, _ := args.Bool("notify"); !b {
		t.Fatal("notify = false")
	}
	if f, _ := args.Float("score"); f != 1.5 {
		t.Fatalf("score = %v", f)
	}
	if v, _ := args.Value("mode"); v != "l" {
		t.Fatalf("mode = %v, want the resolved option value", v)
	}

	reg2 := action.New()
	if err := reg2.Declare(action.Action{ID: "quiet.ping", Label: "Ping"}); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	if _, err := reg2.Handle(nil, "quiet.ping", action.Handler{
		Run: func(context.Context, action.Args) (action.Result, error) { return action.Result{}, nil },
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	text, isErr, err = NewActionSource(reg2, nil, inlineDispatch).Call(context.Background(), "quiet_ping", json.RawMessage(`{}`))
	if err != nil || isErr || text != "done" {
		t.Fatalf("empty message call = %q, %v, %v; want done", text, isErr, err)
	}
}

// A wrong argument type, a missing required value and an action error
// are error tool results naming the failure — never Go errors.
func TestActionSourceCallBadArgsAreErrorResults(t *testing.T) {
	reg, _ := actionTestRegistry(t)
	src := NewActionSource(reg, nil, inlineDispatch)
	for _, tc := range []struct {
		name string
		args string
		want string
	}{
		{"wrong type", `{"title":"hi","priority":"high"}`, "priority"},
		{"missing required", `{"priority":1}`, "title"},
		{"not JSON", `{bad`, "invalid arguments"},
	} {
		text, isErr, err := src.Call(context.Background(), "note_add", json.RawMessage(tc.args))
		if err != nil {
			t.Fatalf("%s: err = %v, want an error tool result", tc.name, err)
		}
		if !isErr {
			t.Fatalf("%s: isErr = false, want an error result", tc.name)
		}
		if !strings.Contains(text, tc.want) {
			t.Fatalf("%s: text = %q, want it to name %q", tc.name, text, tc.want)
		}
	}

	reg2 := action.New()
	if err := reg2.Declare(action.Action{ID: "broke.fix", Label: "Fix"}); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	if _, err := reg2.Handle(nil, "broke.fix", action.Handler{
		Run: func(context.Context, action.Args) (action.Result, error) {
			return action.Result{}, errors.New("boom")
		},
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	text, isErr, err := NewActionSource(reg2, nil, inlineDispatch).Call(context.Background(), "broke_fix", json.RawMessage(`{}`))
	if err != nil || !isErr || !strings.Contains(text, "boom") {
		t.Fatalf("action error call = %q, %v, %v", text, isErr, err)
	}
}

// On a name clash the first source keeps the tool: the omni tool wins
// over the action, which is left out of the list — logged once.
func TestCombineFirstWinsKeepsOmniTool(t *testing.T) {
	omni := &fakeTools{tools: []Tool{{Name: "mutate", Description: "omni write", InputSchema: json.RawMessage(`{"type":"object"}`)}}}
	omni.handler = func(string, json.RawMessage) (string, bool, error) { return "omni wrote", false, nil }

	reg := action.New()
	if err := reg.Declare(action.Action{ID: "mutate", Label: "Local mutate"}); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	ran := false
	if _, err := reg.Handle(nil, "mutate", action.Handler{
		Run: func(context.Context, action.Args) (action.Result, error) {
			ran = true
			return action.Result{Message: "action wrote"}, nil
		},
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	combined := CombineFirstWins(omni, NewActionSource(reg, nil, inlineDispatch))

	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	tools := combined.Tools(context.Background())
	if len(tools) != 1 || tools[0].Name != "mutate" || tools[0].Description != "omni write" {
		t.Fatalf("tools = %+v, want the single omni tool", tools)
	}
	// A second listing must not pile up: the clash logs once.
	_ = combined.Tools(context.Background())
	if got := strings.Count(buf.String(), "mutate"); got != 1 {
		t.Fatalf("log = %q, want one shadowing line", buf.String())
	}

	text, isErr, err := combined.Call(context.Background(), "mutate", json.RawMessage(`{}`))
	if err != nil || isErr || text != "omni wrote" {
		t.Fatalf("call = %q, %v, %v; want the omni result", text, isErr, err)
	}
	if ran {
		t.Fatal("action ran on a clashed name — the omni tool must win")
	}
}

// Every action tool reports ReadOnly false, so the loop asks the person
// before running one.
func TestActionSourceCallReachesApprover(t *testing.T) {
	reg, _ := actionTestRegistry(t)
	newLoop := func(allow bool) (*Loop, *fakeStore, *fakeModel, *fakeApprover, *chunkSink) {
		store := newFakeStore()
		model := newFakeModel(store)
		model.onStart = func(n int, r *Row) {
			r.Status = "done"
			if n == 1 {
				r.ToolCalls = []ToolCall{{ID: "c1", Name: "note_add", Arguments: `{"title":"hi"}`}}
			} else {
				r.Content = "done"
			}
		}
		approver := &fakeApprover{allow: allow}
		return &Loop{Store: store, Model: model, Tools: NewActionSource(reg, nil, inlineDispatch), Approver: approver},
			store, model, approver, &chunkSink{}
	}

	loop, store, _, approver, sink := newLoop(true)
	if err := loop.Respond(context.Background(), inputs.ChatRequest{Text: "write it"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if len(approver.requests) != 1 || approver.requests[0] != "note_add" {
		t.Fatalf("approvals = %v, want the action tool asked once", approver.requests)
	}

	loop, store, _, approver, sink = newLoop(false)
	if err := loop.Respond(context.Background(), inputs.ChatRequest{Text: "write it"}, sink.fn); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if len(approver.requests) != 1 {
		t.Fatalf("approvals = %v, want the decline asked once", approver.requests)
	}
	rows, _ := store.List(context.Background(), "sess-1")
	found := false
	for _, r := range rows {
		if r.Role == "tool" && strings.Contains(r.Content, "declined") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no declined tool row in %+v", rows)
	}
}
