package designs

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"testing"
)

type fakeCaller struct {
	handler string
	body    any
	reply   string
}

func (f *fakeCaller) PluginCall(_ context.Context, handler string, body any) (json.RawMessage, error) {
	f.handler, f.body = handler, body
	return json.RawMessage(f.reply), nil
}

func pngB64(t *testing.T) string {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// The reply carries "round", as an mci from before the Designs round column
// was dropped sends it: the key is ignored, not an error.
func TestBundleDecodesBoardsAndLists(t *testing.T) {
	f := &fakeCaller{reply: `{"ok":true,"ticketId":"T1","kind":"widget","state":"review","round":2,
	"boards":[{"id":"a","title":"A","w":4,"h":3,"png":"` + pngB64(t) + `"},{"id":"b","png":"","reason":"no browser"}],
	"questions":["q1",{"question":"q2"}],"decisions":[{"decision":"d1"}],"gaps":["g1"],"running":{"state":"designing","step":"x"}}`}
	b, err := New(f).Bundle(context.Background(), "T1")
	if err != nil {
		t.Fatal(err)
	}
	if f.handler != HandlerBundle || len(b.Boards) != 2 || b.Boards[0].Image() == nil || b.Boards[1].Image() != nil {
		t.Fatalf("boards: %+v handler %s", b.Boards, f.handler)
	}
	if len(b.Questions) != 2 || b.Decisions[0] != "d1" || b.Gaps[0] != "g1" || b.Running == nil || b.State != "review" {
		t.Fatalf("bundle: %+v", b)
	}
}

func TestReviseApproveBodies(t *testing.T) {
	f := &fakeCaller{reply: `{"ok":true,"ticketId":"T9","state":"designing"}`}
	c := New(f)
	if st, err := c.Revise(context.Background(), "T9", "more", "a"); err != nil || st != "designing" {
		t.Fatalf("revise: %v %q", err, st)
	}
	if m := f.body.(map[string]any); m["text"] != "more" || m["picked"] != "a" || m["ticketId"] != "T9" {
		t.Fatalf("revise body %v", m)
	}
	if _, err := c.Approve(context.Background(), "T9"); err != nil || f.handler != HandlerApprove {
		t.Fatalf("approve: %v", err)
	}
	f.reply = `{"ok":false,"error":"nope"}`
	if _, err := c.Approve(context.Background(), "T9"); err == nil {
		t.Fatal("refusal must be an error")
	}
	if _, err := New(nil).Bundle(context.Background(), "x"); err == nil {
		t.Fatal("nil transport must fail")
	}
}

type fakeGraphQL struct {
	document string
	vars     map[string]any
	reply    string
}

func (f *fakeGraphQL) Execute(_ context.Context, document string, vars map[string]any) (json.RawMessage, error) {
	f.document, f.vars = document, vars
	return json.RawMessage(f.reply), nil
}

func TestSaveBriefSendsUpdateDesigns(t *testing.T) {
	g := &fakeGraphQL{reply: `{"updateDesigns":{"id":"T9"}}`}
	c := New(&fakeCaller{}).WithGraphQL(g)
	if err := c.SaveBrief(context.Background(), "T9", "the new brief"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(g.document, "updateDesigns(id:$id, input:$in)") || !strings.Contains(g.document, "DesignsUpdateInput!") {
		t.Fatalf("document = %q", g.document)
	}
	in, _ := g.vars["in"].(map[string]any)
	if g.vars["id"] != "T9" || in["description"] != "the new brief" || len(in) != 1 {
		t.Fatalf("vars = %v", g.vars)
	}
	g.reply = `{"updateDesigns":null}`
	if err := c.SaveBrief(context.Background(), "T9", "x"); err == nil {
		t.Fatal("no row back must be an error")
	}
	if err := New(&fakeCaller{}).SaveBrief(context.Background(), "T9", "x"); err == nil {
		t.Fatal("a client with no GraphQL transport must fail")
	}
	var nilClient *Client
	if err := nilClient.SaveBrief(context.Background(), "T9", "x"); err == nil {
		t.Fatal("a nil client must fail")
	}
}

// brief_changed decodes as BriefChanged: the next Revise sends the brief
// even with no text.
func TestBundleDecodesBriefChanged(t *testing.T) {
	b, err := DecodeBundle(json.RawMessage(`{"ok":true,"ticketId":"T1","brief_changed":true}`))
	if err != nil || !b.BriefChanged {
		t.Fatalf("bundle = %+v err %v, want BriefChanged", b, err)
	}
	b, err = DecodeBundle(json.RawMessage(`{"ok":true,"ticketId":"T1"}`))
	if err != nil || b.BriefChanged {
		t.Fatalf("bundle = %+v err %v, want BriefChanged false by default", b, err)
	}
}

// Revise may carry an empty text: the round then takes the open notes or
// the changed brief.
func TestReviseSendsEmptyText(t *testing.T) {
	f := &fakeCaller{reply: `{"ok":true,"state":"designing"}`}
	if _, err := New(f).Revise(context.Background(), "T9", "", ""); err != nil {
		t.Fatal(err)
	}
	body, _ := f.body.(map[string]any)
	if text, ok := body["text"]; !ok || text != "" {
		t.Fatalf("body = %v, want an empty text", f.body)
	}
}
