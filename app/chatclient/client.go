// Package chatclient is the typed garnish client for the mci chat session
// handlers (Plan 5) plus mci.chat.route (Plan 7), mci.ask.form and
// mci.chat.note (Plan 1001.7): Open, Send, Stop, Approve, Configure,
// Compact, Models, List, Route, AskForm, Note. It runs over the shared gql
// plugin transport — the same origin and bearer as the GraphQL client — so
// nothing hand-rolls plugin HTTP.
//
// Sessions are the typed `chats` kind rows (Task/Dev/Chat moved off ticket
// templates): List reads chats, Open files a chat, and every other call
// addresses a chat ticket id.
//
// Errors from the plugin (coded refusals such as no_such_session) are
// returned with the plugin's message verbatim: the caller shows them, never
// retries them as outages.
package chatclient

import (
	"context"
	"encoding/json"
)

// Caller is the reverse-RPC surface this client needs;
// *gql.Client satisfies it, tests substitute a fake.
type Caller interface {
	PluginCall(ctx context.Context, handler string, body any) (json.RawMessage, error)
}

// Client is a typed wrapper over one Caller.
type Client struct {
	call Caller
}

// New builds a Client over call.
func New(call Caller) *Client { return &Client{call: call} }

// Session is one row of List: the ticket id, its title, and its workflow
// state name (e.g. "idle", "running", "archived").
type Session struct {
	TicketID string `json:"ticketId"`
	Title    string `json:"title"`
	State    string `json:"state"`
	Updated  string `json:"updated,omitempty"`
}

// ModelOption is one runnable (executor, model) pair.
type ModelOption struct {
	Executor string `json:"executor"`
	Model    string `json:"model"`
	Label    string `json:"label"`
}

// RouteDecision reports what a message would do without doing it: a cheap
// command, plain model chat, or an unknown "/word".
type RouteDecision struct {
	Kind  string `json:"kind"`
	Name  string `json:"name,omitempty"`
	Usage string `json:"usage,omitempty"`
}

// Open files a chats session ticket and returns its id. Empty title files
// the server default ("Chat").
func (c *Client) Open(ctx context.Context, title, executor, model string) (string, error) {
	raw, err := c.call.PluginCall(ctx, "mci.chat.open", map[string]any{
		"title": title, "executor": executor, "model": model,
	})
	if err != nil {
		return "", err
	}
	var out struct {
		TicketID string `json:"ticketId"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	return out.TicketID, nil
}

// Send posts text (with attachments and toolbar routing) to a session and
// returns the turn number. The user echo and the answer arrive through the
// ticket thread subscription — the caller never appends locally.
func (c *Client) Send(ctx context.Context, ticketID, text string, attachments []string, scope, skill string) (int, error) {
	raw, err := c.call.PluginCall(ctx, "mci.chat.send", map[string]any{
		"ticketId": ticketID, "text": text, "attachments": attachments,
		"scope": scope, "skill": skill,
	})
	if err != nil {
		return 0, err
	}
	var out struct {
		Turn int `json:"turn"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return 0, err
	}
	return out.Turn, nil
}

// Stop cancels the in-flight turn and returns the ticket to idle. A ticket
// with no tracked turn still heals (already idle is success).
func (c *Client) Stop(ctx context.Context, ticketID string) error {
	_, err := c.call.PluginCall(ctx, "mci.chat.stop", map[string]any{"ticketId": ticketID})
	return err
}

// Approve resolves one pending tool proposal; the first decision wins.
// Remember records {tool name → allow} for the session so later identical
// tools skip the prompt.
func (c *Client) Approve(ctx context.Context, ticketID, proposalID string, allow, remember bool) error {
	_, err := c.call.PluginCall(ctx, "mci.chat.approve", map[string]any{
		"ticketId": ticketID, "proposalId": proposalID, "allow": allow, "remember": remember,
	})
	return err
}

// Configure rewrites the session's executor/model; the next turn reads
// them. Empty fields are left alone.
func (c *Client) Configure(ctx context.Context, ticketID, executor, model string) error {
	_, err := c.call.PluginCall(ctx, "mci.chat.configure", map[string]any{
		"ticketId": ticketID, "executor": executor, "model": model,
	})
	return err
}

// Compact rewrites the session description into a summary of the
// conversation so far.
func (c *Client) Compact(ctx context.Context, ticketID string) error {
	_, err := c.call.PluginCall(ctx, "mci.chat.compact", map[string]any{"ticketId": ticketID})
	return err
}

