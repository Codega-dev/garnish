package collab

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/ricochet2200/glimmer/editors"
)

// wireVersion counts the changes to the messages below that an older garnish
// cannot follow.
const wireVersion = 1

// ChannelName is the relay channel that people who co-edit on base meet on: base,
// and behind it the version of the merge engine and of the messages. A build that
// speaks another version uses another channel and never hears this one: each would miss
// edits of the other and then save over them (editors.ErrOtherVersion). They see each
// other's work when it is saved. A grant on a channel names the start of it
// (`doc.wiki.*`), so it holds for both.
func ChannelName(base string) string {
	return base + "#e" + strconv.Itoa(editors.EngineVersion) + "." + strconv.Itoa(wireVersion)
}

// Wire message kinds exchanged on a doc channel. Every message is a JSON
// object with a "kind" discriminator, and "from" is the session that sent it.
// Op envelopes travel as strings so the relay never parses them.
const (
	// kindOps carries edits: those the sender has just made, for everybody; or,
	// with "to", whatever that session has said it lacks, whoever wrote it.
	kindOps = "ops"
	// kindHello says what the sender has: the document its ops count from
	// (editors.MergeOpLog.Origin), the version vector, the epoch and the hash of
	// the file its text was last saved in or read from. Whoever has more, answers.
	kindHello = "hello"
	// kindEpoch announces a save, with the hash of the bytes that were written and
	// the version vector they cover.
	kindEpoch = "epoch"
	// kindTree gives a session the whole document (editors.Editor.DocSnapshot),
	// with what a hello says about it.
	kindTree = "tree"
	// kindBye says that the sender has closed the document.
	kindBye = "bye"
)

// message is every kind of message. Origin is in hex: the relay's server reads
// numbers as float64, and an origin has 64 bits. Since is when the document of that
// origin was first opened, in milliseconds.
type message struct {
	Kind   string            `json:"kind"`
	From   string            `json:"from"`
	To     string            `json:"to,omitempty"`
	Ops    []string          `json:"ops,omitempty"`
	Origin string            `json:"origin,omitempty"`
	Since  int64             `json:"since,omitempty"`
	Epoch  uint64            `json:"epoch,omitempty"`
	Hash   string            `json:"hash,omitempty"`
	VV     map[string]uint64 `json:"vv,omitempty"`
	// Want is the origin of a document the sender would take over: its own is for
	// a file that has been replaced.
	Want string `json:"want,omitempty"`
	// Apart says that the sender cannot take over another document, since what was
	// written in its own does not go together with it.
	Apart bool `json:"apart,omitempty"`
	// Left is the origin of the document the sender had before it took over this one,
	// and Brought what was done there and is written into this one, by the sender or by
	// those before it, for those who come from there next.
	Left    string            `json:"left,omitempty"`
	Brought map[string]uint64 `json:"brought,omitempty"`
	Tree    string            `json:"tree,omitempty"` // base64
}

// payload is m as the relay takes it.
func (m message) payload() map[string]any {
	raw, err := json.Marshal(m)
	if err != nil { // strings and numbers
		panic(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}

// inbound is one decoded channel message with its server-stamped actor.
type inbound struct {
	message
	origin uint64
	want   uint64
	left   uint64
	tree   []byte
	actor  string
}

func originName(o uint64) string { return strconv.FormatUint(o, 16) }

// decodeInbound parses a relay payload object into an inbound message.
// Unknown kinds and malformed bodies fail: the caller drops them.
func decodeInbound(payload json.RawMessage, actor string) (inbound, error) {
	in := inbound{actor: actor}
	if err := json.Unmarshal(payload, &in.message); err != nil {
		return inbound{}, fmt.Errorf("collab: message: %w", err)
	}
	switch in.Kind {
	case kindBye, kindOps, kindHello, kindEpoch, kindTree:
	default:
		return inbound{}, fmt.Errorf("collab: unknown kind %q", in.Kind)
	}
	if in.From == "" {
		return inbound{}, fmt.Errorf("collab: %s: from nobody", in.Kind)
	}
	if in.Kind == kindOps {
		if len(in.Ops) == 0 {
			return inbound{}, fmt.Errorf("collab: ops: empty")
		}
		return in, nil
	}
	if in.Kind == kindBye {
		return in, nil
	}
	var err error
	if in.origin, err = strconv.ParseUint(in.Origin, 16, 64); err != nil {
		return inbound{}, fmt.Errorf("collab: %s: origin: %w", in.Kind, err)
	}
	if in.Want != "" {
		if in.want, err = strconv.ParseUint(in.Want, 16, 64); err != nil {
			return inbound{}, fmt.Errorf("collab: %s: want: %w", in.Kind, err)
		}
	}
	if in.Left != "" {
		if in.left, err = strconv.ParseUint(in.Left, 16, 64); err != nil {
			return inbound{}, fmt.Errorf("collab: %s: left: %w", in.Kind, err)
		}
	}
	if in.Kind == kindTree {
		if in.tree, err = base64.StdEncoding.DecodeString(in.Tree); err != nil {
			return inbound{}, fmt.Errorf("collab: tree: %w", err)
		}
		if len(in.tree) == 0 || in.To == "" {
			return inbound{}, fmt.Errorf("collab: tree: nothing in it, or for nobody")
		}
		in.Tree = ""
	}
	return in, nil
}
