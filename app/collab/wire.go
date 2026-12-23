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
type helloMessage struct {
	Kind  string            `json:"kind"`
	Epoch uint64            `json:"epoch"`
	Hash  string            `json:"hash,omitempty"`
	VV    map[string]uint64 `json:"vv"`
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
		in.epoch, in.hash, in.vv = m.Epoch, m.Hash, m.VV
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

// decodeEvent extracts our channel event from a subscription "next"
// payload (`{"data":{"events":{eventType, resourceType, payload,
// actorUserID, ...}}}`). It accepts the global `events` field and drops
// anything addressed elsewhere: a shared socket must never leak another
// channel's traffic into this session.
func decodeEvent(raw json.RawMessage, channel string) (Event, bool) {
	var frame struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &frame); err != nil || frame.Data == nil {
		return Event{}, false
	}
	next, ok := frame.Data["events"]
	if !ok {
		return Event{}, false
	}
	var ev struct {
		EventType   string          `json:"eventType"`
		Resource    string          `json:"resourceType"`
		Payload     json.RawMessage `json:"payload"`
		ActorUserID string          `json:"actorUserID"`
	}
	if err := json.Unmarshal(next, &ev); err != nil {
		return Event{}, false
	}
	// The publish type is both eventType and resourceType on the wire;
	// require both to match so a misrouted frame can't inject.
	if ev.EventType != channel || ev.Resource != channel || len(ev.Payload) == 0 {
		return Event{}, false
	}
	return Event{Channel: channel, Payload: ev.Payload, Actor: ev.ActorUserID}, true
}
