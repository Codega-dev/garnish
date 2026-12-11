package pagedesign

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type fakeCaller struct {
	handler string
	body    any
	reply   json.RawMessage
	err     error
}

func (f *fakeCaller) PluginCall(_ context.Context, handler string, body any) (json.RawMessage, error) {
	f.handler = handler
	f.body = body
	if f.err != nil {
		return nil, f.err
	}
	return f.reply, nil
}

func okReply(v any) json.RawMessage {
	raw, _ := json.Marshal(v)
	return raw
}

func TestClientWrapsGenerateOverPluginCall(t *testing.T) {
	fc := &fakeCaller{reply: okReply(map[string]any{"ok": true, "ticketId": "d-1", "round": 1})}
	c := New(fc)
	id, round, err := c.Generate(context.Background(), GenerateRequest{Text: "a settings page", Title: "Settings"})
	if err != nil {
		t.Fatal(err)
	}
	if id != "d-1" || round != 1 {
		t.Fatalf("generate = %q/%d", id, round)
	}
	if fc.handler != "mci.page.generate" {
		t.Fatalf("handler = %q, want mci.page.generate", fc.handler)
	}
}

func TestClientWrapsBundleBriefReviseApprove(t *testing.T) {
	bundle := Bundle{Ticket: "d-1", Round: 2, Alts: []Alternative{{ID: "alt1"}}}
	for _, tc := range []struct {
		name    string
		handler string
		call    func(c *Client) error
	}{
		{"bundle", "mci.page.bundle", func(c *Client) error { _, err := c.Bundle(context.Background(), "d-1", 0); return err }},
		{"brief", "mci.page.brief", func(c *Client) error {
			_, err := c.UpdateBrief(context.Background(), "d-1", Brief{Kind: "settings"})
			return err
		}},
		{"revise", "mci.page.revise", func(c *Client) error {
			_, err := c.Revise(context.Background(), "d-1", Feedback{Picked: "alt2"})
			return err
		}},
		{"approve", "mci.page.approve", func(c *Client) error { _, err := c.Approve(context.Background(), "d-1", "alt2"); return err }},
	} {
		fc := &fakeCaller{}
		switch tc.handler {
		case "mci.page.approve":
			fc.reply = okReply(map[string]any{"ok": true, "build": "b", "path": "p"})
		default:
			fc.reply = okReply(map[string]any{"ok": true, "bundle": bundle})
		}
		if err := tc.call(New(fc)); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if fc.handler != tc.handler {
			t.Errorf("%s: handler = %q, want %q", tc.name, fc.handler, tc.handler)
		}
	}
}

func TestClientRefusalSurfacesError(t *testing.T) {
	fc := &fakeCaller{reply: okReply(map[string]any{"ok": false, "error": "no such ticket"})}
	_, err := New(fc).Bundle(context.Background(), "missing", 0)
	if err == nil || !strings.Contains(err.Error(), "no such ticket") {
		t.Fatalf("err = %v, want the refusal text", err)
	}
}

const thumbFixture = `package pagedesigntest

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (root *Alt) Build() {
	title := inputs.NewLabel("title", "Hello settings")
	root.AddChild(title)
	ok := inputs.NewButton("ok", "Save")
	root.AddChild(ok)
}
`

func TestRenderThumbnailInProcess(t *testing.T) {
	img, rects, err := RenderThumbnail(thumbFixture, ThumbW, ThumbH, false)
	if err != nil {
		t.Fatal(err)
	}
	if img == nil {
		t.Fatal("nil thumbnail")
	}
	if img.Bounds().Dx() != ThumbW || img.Bounds().Dy() != ThumbH {
		t.Fatalf("thumbnail size = %v, want %dx%d", img.Bounds(), ThumbW, ThumbH)
	}
	if len(rects) == 0 {
		t.Fatal("no layout rects")
	}
	found := false
	for _, r := range rects {
		if r.ID == "title" || r.ID == "ok" {
			found = true
		}
	}
	if !found {
		t.Fatalf("rects = %+v, want the fixture ids", rects)
	}
}

func TestRenderThumbnailDarkTheme(t *testing.T) {
	img, _, err := RenderThumbnail(thumbFixture, ThumbW, ThumbH, true)
	if err != nil {
		t.Fatal(err)
	}
	if img == nil {
		t.Fatal("nil dark thumbnail")
	}
}

func TestThumbCachePerTicketRoundAlt(t *testing.T) {
	cache := NewThumbCache()
	img, _, err := RenderThumbnail(thumbFixture, ThumbW, ThumbH, false)
	if err != nil {
		t.Fatal(err)
	}
	key := ThumbKey("d-1", 2, "alt1", "light")
	cache.Set(key, img)
	got, ok := cache.Get(key)
	if !ok || got == nil {
		t.Fatal("cache missed the stored thumbnail")
	}
	if _, ok := cache.Get(ThumbKey("d-1", 2, "alt2", "light")); ok {
		t.Fatal("cache hit a different alternative")
	}
}
