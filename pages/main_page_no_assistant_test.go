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

// fakeCueSink stands in for voice.TaskSink: the test fires its recording
// callbacks by hand instead of holding a real hotkey.
type fakeCueSink struct{ started, stopped func() }

func (f *fakeCueSink) SetRecordingCue(started, stopped func()) {
	f.started, f.stopped = started, stopped
}

func statusText(t *testing.T, s *MainPage) string {
	t.Helper()
	lbl, ok := core.FindByID(s, "main-status").(*inputs.Label)
	if !ok {
		t.Fatal("main-status label not found")
	}
	return lbl.Text
}

// The voice hotkey's "recording" cue shows on the shell status line while
// capture runs and clears when it ends. The sink calls from another
// goroutine, so the write lands on the next Update.
func TestVoiceRecordingCue_ShowsOnStatusLineAndClears(t *testing.T) {
	s := newTestShell(t)
	sink := &fakeCueSink{}
	s.wireRecordingCue(sink)

	done := make(chan struct{})
	go func() { sink.started(); close(done) }()
	<-done
	if got := statusText(t, s); got == voiceRecordingCue {
		t.Fatal("cue written off the UI thread, before Update")
	}
	s.drainVoiceUI()
	if got := statusText(t, s); got != voiceRecordingCue {
		t.Fatalf("status while recording = %q, want %q", got, voiceRecordingCue)
	}

	sink.stopped()
	s.drainVoiceUI()
	if got := statusText(t, s); got != "" {
		t.Fatalf("status after recording = %q, want cleared", got)
	}
}
