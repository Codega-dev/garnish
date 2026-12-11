package chatloop

import (
	"encoding/json"
	"strings"
	"testing"

	"example.com/garnish/app/server/gqlsource"
)

func TestChatStreamQueryNamesSessionChannel(t *testing.T) {
	q := gqlsource.ChatStreamQuery("sess-9")
	if !strings.Contains(q, `events(types: ["chat.sess-9"])`) {
		t.Fatalf("query = %q, want events(types: [\"chat.sess-9\"])", q)
	}
	for _, want := range []string{"eventType", "resourceType", "payload"} {
		if !strings.Contains(q, want) {
			t.Fatalf("query misses %q: %q", want, q)
		}
	}
}

func streamFrame(t *testing.T, eventType, resource string, payload any) json.RawMessage {
	t.Helper()
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"events": map[string]any{
				"eventType":    eventType,
				"resourceType": resource,
				"payload":      json.RawMessage(rawPayload),
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return json.RawMessage(frame)
}

func TestChatStreamEnvelopeDecodesDeltas(t *testing.T) {
	raw := streamFrame(t, "chat.sess-9", "chat.sess-9", map[string]any{
		"stream_id": "m-1", "seq": 2, "delta": "world",
	})
	id, seq, delta, done, ok := chatStreamEnvelope(raw, "sess-9")
	if !ok || id != "m-1" || seq != 2 || delta != "world" || done {
		t.Fatalf("decoded = %q,%d,%q,%v,%v", id, seq, delta, done, ok)
	}
	term := streamFrame(t, "chat.sess-9", "chat.sess-9", map[string]any{
		"stream_id": "m-1", "seq": 3, "done": true,
	})
	if _, _, _, done, ok := chatStreamEnvelope(term, "sess-9"); !ok || !done {
		t.Fatalf("terminal decoded ok=%v done=%v", ok, done)
	}
}

func TestChatStreamEnvelopeRejectsOtherSessions(t *testing.T) {
	raw := streamFrame(t, "chat.other", "chat.other", map[string]any{
		"stream_id": "m-1", "seq": 1, "delta": "hi",
	})
	if _, _, _, _, ok := chatStreamEnvelope(raw, "sess-9"); ok {
		t.Fatal("other session's envelope accepted")
	}
	bad := streamFrame(t, "chat.sess-9", "chat.sess-9", map[string]any{
		"seq": 1, "delta": "hi",
	})
	if _, _, _, _, ok := chatStreamEnvelope(bad, "sess-9"); ok {
		t.Fatal("envelope without stream_id accepted")
	}
}

func TestStreamBufOrdersAndDedupes(t *testing.T) {
	b := &streamBuf{}
	if text, ok := b.add(1, "hello "); !ok || text != "hello " {
		t.Fatalf("seq1 = %q,%v", text, ok)
	}
	if _, ok := b.add(1, "hello "); ok {
		t.Fatal("redelivered seq 1 advanced the buffer")
	}
	if _, ok := b.add(3, "world"); ok {
		t.Fatal("gap seq 3 advanced without seq 2")
	}
	if text, ok := b.add(2, "brave "); !ok || text != "hello brave world" {
		t.Fatalf("seq2 drain = %q,%v", text, ok)
	}
	// Seq 3 was buffered earlier and drains with seq 2's arrival.
	if b.text != "hello brave world" {
		t.Fatalf("buffered text = %q, want %q", b.text, "hello brave world")
	}
	if _, ok := b.add(2, "brave "); ok {
		t.Fatal("old seq below high-water mark advanced the buffer")
	}
}
