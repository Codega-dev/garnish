package collab

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWire_OpRoundTrip(t *testing.T) {
	in, err := decodeInbound(mustMarshal(t, encodeOp([]byte(`{"v":2}`))), "actor-1")
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if in.kind != kindOp || in.op != `{"v":2}` || in.actor != "actor-1" {
		t.Fatalf("decoded: %+v", in)
	}
}

func TestWire_HelloEpochPresenceRoundTrip(t *testing.T) {
	in, err := decodeInbound(mustMarshal(t, encodeHello(3, "abc123", map[string]uint64{"uA": 11})), "")
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if in.kind != kindHello || in.epoch != 3 || in.hash != "abc123" || in.vv["uA"] != 11 {
		t.Fatalf("decoded: %+v", in)
	}
	in, err = decodeInbound(mustMarshal(t, encodeEpoch(4, "def456")), "")
	if err != nil || in.kind != kindEpoch || in.epoch != 4 || in.hash != "def456" {
		t.Fatalf("epoch: %+v %v", in, err)
	}
	// Missing hash decodes empty (older peers send none; adoption refuses).
	in, err = decodeInbound(json.RawMessage(`{"kind":"epoch","epoch":5}`), "")
	if err != nil || in.hash != "" {
		t.Fatalf("missing hash: %+v %v", in, err)
	}
	in, err = decodeInbound(mustMarshal(t, encodePresence("uB")), "")
	if err != nil || in.kind != kindPresence || in.peer != "uB" {
		t.Fatalf("presence: %+v %v", in, err)
	}
}

func TestWire_Rejects(t *testing.T) {
	for name, payload := range map[string]string{
		"unknown kind": `{"kind":"nope"}`,
		"empty op":     `{"kind":"op","op":""}`,
		"not json":     `{{{`,
	} {
		if _, err := decodeInbound(json.RawMessage(payload), ""); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestWire_DecodeEvent(t *testing.T) {
	frame := `{"data":{"events":{"eventType":"doc/n.md","resourceType":"doc/n.md",` +
		`"payload":{"kind":"presence","author":"uB"},"actorUserID":"u9","occurredAt":"2026-01-01T00:00:00Z"}}}`
	ev, ok := decodeEvent(json.RawMessage(frame), "doc/n.md")
	if !ok {
		t.Fatalf("good frame dropped")
	}
	if ev.Actor != "u9" || !strings.Contains(string(ev.Payload), "presence") {
		t.Fatalf("decoded: %+v", ev)
	}
	// Misrouted frames never leak across channels.
	for _, bad := range []string{
		`{"data":{"events":{"eventType":"doc/other","resourceType":"doc/other","payload":{"kind":"op"}}}}`,
		`{"data":{"events":{"eventType":"doc/n.md","resourceType":"doc/n.md"}}}`,
		`{"data":{"nope":{}}}`,
		`{}`,
	} {
		if _, ok := decodeEvent(json.RawMessage(bad), "doc/n.md"); ok {
			t.Errorf("accepted %s", bad)
		}
	}
}

func mustMarshal(t *testing.T, v map[string]any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}
