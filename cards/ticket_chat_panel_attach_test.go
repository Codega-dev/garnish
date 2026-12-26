package cards

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/omni/omnichat"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
)

func menuLabels(p *TicketChatPanel) []string {
	var out []string
	for _, it := range p.Chat().PlusMenu() {
		out = append(out, it.Label)
	}
	return out
}

func noopPicker(string, []files.FileFilter, func(string)) {}

func attachPanel(t *testing.T, id string) *profileRig {
	t.Helper()
	withTheme(t)
	r := newProfileRig(t, id, "", false, nil)
	r.p.SetSessionLister(func(context.Context) ([]omnichat.Conversation, error) {
		return []omnichat.Conversation{{ID: "s1", Title: "Old"}}, nil
	})
	return r
}

func TestBuiltinMenuUnchangedWithoutPicker(t *testing.T) {
	r := attachPanel(t, "att-1")
	r.p.setBuiltinMenu()
	if got := strings.Join(menuLabels(r.p), ","); got != "New chat,Old" {
		t.Errorf("menu = %q", got)
	}
}

func TestBuiltinMenuOffersAttachItemsWithPicker(t *testing.T) {
	r := attachPanel(t, "att-2")
	r.p.SetFilePicker(noopPicker)
	r.p.setBuiltinMenu()
	got := menuLabels(r.p)
	if len(got) < 3 || got[0] != "Add image" || got[1] != "Add file" || got[2] != "New chat" {
		t.Errorf("menu = %q", got)
	}
}

func TestBuiltinMenuHostedInTabsDropsSessions(t *testing.T) {
	r := attachPanel(t, "att-3")
	r.p.SetHostedInTabs(true)
	r.p.SetFilePicker(noopPicker)
	r.p.setBuiltinMenu()
	if got := strings.Join(menuLabels(r.p), ","); got != "Add image,Add file" {
		t.Errorf("menu = %q", got)
	}
	r.p.SetFilePicker(nil)
	if got := menuLabels(r.p); len(got) != 0 {
		t.Errorf("menu = %q, want none", got)
	}
}

func TestAddImageEnabledWithoutVisionList(t *testing.T) {
	r := attachPanel(t, "att-4")
	r.p.SetFilePicker(noopPicker)
	r.p.applyModels([]inputs.ChatModel{{ID: "m1"}}, nil)
	it := r.p.Chat().PlusMenu()[0]
	if it.Disabled {
		t.Errorf("item = %+v, want enabled (no vision list is kept)", it)
	}
}

func TestPickedImageIsStaged(t *testing.T) {
	r := attachPanel(t, "att-5")
	dir := t.TempDir()
	png := filepath.Join(dir, "pic.png")
	data := []byte("\x89PNG\r\n\x1a\nxx")
	if err := os.WriteFile(png, data, 0o600); err != nil {
		t.Fatal(err)
	}
	var title string
	var filters []files.FileFilter
	path := png
	r.p.SetFilePicker(func(ti string, f []files.FileFilter, onPick func(string)) {
		title, filters = ti, f
		onPick(path)
	})
	r.p.Chat().PlusMenu()[0].OnClick()
	if title != "Add image" || len(filters) != 1 {
		t.Errorf("picker got %q %v", title, filters)
	}
	waitBuiltin(t, r.p, func() bool { return len(r.p.Chat().Attachments()) == 1 })
	a := r.p.Chat().Attachments()[0]
	if a.Name != "pic.png" || a.MIME != "image/png" || string(a.Data) != string(data) {
		t.Errorf("attachment = %+v", a)
	}

	path = filepath.Join(dir, "missing.txt")
	r.p.Chat().PlusMenu()[1].OnClick()
	waitBuiltin(t, r.p, func() bool { return transcriptHas(r.p, inputs.ChatRoleSystem, "missing.txt") })
	if n := len(r.p.Chat().Attachments()); n != 1 {
		t.Errorf("%d attachments, want still 1", n)
	}
}

func TestSendImageGoesToService(t *testing.T) {
	f := newFakeV1(t)
	f.scripts = []fakeCompletion{{text: "seen it"}}
	p := fakeV1Panel(t, "att-6", f)
	pngData := []byte("\x89PNG\r\n\x1a\nxx")
	p.Chat().Attach(inputs.ChatAttachment{Name: "pic.png", MIME: "image/png", Data: pngData})
	composerSend(t, p, "look")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleAssistant, "seen it") && !p.Chat().Busy() })
	if f.requestCount() != 1 {
		t.Fatalf("requests = %d, want 1", f.requestCount())
	}
	if f.uploadCount() != 1 {
		t.Fatalf("uploads = %d, want 1", f.uploadCount())
	}
	if up := f.lastUpload(); up.ID != "file-1" || string(up.Data) != string(pngData) {
		t.Errorf("upload = %+v, want file-1 with the image bytes", up)
	}
	var body map[string]any
	if err := json.Unmarshal(f.lastRequest(), &body); err != nil {
		t.Fatal(err)
	}
	msgs, ok := body["messages"].([]any)
	if !ok || len(msgs) == 0 {
		t.Fatalf("request messages = %v", body["messages"])
	}
	last := msgs[len(msgs)-1].(map[string]any)
	raw, err := json.Marshal(last["content"])
	if err != nil || !strings.Contains(string(raw), "omni-file:file-1") {
		t.Errorf("last message content = %s, want an omni-file:file-1 image part", raw)
	}
}

func TestBuiltinSessionOpenedPublished(t *testing.T) {
	f := newFakeV1(t)
	f.scripts = []fakeCompletion{{text: "hi there"}}
	p := fakeV1Panel(t, "att-7", f)
	var gotID, gotTitle string
	p.SubscribeBuiltinSessionOpened(func(id, title string) { gotID, gotTitle = id, title })
	composerSend(t, p, "hello there")
	waitBuiltin(t, p, func() bool { return gotID != "" })
	if gotID != "conv-1" || gotTitle == "" {
		t.Errorf("subscriber got %q %q", gotID, gotTitle)
	}
	if p.BuiltinSessionID() != "conv-1" {
		t.Errorf("BuiltinSessionID = %q", p.BuiltinSessionID())
	}
}
