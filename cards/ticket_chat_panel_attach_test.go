package cards

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/chatloop"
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
	r.p.SetSessionLister(func(context.Context) ([]chatloop.Session, error) {
		return []chatloop.Session{{ID: "s1", Title: "Old"}}, nil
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

func TestAddImageDisabledForTextOnlyModel(t *testing.T) {
	r := attachPanel(t, "att-4")
	r.p.SetFilePicker(noopPicker)
	r.p.applyModels(chatloop.ModelList{Default: "m1", Vision: []string{"m2"}})
	it := r.p.Chat().PlusMenu()[0]
	if !it.Disabled || it.Detail != "m1 does not take images" {
		t.Errorf("item = %+v, want disabled with detail", it)
	}
	r.p.applyModels(chatloop.ModelList{Default: "m1", Vision: []string{"m1"}})
	if it := r.p.Chat().PlusMenu()[0]; it.Disabled {
		t.Errorf("item = %+v, want enabled", it)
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

func TestSendRefusesImageForTextOnlyModel(t *testing.T) {
	r := attachPanel(t, "att-6")
	r.p.listModelsFn = func(context.Context) (chatloop.ModelList, error) {
		return chatloop.ModelList{Default: "m1", Items: []chatloop.ModelOption{{ID: "m1"}}, Vision: []string{"m2"}}, nil
	}
	g := &builtinGate{panel: r.p}
	done := make(chan error, 1)
	go func() {
		done <- g.Respond(context.Background(), inputs.ChatRequest{
			Text:        "look",
			Attachments: []inputs.ChatAttachment{{Name: "a.png", MIME: "image/png", Data: []byte("x")}},
		}, func(inputs.ChatChunk) {})
	}()
	var err error
	var got bool
	waitBuiltin(t, r.p, func() bool {
		if got {
			return true
		}
		select {
		case err = <-done:
			got = true
		default:
		}
		return got
	})
	want := "m1 does not take images. Remove the image or pick another model."
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
	if n := len(r.model.requests()); n != 0 {
		t.Errorf("loop ran %d turns", n)
	}
}

func TestBuiltinSessionOpenedPublished(t *testing.T) {
	r := attachPanel(t, "att-7")
	var gotID, gotTitle string
	r.p.SubscribeBuiltinSessionOpened(func(id, title string) { gotID, gotTitle = id, title })
	r.send(t, "hello there", 1)
	waitBuiltin(t, r.p, func() bool { return gotID != "" })
	if gotID != "sess-new" || gotTitle == "" {
		t.Errorf("subscriber got %q %q", gotID, gotTitle)
	}
	if r.p.BuiltinSessionID() != "sess-new" {
		t.Errorf("BuiltinSessionID = %q", r.p.BuiltinSessionID())
	}
}
