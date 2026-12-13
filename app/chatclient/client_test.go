package chatclient

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// fakeCall answers each handler from canned JSON and records the bodies.
type fakeCall struct {
	handler string
	body    map[string]any
	reply   string
	err     error
}

func (f *fakeCall) PluginCall(_ context.Context, handler string, body any) (json.RawMessage, error) {
	f.handler = handler
	raw, _ := json.Marshal(body)
	_ = json.Unmarshal(raw, &f.body)
	if f.err != nil {
		return nil, f.err
	}
	return json.RawMessage(f.reply), nil
}

func TestOpenSendsTitleExecutorModel(t *testing.T) {
	f := &fakeCall{reply: `{"ticketId":"t-1"}`}
	c := New(f)
	id, err := c.Open(context.Background(), "tab", "agentloop", "m")
	if err != nil {
		t.Fatal(err)
	}
	if id != "t-1" {
		t.Errorf("id = %q", id)
	}
	if f.handler != "mci.chat.open" {
		t.Errorf("handler = %q", f.handler)
	}
	if f.body["title"] != "tab" || f.body["executor"] != "agentloop" || f.body["model"] != "m" {
		t.Errorf("body = %v", f.body)
	}
}

func TestSendCarriesTextAndRouting(t *testing.T) {
	f := &fakeCall{reply: `{"turn":3}`}
	c := New(f)
	turn, err := c.Send(context.Background(), "t-1", "hi", []string{"a.png"}, "general", "build")
	if err != nil {
		t.Fatal(err)
	}
	if turn != 3 {
		t.Errorf("turn = %d", turn)
	}
	if f.handler != "mci.chat.send" {
		t.Errorf("handler = %q", f.handler)
	}
	if f.body["ticketId"] != "t-1" || f.body["text"] != "hi" {
		t.Errorf("body = %v", f.body)
	}
	if f.body["scope"] != "general" || f.body["skill"] != "build" {
		t.Errorf("routing = %v", f.body)
	}
}

func TestStopApproveConfigureCompact(t *testing.T) {
	f := &fakeCall{reply: `{}`}
	c := New(f)
	if err := c.Stop(context.Background(), "t-1"); err != nil {
		t.Fatal(err)
	}
	if f.handler != "mci.chat.stop" || f.body["ticketId"] != "t-1" {
		t.Errorf("stop = %s %v", f.handler, f.body)
	}
	if err := c.Approve(context.Background(), "t-1", "p-1", true, false); err != nil {
		t.Fatal(err)
	}
	if f.handler != "mci.chat.approve" || f.body["proposalId"] != "p-1" || f.body["allow"] != true {
		t.Errorf("approve = %s %v", f.handler, f.body)
	}
	if err := c.Configure(context.Background(), "t-1", "agentloop", "m"); err != nil {
		t.Fatal(err)
	}
	if f.handler != "mci.chat.configure" || f.body["model"] != "m" {
		t.Errorf("configure = %s %v", f.handler, f.body)
	}
	if err := c.Compact(context.Background(), "t-1"); err != nil {
		t.Fatal(err)
	}
	if f.handler != "mci.chat.compact" || f.body["ticketId"] != "t-1" {
		t.Errorf("compact = %s %v", f.handler, f.body)
	}
}

func TestFileReturnsTaskID(t *testing.T) {
	f := &fakeCall{reply: `{"taskId":"task-9"}`}
	c := New(f)
	id, err := c.File(context.Background(), "t-1", "", "general", "build")
	if err != nil {
		t.Fatal(err)
	}
	if id != "task-9" {
		t.Errorf("id = %q", id)
	}
	if f.handler != "mci.chat.file" {
		t.Errorf("handler = %q", f.handler)
	}
	if f.body["ticketId"] != "t-1" || f.body["scope"] != "general" || f.body["skill"] != "build" {
		t.Errorf("body = %v", f.body)
	}
}

