package collab

import (
	"encoding/json"
	"fmt"
)

// Wire message kinds exchanged on a doc channel. Every message is a JSON
// object with a "kind" discriminator; op envelopes travel as strings so
// the relay never parses them.
const (
	kindOp       = "op"
	kindHello    = "hello"
	kindEpoch    = "epoch"
	kindPresence = "presence"
	kindTree     = "tree"
)

// opMessage carries one marshaled op. The envelope string already holds
// author, stamp, base, and epoch; data stays opaque to the relay.
type opMessage struct {
	Kind string `json:"kind"`
	Op   string `json:"op"`
}

// helloMessage advertises liveness plus sync state: newcomers learn the
// epoch and which ops they missed; live peers resend what the vector
// shows as missing.
//
// Join is set by a peer that has just opened the document and changed nothing;
// From is its id. Somebody who is already there answers with a treeMessage. A
// peer built before Join existed answers with ops, as to any hello.
type helloMessage struct {
	Kind  string            `json:"kind"`
	Epoch uint64            `json:"epoch"`
	Hash  string            `json:"hash,omitempty"`
	VV    map[string]uint64 `json:"vv"`
	Join  bool              `json:"join,omitempty"`
	From  string            `json:"from,omitempty"`
}

// treeMessage gives the document as the sender has it (editors.DocSnapshot) to
// the peer To, who asked with a joining hello. Hash is of the sender's saved
// text: the tree is of use only to someone who opened that same text.
type treeMessage struct {
	Kind string `json:"kind"`
	To   string `json:"to"`
	Hash string `json:"hash"`
	Tree string `json:"tree"`
}

// epochMessage announces a save: the sender compacted into a new epoch
// and receivers must adopt it (dropping pre-save causality state).
type epochMessage struct {
	Kind  string `json:"kind"`
	Epoch uint64 `json:"epoch"`
	Hash  string `json:"hash,omitempty"`
}

// presenceMessage is a lightweight heartbeat; the author is informational
// (the server-stamped actor is authoritative for ops, not presence).
type presenceMessage struct {
	Kind   string `json:"kind"`
	Author string `json:"author"`
}

// encodeOp builds the publish payload for one marshaled op.
func encodeOp(envelope []byte) map[string]any {
	return map[string]any{"kind": kindOp, "op": string(envelope)}
}

// encodeHello builds the publish payload advertising epoch, the saved-file
// hash of that epoch, and vector.
func encodeHello(epoch uint64, hash string, vv map[string]uint64) map[string]any {
	return map[string]any{"kind": kindHello, "epoch": epoch, "hash": hash, "vv": vv}
}

// encodeJoin builds the hello of a peer that has just opened the document.
func encodeJoin(from string, epoch uint64, hash string, vv map[string]uint64) map[string]any {
	m := encodeHello(epoch, hash, vv)
	m["join"], m["from"] = true, from
	return m
}

// encodeTree builds the answer to a joining peer.
func encodeTree(to, hash string, tree []byte) map[string]any {
	return map[string]any{"kind": kindTree, "to": to, "hash": hash, "tree": string(tree)}
}

// encodeEpoch builds the save-announcement payload carrying the saved-file hash.
func encodeEpoch(epoch uint64, hash string) map[string]any {
	return map[string]any{"kind": kindEpoch, "epoch": epoch, "hash": hash}
}

// encodePresence builds the heartbeat payload.
func encodePresence(author string) map[string]any {
	return map[string]any{"kind": kindPresence, "author": author}
}

// inbound is one decoded channel message with its server-stamped actor.
type inbound struct {
	kind  string
	op    string
	epoch uint64
	hash  string
	vv    map[string]uint64
	peer  string
	actor string
	join  bool   // a joining hello, from peer
	to    string // whom a tree is for
	tree  string
}

// decodeInbound parses a relay payload object into an inbound message.
// Unknown kinds and malformed bodies fail: the caller drops them.
func decodeInbound(payload json.RawMessage, actor string) (inbound, error) {
	var base struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(payload, &base); err != nil {
		return inbound{}, fmt.Errorf("collab: message: %w", err)
	}
	in := inbound{kind: base.Kind, actor: actor}
	switch base.Kind {
	case kindOp:
		var m opMessage
		if err := json.Unmarshal(payload, &m); err != nil {
			return inbound{}, fmt.Errorf("collab: op: %w", err)
		}
		if m.Op == "" {
			return inbound{}, fmt.Errorf("collab: op: empty envelope")
		}
		in.op = m.Op
	case kindHello:
		var m helloMessage
		if err := json.Unmarshal(payload, &m); err != nil {
			return inbound{}, fmt.Errorf("collab: hello: %w", err)
		}
		in.epoch, in.hash, in.vv, in.join, in.peer = m.Epoch, m.Hash, m.VV, m.Join, m.From
	case kindTree:
		var m treeMessage
		if err := json.Unmarshal(payload, &m); err != nil {
			return inbound{}, fmt.Errorf("collab: tree: %w", err)
		}
		in.to, in.hash, in.tree = m.To, m.Hash, m.Tree
	case kindEpoch:
		var m epochMessage
		if err := json.Unmarshal(payload, &m); err != nil {
			return inbound{}, fmt.Errorf("collab: epoch: %w", err)
		}
		in.epoch, in.hash = m.Epoch, m.Hash
	case kindPresence:
		var m presenceMessage
		if err := json.Unmarshal(payload, &m); err != nil {
			return inbound{}, fmt.Errorf("collab: presence: %w", err)
		}
		in.peer = m.Author
	default:
		return inbound{}, fmt.Errorf("collab: unknown kind %q", base.Kind)
	}
	return in, nil
}
