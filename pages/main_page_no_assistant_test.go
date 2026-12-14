package pages

import (
	"testing"

	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Assistant page is gone from the main rail; the chat the designer keeps
// is the side panel's Chat tab, a cards.TicketChatPanel.
func TestMainRail_HasNoAssistantTab_DesignerKeepsChatTab(t *testing.T) {
	s := newTestShell(t)
	for i := 0; i < s.shell.PageCount(); i++ {
		w := s.shell.PageAt(i)
		if w == nil {
			continue
		}
		if id := w.ID(); id == "assistant" || id == "assistant-chat" {
			t.Errorf("main rail page %d has id %q, want no Assistant page", i, id)
		}
	}
	if w := core.FindByID(s, "assistant"); w != nil {
		t.Errorf("shell tree still holds %T with id assistant", w)
	}

	d := designerOf(t, s)
	tabs, ok := core.FindByID(d, "canvas-page-side-tabs").(*inputs.TabView)
	if !ok {
		t.Fatal("designer has no canvas-page-side-tabs TabView")
	}
	chat, ok := core.FindByID(tabs, "Chat1").(*cards.ChatTabsPanel)
	if !ok {
		t.Fatalf("designer side tabs hold %T at Chat1, want *cards.ChatTabsPanel", core.FindByID(tabs, "Chat1"))
	}
	// The shell boot starts the panel over the live session store, so the
	// first tab lands off the UI thread; pump until it is in place.
	waitChatTabsReady(t, s)
	if len(chat.Panels()) != 1 {
		t.Fatalf("Chat1 panels = %d, want 1", len(chat.Panels()))
	}
	if chat.Panels()[0].Chat() == nil {
		t.Error("the Chat tab's ticket panel hosts no chat transcript")
	}
}
