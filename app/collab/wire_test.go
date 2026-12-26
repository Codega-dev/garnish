package collab

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/editors"
)

// What is sent is what is read, through a server that takes numbers for float64.
func TestWire_RoundTrip(t *testing.T) {
	const origin = uint64(1<<63 + 12345)
	for _, m := range []message{
		{Kind: kindOps, From: "u~1", Ops: []string{`{"v":3}`}},
		{Kind: kindOps, From: "u~1", To: "w~2", Ops: []string{"a", "b"}},
		{Kind: kindBye, From: "u~1"},
		{Kind: kindHello, From: "u~1", Origin: originName(origin), Since: 1798269799123, Epoch: 3, Hash: "abc", VV: map[string]uint64{"u~1": 11}, Want: originName(origin - 1), Apart: true},
		{Kind: kindEpoch, From: "u~1", Origin: originName(origin), Epoch: 4, Hash: "def"},
		{Kind: kindTree, From: "u~1", To: "w~2", Origin: originName(origin), Hash: "def", Tree: base64.StdEncoding.EncodeToString([]byte{0x1f, 0x8b, 0, 255})},
	} {
		in, err := decodeInbound(mustMarshal(t, m.payload()), "u")
		if err != nil {
			t.Fatalf("%s: %v", m.Kind, err)
		}
		if m.Origin != "" && in.origin != origin || m.Want != "" && in.want != origin-1 || in.actor != "u" || m.Tree != "" && string(in.tree) != "\x1f\x8b\x00\xff" {
			t.Errorf("%s: %+v", m.Kind, in)
		}
		if m.Tree = ""; !reflect.DeepEqual(in.message, m) {
			t.Errorf("%s: %+v, sent %+v", m.Kind, in.message, m)
		}
	}
}

func TestWire_Rejects(t *testing.T) {
	for name, payload := range map[string]string{
		"unknown kind":      `{"kind":"nope","from":"u"}`,
		"no sender":         `{"kind":"ops","ops":["x"]}`,
		"no ops":            `{"kind":"ops","from":"u"}`,
		"no origin":         `{"kind":"hello","from":"u"}`,
		"a wrong origin":    `{"kind":"hello","from":"u","origin":"xyz"}`,
		"a tree for no one": `{"kind":"tree","from":"u","origin":"1","tree":"QQ=="}`,
		"an empty tree":     `{"kind":"tree","from":"u","to":"w","origin":"1"}`,
		"no tree":           `{"kind":"tree","from":"u","to":"w","origin":"1","tree":"%%"}`,
		"not json":          `{{{`,
	} {
		if _, err := decodeInbound(json.RawMessage(payload), ""); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// People whose builds do not understand each other do not meet.
func TestChannelNamesTheEngine(t *testing.T) {
	name := New(Config{Channel: "doc.wiki.d1/a.md", Log: editors.NewMergeOpLog(editors.NewDocNode())}).Channel()
	if name != ChannelName("doc.wiki.d1/a.md") || !strings.HasPrefix(name, "doc.wiki.d1/a.md#") || name == "doc.wiki.d1/a.md#" {
		t.Errorf("channel = %q", name)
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
