package chatloop

import (
	"context"
	"encoding/json"
)

// ToolCall is one assistant-requested function call as stored on a
// turn row: the model's stable call id plus the function name and its
// raw JSON arguments.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// Outcome is how one tool call ended, recorded on the tool result's
// turn row. It is set by what runTool did, never derived from the result
// text:
//
//	the tool source ran the call and reported no error  ok
//	the tool source reported an error (flag or error)   error
//	the tool name is not in the session's tool list     error
//	the arguments are not valid JSON                    error
//	the person declined the call                        declined
type Outcome string

const (
	// OutcomeOK is a call that ran and reported no error.
	OutcomeOK Outcome = "ok"
	// OutcomeError is a call that failed, named an unknown tool or
	// carried invalid JSON arguments.
	OutcomeError Outcome = "error"
	// OutcomeDeclined is a call the person declined.
	OutcomeDeclined Outcome = "declined"
)

// Attachment is one file recorded on a user comment: the Files row id
// plus the name and MIME type staged on the composer.
type Attachment struct {
	FileID string `json:"file_id"`
	Name   string `json:"name"`
	MIME   string `json:"mime"`
}

// ToolResult is one tool call's result handed back with the next turn:
// the call it answers, the tool's name, the output text and how the
// call ended.
type ToolResult struct {
	CallID  string  `json:"tool_call_id"`
	Name    string  `json:"tool_name"`
	Text    string  `json:"output"`
	Outcome Outcome `json:"outcome"`
}

// Row is one transcript row as the loop sees it: ID is the comment id,
// SessionID the ticket id and Seq the turn.
type Row struct {
	ID          string
	SessionID   string
	Seq         int
	Role        string
	Status      string
	Content     string
	Thinking    string
	ToolCalls   []ToolCall
	ToolCallID  string
	Error       string
	Attachments []Attachment
}

// Terminal reports whether the row's turn is over: done, error or
// stopped rows never change again (a restart sweep may mark a
// streaming row error, which the follow timer then observes).
func (r Row) Terminal() bool {
	switch r.Status {
	case "done", "error", "stopped":
		return true
	default:
		return false
	}
}

// Session is one conversation ticket as the built-in menu sees it: the
// id to continue and the title to list.
type Session struct {
	ID        string
	Title     string
	OpenScope string
	TabOrder  int
}

// SessionStore is what a tab strip of conversations needs beyond the
// transcript: which are open where, and renaming and archiving.
type SessionStore interface {
	ListSessions(ctx context.Context) ([]Session, error)
	ListOpenSessions(ctx context.Context, scope string) ([]Session, error)
	SetSessionOpen(ctx context.Context, id, scope string, order int) error
	RenameSession(ctx context.Context, id, title string) error
	ArchiveSession(ctx context.Context, id string) error
}

// Store is the transcript seam: a conversation ticket's comments, turn
// rows and attachments over GraphQL. Watch reports changed rows of one
// ticket on its channel until ctx ends; it opens the turn-row events and
// channel subscriptions, refetching the changed row per event, and drops
// (never blocks) when the receiver is slow — the loop's timed refetch
// recovers whatever a drop loses.
type Store interface {
	// CreateSession opens a Conversations ticket with title and returns
	// its id.
	CreateSession(ctx context.Context, title string) (string, error)
	// ListSessions returns the person's most recent conversation
	// tickets, newest first (at most ten): the built-in menu's earlier
	// conversations.
	ListSessions(ctx context.Context) ([]Session, error)
	// Get fetches one row by comment id.
	Get(ctx context.Context, id string) (Row, error)
	// List returns a ticket's rows in thread order.
	List(ctx context.Context, sessionID string) ([]Row, error)
	// Watch streams refetched changed rows of ticketID until ctx ends.
	Watch(ctx context.Context, sessionID string) <-chan Row
}

