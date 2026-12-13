package voicecmd

import (
	"context"
	"encoding/json"
	"time"

	"example.com/garnish/app/canvasedit"
	"example.com/garnish/app/chatclient"
	"example.com/garnish/app/voice"
)

// Target is what one point on a surface points at: the widget under the
// point (NodeID empty when none), and where an insert at the point would go.
type Target struct {
	NodeID, Type, Variant, Text string // the widget under the point; NodeID "" when none
	ParentID, ParentType        string // where an insert at the point would go
	Index                       int
}

// Surface is what spoken commands act on. Today the designer canvas; later a
// live page. The methods are only ever called on the UI goroutine.
type Surface interface {
	TargetAt(x, y int) (Target, bool) // false when the point is not on the surface
	Selected() (Target, bool)
	Outline() string               // the page, for the prompt
	Catalog(types []string) string // the catalog, for the prompt, with full fields for these types
	Apply(edits []canvasedit.Edit, label string) (canvasedit.Applied, error)
	OfferVariant(nodeID string)
}

// State is where the controller is in one command.
type State int

const (
	// Idle means no command is running.
	Idle State = iota
	// Listening means the recorder is running and the hotkey is held.
	Listening
	// Thinking means the recording is being transcribed and answered.
	Thinking
)

// Event is what the controller tells its subscribers: the state, and — on
// the event a command ends with — what was heard, what is said about the
// outcome, the kind of answer it was, the node a no_fit concerns, and the
// failure that ended it.
type Event struct {
	State State
	// Heard is the transcript, set from Thinking on.
	Heard string
	// Said is one sentence about the outcome, set when the command ends.
	Said string
	// Kind is "", "edits", "chat", "no_fit" or "unclear" when the command ends.
	Kind string
	// Node is the node a no_fit concerns.
	Node string
	// Err is set when the command failed.
	Err error
}

// Answer is the model's one JSON object for a command: the kind, the one
// sentence to say, the edits, and the node a no_fit concerns.
type Answer struct {
	Kind  string            `json:"kind"`
	Say   string            `json:"say"`
	Edits []canvasedit.Edit `json:"edits"`
	Node  string            `json:"node"`
}

// Recorder captures one held-hotkey session. voice.Recorder satisfies it.
type Recorder interface {
	Start() error
	Stop() ([]byte, error)
}

// TranscribeFunc turns one recording into its transcript with word timings.
type TranscribeFunc func(ctx context.Context, wav []byte) (voice.Transcript, error)

// AskFunc puts one structured question — the tool, the system text, the
// prompt and the schema — and returns the form object the question engine
// produced. A refusal comes back as the plugin's coded error verbatim.
type AskFunc func(ctx context.Context, tool, system, prompt string, schema map[string]any) (json.RawMessage, error)

// ChatLog is the mci chat session that keeps what voice commands said and
// did. TicketID returns the session's id, opening it on first need; Reopen
// opens a new one after the session was refused with no_such_session.
type ChatLog interface {
	TicketID(ctx context.Context) (string, error)
	Reopen(ctx context.Context) (string, error)
	Note(ctx context.Context, ticketID string, rows []chatclient.NoteRow) error
	Send(ctx context.Context, ticketID string, text string) error
}

// Config is the Controller's collaborators. Everything except Recorder,
// Transcribe, Ask and Surface may be nil; RunOnUI nil runs closures directly.
type Config struct {
	Recorder   Recorder
	Transcribe TranscribeFunc
	Ask        AskFunc
	Chat       ChatLog
	// Surface returns the active surface, or nil when the command has none
	// (a spoken command without a surface goes to the chat session).
	Surface func() Surface
	// RunOnUI runs fn on the UI goroutine and returns once it has run.
	RunOnUI func(fn func())
	// StartCue and StopCue sound the recording's two beeps.
	StartCue func()
	StopCue  func()
	// Now is the controller's clock.
	Now func() time.Time
	// Logf receives what could not be done but must not fail a command.
	Logf func(format string, args ...any)
}