func TestModelsListRoute(t *testing.T) {
	f := &fakeCall{reply: `{"models":[{"executor":"agentloop","model":"m","label":"local m"}]}`}
	c := New(f)
	models, err := c.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].Executor != "agentloop" {
		t.Errorf("models = %+v", models)
	}

	f.reply = `{"sessions":[{"ticketId":"t-1","title":"a","state":"idle"}]}`
	sessions, err := c.List(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].TicketID != "t-1" || sessions[0].State != "idle" {
		t.Errorf("sessions = %+v", sessions)
	}
	if f.handler != "mci.chat.list" {
		t.Errorf("handler = %q", f.handler)
	}

	f.reply = `{"kind":"command","name":"help","usage":"/help"}`
	d, err := c.Route(context.Background(), "/help", "t-1")
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != "command" || d.Name != "help" {
		t.Errorf("decision = %+v", d)
	}
	if f.handler != "mci.chat.route" {
		t.Errorf("handler = %q", f.handler)
	}

	f.reply = `{"commands":[{"name":"help","usage":"/help"},{"name":"search","usage":"/search <query>"}]}`
	cmds, err := c.Commands(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 2 || cmds[0].Name != "help" || cmds[1].Usage != "/search <query>" {
		t.Errorf("commands = %+v", cmds)
	}
	if f.handler != "mci.chat.commands" {
		t.Errorf("handler = %q", f.handler)
	}
}

// Errors carry the plugin's coded refusal message verbatim: the caller
// shows it, never retries it as an outage.
func TestErrorsCarryRefusalVerbatim(t *testing.T) {
	msg := "mci.chat.send: ticketId and text are required"
	f := &fakeCall{err: errors.New(msg)}
	c := New(f)
	if _, err := c.Send(context.Background(), "", "", nil, "", ""); err == nil || !strings.Contains(err.Error(), msg) {
		t.Errorf("send err = %v, want refusal %q", err, msg)
	}
	if err := c.Stop(context.Background(), ""); err == nil || !strings.Contains(err.Error(), msg) {
		t.Errorf("stop err = %v, want refusal %q", err, msg)
	}
}

// TestAskFormCallsHandler pins the handler name and the four body keys the
// question engine takes, and that the reply's ladder fields land on the
// FormAnswer.
func TestAskFormCallsHandler(t *testing.T) {
	f := &fakeCall{reply: `{"form":{"kind":"edits","say":"done"},"model":"m-7","rung":2,"attempts":1,"escalated":true}`}
	c := New(f)
	ans, err := c.AskForm(context.Background(), "voice.command", "sys text", "prompt text",
		map[string]any{"type": "object", "required": []string{"kind"}})
	if err != nil {
		t.Fatal(err)
	}
	if f.handler != "mci.ask.form" {
		t.Errorf("handler = %q, want mci.ask.form", f.handler)
	}
	for _, key := range []string{"tool", "system", "prompt", "schema"} {
		if _, ok := f.body[key]; !ok {
			t.Errorf("body missing %q: %v", key, f.body)
		}
	}
	if f.body["tool"] != "voice.command" || f.body["system"] != "sys text" || f.body["prompt"] != "prompt text" {
		t.Errorf("body = %v", f.body)
	}
	if ans.Model != "m-7" || ans.Rung != 2 || ans.Attempts != 1 || !ans.Escalated {
		t.Errorf("answer = %+v", ans)
	}
	var form map[string]any
	if err := json.Unmarshal(ans.Form, &form); err != nil {
		t.Fatalf("form is not an object: %v (%s)", err, ans.Form)
	}
	if form["kind"] != "edits" {
		t.Errorf("form = %v", form)
	}
}

// TestNoteCallsHandler pins the handler name, the ticket id and the rows
// wire shape (lowercase role and text), and the turn number back.
func TestNoteCallsHandler(t *testing.T) {
	f := &fakeCall{reply: `{"turn":4}`}
	c := New(f)
	turn, err := c.Note(context.Background(), "t-1", []NoteRow{
		{Role: "user", Text: "put a button here"},
		{Role: "assistant", Text: "Added a button."},
	})
	if err != nil {
		t.Fatal(err)
	}
	if turn != 4 {
		t.Errorf("turn = %d, want 4", turn)
	}
	if f.handler != "mci.chat.note" {
		t.Errorf("handler = %q, want mci.chat.note", f.handler)
	}
	if f.body["ticketId"] != "t-1" {
		t.Errorf("body = %v", f.body)
	}
	rows, _ := f.body["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("rows = %v, want 2", f.body["rows"])
	}
	first, _ := rows[0].(map[string]any)
	if first["role"] != "user" || first["text"] != "put a button here" {
		t.Errorf("row 0 = %v", first)
	}
	second, _ := rows[1].(map[string]any)
	if second["role"] != "assistant" || second["text"] != "Added a button." {
		t.Errorf("row 1 = %v", second)
	}
}
