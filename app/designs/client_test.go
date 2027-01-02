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

func TestReviseFileBody(t *testing.T) {
	f := &fakeCaller{reply: `{"ok":true,"ticketId":"T9","state":"designing"}`}
	c := New(f)
	picture := []byte("fake-png-bytes")
	st, err := c.ReviseFile(context.Background(), "T9", "change it", "package pages", picture)
	if err != nil || st != "designing" {
		t.Fatalf("revise file: %v %q", err, st)
	}
	if f.handler != HandlerRevise {
		t.Fatalf("handler %q, want %q", f.handler, HandlerRevise)
	}
	m, ok := f.body.(map[string]any)
	if !ok {
		t.Fatalf("body %T, want map", f.body)
	}
	if len(m) != 4 {
		t.Fatalf("body keys = %v, want exactly ticketId, text, source, picture", m)
	}
	if m["ticketId"] != "T9" || m["text"] != "change it" || m["source"] != "package pages" {
		t.Fatalf("body %v", m)
	}
	if want := base64.StdEncoding.EncodeToString(picture); m["picture"] != want {
		t.Fatalf("picture = %q, want base64 %q", m["picture"], want)
	}
	// Revise still sends its old body.
	if _, err := c.Revise(context.Background(), "T9", "more", "a"); err != nil {
		t.Fatal(err)
	}
	m = f.body.(map[string]any)
	if len(m) != 3 || m["ticketId"] != "T9" || m["text"] != "more" || m["picked"] != "a" {
		t.Fatalf("revise body %v, want ticketId/text/picked only", m)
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

func TestFilePostsToDesignFile(t *testing.T) {
	f := &fakeCaller{reply: `{"ok":true,"ticketId":"D1"}`}
	id, err := New(f).File(context.Background(), FileRequest{
		Name: "stat-tile", Kind: "widget", Repo: "garnish", Brief: "b", Project: "garnish", File: "widgets/x.glimmer.go", Source: "src",
	})
	if err != nil || id != "D1" {
		t.Fatalf("File = %q, %v", id, err)
	}
	if f.handler != "mci.design.file" {
		t.Fatalf("handler = %q", f.handler)
	}
	raw, err := json.Marshal(f.body)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"name": "stat-tile", "kind": "widget", "repo": "garnish", "brief": "b", "project": "garnish", "file": "widgets/x.glimmer.go", "source": "src"}
	if len(m) != len(want) {
		t.Fatalf("body keys = %v, want exactly %v", m, want)
	}
	for k, v := range want {
		if m[k] != v {
			t.Fatalf("body[%q] = %v, want %q", k, m[k], v)
		}
	}
	f.reply = `{"ok":false,"error":"refused: no file"}`
	if _, err := New(f).File(context.Background(), FileRequest{}); err == nil || !strings.Contains(err.Error(), "refused: no file") {
		t.Fatalf("refusal err = %v, want its error text", err)
	}
}

func TestForFileQueryAndByID(t *testing.T) {
	g := &fakeGraphQL{reply: `{"designs":[{"id":"D2","name":"x","designKind":"page","executor":"draft","repo":"garnish","file":"pages/x.glimmer.go","updatedAt":"2026-12-01T00:00:00Z","state":{"name":"designing"}}]}`}
	c := New(&fakeCaller{}).WithGraphQL(g)
	rows, err := c.ForFile(context.Background(), "garnish", "pages/x.glimmer.go")
	if err != nil || len(rows) != 1 {
		t.Fatalf("ForFile = %+v, %v", rows, err)
	}
	if rows[0].ID != "D2" || rows[0].State != "designing" || rows[0].Kind != "page" || rows[0].Executor != ExecutorDraft || rows[0].File != "pages/x.glimmer.go" || rows[0].UpdatedAt.IsZero() {
		t.Fatalf("row = %+v", rows[0])
	}
	for _, want := range []string{"repo:{_eq:$repo}", "file:{_eq:$file}", "file", "state { name }", "direction:DESC"} {
		if !strings.Contains(g.document, want) {
			t.Fatalf("document %q missing %q", g.document, want)
		}
	}
	if g.vars["repo"] != "garnish" || g.vars["file"] != "pages/x.glimmer.go" {
		t.Fatalf("vars = %v", g.vars)
	}
	one, err := c.ByID(context.Background(), "D2")
	if err != nil || one.ID != "D2" || one.State != "designing" {
		t.Fatalf("ByID = %+v, %v", one, err)
	}
	if err := func() error {
		_, e := New(&fakeCaller{}).ForFile(context.Background(), "r", "f")
		return e
	}(); err == nil {
		t.Fatal("ForFile with no GraphQL runner must fail")
	}
	if _, err := New(&fakeCaller{}).ByID(context.Background(), "D2"); err == nil {
		t.Fatal("ByID with no GraphQL runner must fail")
	}
	var nilClient *Client
	if _, err := nilClient.ForFile(context.Background(), "r", "f"); err == nil {
		t.Fatal("nil client ForFile must fail")
	}
	if _, err := nilClient.ByID(context.Background(), "D2"); err == nil {
		t.Fatal("nil client ByID must fail")
	}
}

func TestBundleReadsFile(t *testing.T) {
	b, err := DecodeBundle(json.RawMessage(`{"ok":true,"ticketId":"T1","file":"cards/x.glimmer.go"}`))
	if err != nil || b.File != "cards/x.glimmer.go" {
		t.Fatalf("bundle = %+v, %v", b, err)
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

// A draft comes with its samples and the one before the round, and Save and Stop say what
// mci.design.draft.* reads.
func TestDraft(t *testing.T) {
	f := &fakeCaller{reply: `{"ok":true,"draft":"package pages","draft_samples":{"list":[["a"]]},"draft_before":"package old","draft_lost":["gone: a"]}`}
	c := New(f)
	b, err := c.Bundle(context.Background(), "D1")
	if err != nil || b.Draft != "package pages" || b.DraftBefore != "package old" || len(b.DraftLost) != 1 || string(b.DraftSamples) != `{"list":[["a"]]}` {
		t.Fatalf("bundle %+v, %v", b, err)
	}
	sent := func() string { raw, _ := json.Marshal(f.body); return f.handler + string(raw) }
	if err := c.SaveDraft(context.Background(), "D1", "old", "new"); err != nil || sent() != `mci.design.draft.save{"from":"old","source":"new","ticketId":"D1"}` {
		t.Errorf("save sent %s, %v", sent(), err)
	}
	if err := c.StopDraft(context.Background(), "D1"); err != nil || sent() != `mci.design.draft.stop{"ticketId":"D1"}` {
		t.Errorf("stop sent %s, %v", sent(), err)
	}
	if err := c.ReopenDraft(context.Background(), "D1"); err != nil || sent() != `mci.design.draft.reopen{"ticketId":"D1"}` {
		t.Errorf("reopen sent %s, %v", sent(), err)
	}
	f.reply = `{"ok":false,"error":"it does not draw"}`
	if err := c.SaveDraft(context.Background(), "D1", "old", "new"); err == nil || !strings.Contains(err.Error(), "does not draw") {
		t.Errorf("a refused save: %v", err)
	}
}
