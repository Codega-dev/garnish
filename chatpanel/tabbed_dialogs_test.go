package chatpanel

import (
	"context"
	"testing"

	"example.com/omni/omnichat"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// fakeTab is a Tab with no server work: its Chat is the only thing Tabbed
// needs for the dialog tests.
type fakeTab struct {
	*core.BaseWidget
	chat *inputs.Chat
}

func newFakeTab(id string) *fakeTab {
	t := &fakeTab{BaseWidget: core.NewBaseWidget(id)}
	t.chat = inputs.NewChat(id + ".chat")
	t.AddChild(t.chat)
	return t
}

func (t *fakeTab) Chat() *inputs.Chat        { return t.chat }
func (t *fakeTab) OpenBuiltinSession(string) {}
func (t *fakeTab) SubscribeBuiltinSessionOpened(func(id, title string)) func() {
	return func() {}
}
func (t *fakeTab) Update() {}
func (t *fakeTab) Close()  {}

// fakeStore is the conversationStore seam: ListOpen returns the canned
// opens, every write is a no-op.
type fakeStore struct {
	opens map[string][]omnichat.Conversation
}

func (s *fakeStore) List(context.Context) ([]omnichat.Conversation, error) {
	return nil, nil
}
func (s *fakeStore) ListOpen(_ context.Context, scope string) ([]omnichat.Conversation, error) {
	return s.opens[scope], nil
}
func (s *fakeStore) SetOpen(context.Context, string, string, int) error { return nil }
func (s *fakeStore) Rename(context.Context, string, string) error       { return nil }
func (s *fakeStore) Archive(context.Context, string) error              { return nil }

func newTabbedForDialogs(t *testing.T, id string, opens map[string][]omnichat.Conversation) *Tabbed {
	t.Helper()
	p := NewTabbed(id, func(tabID string) Tab { return newFakeTab(tabID) }, nil)
	p.SetScope("test")
	p.SetSessionStore(&fakeStore{opens: opens})
	p.Start()
	p.Update()
	return p
}

func TestTabbedDialogsDeclaredBeforeOpen(t *testing.T) {
	p := NewTabbed("dlg-test", func(tabID string) Tab { return newFakeTab(tabID) }, nil)
	for _, id := range []string{"dlg-test.rename", "dlg-test.archive"} {
		if core.FindByID(p, id) == nil {
			t.Errorf("dialog %q not found before any dialog is opened", id)
		}
	}
	if _, ok := core.FindByID(p, "dlg-test.rename").(*dialogs.Dialog); !ok {
		t.Error("dlg-test.rename is not a *dialogs.Dialog")
	}
	if _, ok := core.FindByID(p, "dlg-test.archive").(*dialogs.Dialog); !ok {
		t.Error("dlg-test.archive is not a *dialogs.Dialog")
	}
}

func TestAskTitleStartsWithSecondTabsTitle(t *testing.T) {
	p := newTabbedForDialogs(t, "dlg-rename", map[string][]omnichat.Conversation{
		"test": {
			{ID: "s1", Title: "First chat", TabOrder: 1},
			{ID: "s2", Title: "Second chat", TabOrder: 2},
		},
	})
	sessions := p.Tabs().Sessions()
	if len(sessions) != 2 {
		t.Fatalf("tabs = %d, want 2", len(sessions))
	}
	p.AskTitle(sessions[0])
	input, ok := core.FindByID(p, "dlg-rename.rename.input").(*inputs.TextInput)
	if !ok {
		t.Fatal("rename dialog holds no text input")
	}
	if got := input.Text(); got != "First chat" {
		t.Fatalf("first open input = %q, want First chat", got)
	}
	p.AskTitle(sessions[1])
	if got := input.Text(); got != "Second chat" {
		t.Fatalf("second open input = %q, want Second chat", got)
	}
}
