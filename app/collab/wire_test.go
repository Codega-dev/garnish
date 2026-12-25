package collab

import (
	"encoding/json"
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

func mustMarshal(t *testing.T, v map[string]any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}