// File files the session's user+assistant turns as a Task in one call and
// returns the new task id. Empty title files the server default (the
// first user line); empty scope/skill file as general/build.
func (c *Client) File(ctx context.Context, ticketID, title, scope, skill string) (string, error) {
	raw, err := c.call.PluginCall(ctx, "mci.chat.file", map[string]any{
		"ticketId": ticketID, "title": title, "scope": scope, "skill": skill,
	})
	if err != nil {
		return "", err
	}
	var out struct {
		TaskID string `json:"taskId"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	return out.TaskID, nil
}

// Models reports what the server can run.
func (c *Client) Models(ctx context.Context) ([]ModelOption, error) {
	raw, err := c.call.PluginCall(ctx, "mci.chat.models", map[string]any{})
	if err != nil {
		return nil, err
	}
	var out struct {
		Models []ModelOption `json:"models"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out.Models == nil {
		out.Models = []ModelOption{}
	}
	return out.Models, nil
}

// List returns the chats sessions. Archived tickets are excluded unless
// includeArchived asks for them.
func (c *Client) List(ctx context.Context, includeArchived bool) ([]Session, error) {
	raw, err := c.call.PluginCall(ctx, "mci.chat.list", map[string]any{"includeArchived": includeArchived})
	if err != nil {
		return nil, err
	}
	var out struct {
		Sessions []Session `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out.Sessions == nil {
		out.Sessions = []Session{}
	}
	return out.Sessions, nil
}

// CommandOption is one slash-command row for autocomplete popups.
type CommandOption struct {
	Name  string `json:"name"`
	Usage string `json:"usage"`
}

// Commands lists the server's slash table in /help order.
func (c *Client) Commands(ctx context.Context) ([]CommandOption, error) {
	raw, err := c.call.PluginCall(ctx, "mci.chat.commands", map[string]any{})
	if err != nil {
		return nil, err
	}
	var out struct {
		Commands []CommandOption `json:"commands"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out.Commands == nil {
		out.Commands = []CommandOption{}
	}
	return out.Commands, nil
}

// Route reports what a message would do without doing it.
func (c *Client) Route(ctx context.Context, text, ticketID string) (RouteDecision, error) {
	raw, err := c.call.PluginCall(ctx, "mci.chat.route", map[string]any{"text": text, "ticketId": ticketID})
	if err != nil {
		return RouteDecision{}, err
	}
	var out RouteDecision
	if err := json.Unmarshal(raw, &out); err != nil {
		return RouteDecision{}, err
	}
	return out, nil
}

// FormAnswer is one structured question's answer: the form object the
// question engine produced, the model that answered it, and the ladder it
// took (rung, attempts, whether it escalated).
type FormAnswer struct {
	Form      json.RawMessage `json:"form"`
	Model     string          `json:"model"`
	Rung      int             `json:"rung"`
	Attempts  int             `json:"attempts"`
	Escalated bool            `json:"escalated"`
}

// AskForm puts one structured question to mci's question engine under tool,
// with system and prompt text and a JSON schema the answer must fit. The
// engine picks the model through its lanes (a level-2 question, escalating) —
// the caller never names one. A refusal comes back as the plugin's coded
// error verbatim (bad_request, no_answer, …).
func (c *Client) AskForm(ctx context.Context, tool, system, prompt string, schema map[string]any) (FormAnswer, error) {
	raw, err := c.call.PluginCall(ctx, "mci.ask.form", map[string]any{
		"tool": tool, "system": system, "prompt": prompt, "schema": schema,
	})
	if err != nil {
		return FormAnswer{}, err
	}
	var out FormAnswer
	if err := json.Unmarshal(raw, &out); err != nil {
		return FormAnswer{}, err
	}
	return out, nil
}

// NoteRow is one line of history: a role ("user", "assistant" or "system")
// and its text.
type NoteRow struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

// Note appends 1 to 8 history rows to a session without running a turn — the
// record of what a voice command said and what was done. A session that no
// longer exists is refused with no_such_session; the caller opens a new one
// and repeats.
func (c *Client) Note(ctx context.Context, ticketID string, rows []NoteRow) (int, error) {
	raw, err := c.call.PluginCall(ctx, "mci.chat.note", map[string]any{
		"ticketId": ticketID, "rows": rows,
	})
	if err != nil {
		return 0, err
	}
	var out struct {
		Turn int `json:"turn"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return 0, err
	}
	return out.Turn, nil
}