// Model is the turn seam: the chat.models, chat.turn.start and
// chat.turn.stop handlers over PluginCall. StartTurn returns at once
// with the new assistant comment's id while the worker fills the turn
// row in place; the loop follows that row through the Store.
type Model interface {
	// Models reports the server's model list.
	Models(ctx context.Context) (ModelList, error)
	// StartTurn starts the turn req describes, returning the assistant
	// comment's message id.
	StartTurn(ctx context.Context, req TurnRequest) (string, error)
	// StopTurn cancels the in-flight turn behind messageID on
	// sessionID, leaving the row stopped with the text so far.
	StopTurn(ctx context.Context, sessionID, messageID string) error
}

// TurnRequest is one chat.turn.start call: the ticket to run on
// (SessionID), the seat or model to run, the system prompt, the offered
// tools, and the ticket path's content, attachments and tool results. A
// tier and a model are exclusive — with Tier set the plugin picks the
// model from its own configuration, so the client never names it.
type TurnRequest struct {
	SessionID   string
	Model       string // "" means the server default
	Tier        string // "" means the default seat; "strong" asks for the strong seat
	System      string
	Tools       []ToolDef
	Content     string
	Attachments []Attachment
	ToolResults []ToolResult
}

// Uploader stores one file and returns its Files row id.
type Uploader interface {
	Upload(ctx context.Context, name, mime string, data []byte) (fileID string, err error)
}

// ModelList is one chat.models reply: the server default, the
// offered id=label pairs, and the seats the plugin has a model for
// (empty when the plugin reports none, or predates tiers).
type ModelList struct {
	Default     string
	Items       []ModelOption
	Tiers       []string
	Vision      []string
	VisionTiers []string
}

// HasTier reports whether the plugin has a model configured for the
// named seat, e.g. "strong".
func (l ModelList) HasTier(name string) bool {
	for _, t := range l.Tiers {
		if t == name {
			return true
		}
	}
	return false
}

// TakesImages reports whether the named model sends images. With a
// non-empty tier it reports whether VisionTiers holds it; otherwise
// whether Vision holds model, where an empty model means l.Default.
func (l ModelList) TakesImages(model, tier string) bool {
	if tier != "" {
		for _, t := range l.VisionTiers {
			if t == tier {
				return true
			}
		}
		return false
	}
	if model == "" {
		model = l.Default
	}
	for _, m := range l.Vision {
		if m == model {
			return true
		}
	}
	return false
}

// ModelOption is one runnable model.
type ModelOption struct {
	ID    string
	Label string
}

// ToolDef is one function offered to the model for a turn.
type ToolDef struct {
	Name        string
	Description string
	Parameters  json.RawMessage
}

// Tool is one callable /mcp tool as the loop sees it. ReadOnly is the
// server's annotations.readOnlyHint as reported; Owner is the plugin
// named in _meta "omni/owner" ("" when the server reports none).
type Tool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
	ReadOnly    bool
	Owner       string
}

// The plugin owners whose read-only hints the loop trusts, fixed here
// and never read from a setting.
const (
	ownerOmni   = "omni"
	ownerMCI    = "mci"
	ownerSearch = "search"
)

// mayRunWithoutAsking reports whether a tool may run without asking the
// person: the server marked it read-only and omni attributes it to a
// trusted owner (omni, mci or search). An absent or other owner asks.
func mayRunWithoutAsking(t Tool) bool {
	if !t.ReadOnly {
		return false
	}
	switch t.Owner {
	case ownerOmni, ownerMCI, ownerSearch:
		return true
	}
	return false
}

// ToolSource is the tool seam: /mcp tools called as the signed-in
// person. Tools lists what the caller may call (cached per session by
// implementations that need the network); Call runs one call. A result
// with IsError true is ordinary data for the model, not a Go error —
// err is transport and protocol failure only.
type ToolSource interface {
	Tools(ctx context.Context) []Tool
	Call(ctx context.Context, name string, args json.RawMessage) (text string, isError bool, err error)
}

// Approver is the person seam: it reports whether a proposed tool call
// may run. The loop consults it for every call it may not run unasked:
// writes, and read-only tools whose owner is not omni, mci or search
// (including none). Summary is one human-readable line (name plus
// compact arguments); detail is the full arguments JSON. A false verdict
// with a nil error is a decline, not a failure — the loop feeds it back
// as a tool result saying the person declined.
type Approver interface {
	Approve(ctx context.Context, name, summary, detail string) (bool, error)
}
