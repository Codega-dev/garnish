package pages

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"example.com/garnish/app/canvasedit"
	"example.com/garnish/app/voicecmd"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Voice entry lives and dies with the controller: hidden while no
// controller exists, shown once presence builds one, hidden again when
// presence takes it away.
func TestVoiceEntryHiddenWithoutController(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	s := newTestShell(t)
	tv := s.railTabView()
	if tv == nil || s.voiceEntryIdx < 0 {
		t.Fatal("the rail holds no Voice entry")
	}
	if s.voiceCtrl != nil {
		t.Error("a voice controller exists without presence")
	}
	if !tv.TabHidden(s.voiceEntryIdx) {
		t.Error("the Voice entry is visible without a controller")
	}

	installFakeHotkey(s, &fakeHotkey{})
	fake.present.Store(true)
	applyPresence(s)
	if s.voiceCtrl == nil {
		t.Fatal("presence built no voice controller")
	}
	if tv.TabHidden(s.voiceEntryIdx) {
		t.Error("the Voice entry is still hidden with a controller")
	}

	fake.present.Store(false)
	applyPresence(s)
	if s.voiceCtrl != nil {
		t.Error("the controller survived the presence loss")
	}
	if !tv.TabHidden(s.voiceEntryIdx) {
		t.Error("the Voice entry is still visible without a controller")
	}
}

// The entry follows the state table: lit with the mic while the command
// records, lit with a progress glyph while it thinks, back to idle with
// the mic when the ended event lands.
func TestVoiceEntryFollowsStates(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	s := newTestShell(t)
	s.setVoiceEntryShown(true)
	tv := s.railTabView()
	icon := func() string {
		t.Helper()
		btn := tv.HeaderButton(s.voiceEntryIdx)
		if btn == nil {
			t.Fatal("the Voice entry's button is gone")
		}
		return btn.IconName
	}

	s.voiceEvent(voicecmd.Event{State: voicecmd.Listening})
	if !voiceEntryLit(t, s) {
		t.Error("the entry is not lit while listening")
	}
	if got := icon(); got != voiceEntryIcon {
		t.Errorf("listening icon = %q, want %q", got, voiceEntryIcon)
	}

	s.voiceEvent(voicecmd.Event{State: voicecmd.Thinking, Heard: "make the button big"})
	if !voiceEntryLit(t, s) {
		t.Error("the entry is not lit while thinking")
	}
	if got := icon(); got == voiceEntryIcon {
		t.Error("the thinking icon is still the mic")
	}

	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "edits", Said: "Made the button big."})
	if voiceEntryLit(t, s) {
		t.Error("the entry is still lit after the command ended")
	}
	if got := icon(); got != voiceEntryIcon {
		t.Errorf("ended icon = %q, want %q", got, voiceEntryIcon)
	}
}

// countVoiceToasts counts the toasts showing on the voice list.
func countVoiceToasts(t *testing.T, s *MainPage) int {
	t.Helper()
	host, ok := core.FindByID(s, "voice-toasts.stack").(*inputs.Container)
	if !ok || host == nil {
		t.Fatal("voice-toasts stack host not found")
	}
	n := 0
	for _, ch := range host.Children() {
		if _, ok := ch.(*inputs.Notice); ok {
			n++
		}
	}
	return n
}

// The recording events post the heard caption and then the outcome
// caption — one visible at a time, the edits outcome carrying Undo.
func TestVoiceToastShowsHeardAndSaid(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	s := newTestShell(t)

	s.voiceEvent(voicecmd.Event{State: voicecmd.Listening})
	if n := voiceToast(t, s); n != nil {
		t.Errorf("listening posted a toast: %q", n.Body)
	}

	s.voiceEvent(voicecmd.Event{State: voicecmd.Thinking, Heard: "make the button big"})
	if got := voiceToastBody(t, s); got != "Heard: make the button big" {
		t.Errorf("heard toast = %q, want %q", got, "Heard: make the button big")
	}
	if n := voiceToast(t, s); n != nil && n.ActionLabel != "" {
		t.Errorf("heard toast action = %q, want none", n.ActionLabel)
	}
	if c := countVoiceToasts(t, s); c != 1 {
		t.Errorf("showing toasts = %d, want 1", c)
	}

	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "edits", Said: "Made the button big."})
	if got := voiceToastBody(t, s); got != "Made the button big." {
		t.Errorf("outcome toast = %q, want %q", got, "Made the button big.")
	}
	if n := voiceToast(t, s); n != nil && n.ActionLabel != "Undo" {
		t.Errorf("outcome toast action = %q, want Undo", n.ActionLabel)
	}
	if c := countVoiceToasts(t, s); c != 1 {
		t.Errorf("showing toasts = %d, want 1 — the heard toast must be gone", c)
	}
}

// Undo on the toast runs the voice edit back: the document returns to its
// pre-edit state and the undo's own mutation retires the toast. A canvas
// edit made after the toast was posted retires it too — Undo can never
// undo something else.
func TestVoiceToastUndoUndoes(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	s := newTestShell(t)
	d := designerOf(t, s)
	canvas := d.ActiveCanvas()
	if canvas == nil {
		t.Fatal("the booted shell holds no canvas")
	}
	surf := d.VoiceSurface()
	if surf == nil {
		t.Fatal("the designer holds no voice surface")
	}
	before, err := json.Marshal(canvas.Doc().Root)
	if err != nil {
		t.Fatalf("marshalling the document: %v", err)
	}
	if _, err := surf.Apply([]canvasedit.Edit{
		{Op: canvasedit.OpInsert, Widget: "Button", Parent: "root", Index: 0},
	}, "Voice: make the button big"); err != nil {
		t.Fatalf("applying the voice edit: %v", err)
	}
	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "edits", Said: "Made the button big."})
	if got := voiceToastBody(t, s); got != "Made the button big." {
		t.Fatalf("toast = %q, want the outcome caption", got)
	}

	disp := dispatch.NewDispatcher()
	prev := dispatch.SetActiveDispatcher(disp)
	defer dispatch.SetActiveDispatcher(prev)
	disp.SetFocus(core.Widget(canvas))

	s.voiceToastTapped(inputs.RowActivated{Key: inputs.RowKey(s.voiceToastKey)})
	after, err := json.Marshal(canvas.Doc().Root)
	if err != nil {
		t.Fatalf("marshalling the document after the undo: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Error("the document did not return to its pre-edit state")
	}
	if n := voiceToast(t, s); n != nil {
		t.Errorf("the Undo toast survived its own undo: %q", n.Body)
	}

	// A canvas edit after a post retires the toast without an undo.
	if _, err := surf.Apply([]canvasedit.Edit{
		{Op: canvasedit.OpInsert, Widget: "Label", Parent: "root", Index: 0},
	}, "Voice: add a label"); err != nil {
		t.Fatalf("applying the second voice edit: %v", err)
	}
	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "edits", Said: "Added a label."})
	if got := voiceToastBody(t, s); got != "Added a label." {
		t.Fatalf("toast = %q, want the second outcome caption", got)
	}
	if _, err := canvas.ApplyEdits([]canvasedit.Edit{
		{Op: canvasedit.OpInsert, Widget: "Label", Parent: "root", Index: 1},
	}, "hand"); err != nil {
		t.Fatalf("applying the hand edit: %v", err)
	}
	if n := voiceToast(t, s); n != nil {
		t.Errorf("the toast survived a later canvas edit: %q", n.Body)
	}
}

// The ended kinds post the table's text: no_fit and unclear carry the
// sentence the controller said, chat carries Sent to the chat. with an
// Open action, and an error carries its own text at error severity with
// no action.
func TestVoiceToastKinds(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	s := newTestShell(t)
	cases := []struct {
		name   string
		ev     voicecmd.Event
		body   string
		action string
	}{
		{
			"no_fit",
			voicecmd.Event{State: voicecmd.Idle, Kind: "no_fit", Said: "That look will not fit here."},
			"That look will not fit here.", "",
		},
		{
			"unclear",
			voicecmd.Event{State: voicecmd.Idle, Kind: "unclear", Said: "Which button?"},
			"Which button?", "",
		},
		{
			"chat",
			voicecmd.Event{State: voicecmd.Idle, Kind: "chat", Said: "Sent to the chat."},
			"Sent to the chat.", "Open",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s.voiceEvent(tc.ev)
			n := voiceToast(t, s)
			if n == nil {
				t.Fatal("no toast posted")
			}
			if n.Body != tc.body {
				t.Errorf("toast = %q, want %q", n.Body, tc.body)
			}
			if n.ActionLabel != tc.action {
				t.Errorf("action = %q, want %q", n.ActionLabel, tc.action)
			}
		})
	}
	t.Run("error", func(t *testing.T) {
		s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Err: errors.New("ears down")})
		n := voiceToast(t, s)
		if n == nil {
			t.Fatal("no toast posted")
		}
		if n.Body != "Voice: ears down" {
			t.Errorf("toast = %q, want %q", n.Body, "Voice: ears down")
		}
		if n.ActionLabel != "" {
			t.Errorf("action = %q, want none", n.ActionLabel)
		}
		if n.Severity != inputs.NoticeError {
			t.Errorf("severity = %v, want error", n.Severity)
		}
	})
}

// Clicking the entry toggles the history popover beside the rail: the
// empty-state caption while the project has no voice session, the
// session's chat panel once it has one.
func TestVoiceHistoryPopover(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	s := newTestShell(t)
	t.Cleanup(func() {
		if s.voiceHistoryPanel != nil {
			s.voiceHistoryPanel.Close()
		}
	})
	s.setVoiceEntryShown(true)
	btn := s.railTabView().HeaderButton(s.voiceEntryIdx)
	if btn == nil {
		t.Fatal("the Voice entry's button is gone")
	}

	btn.TriggerClick()
	if !s.voiceHistoryOpen || s.voiceHistory == nil {
		t.Fatal("the click opened no history popover")
	}
	if s.voiceHistory.Placement != inputs.PopoverEnd {
		t.Errorf("placement = %v, want PopoverEnd", s.voiceHistory.Placement)
	}
	if !s.voiceHistory.Fixed {
		t.Error("the popover is not Fixed")
	}
	lbl, ok := s.voiceHistory.Content().(*inputs.Label)
	if !ok {
		t.Fatalf("the popover content is %T, want the empty-state label", s.voiceHistory.Content())
	}
	if lbl != s.voiceEmptyLabel {
		t.Error("the popover content is not the empty-state label")
	}
	if lbl.Text != voiceEmptyHistory {
		t.Errorf("empty state = %q, want %q", lbl.Text, voiceEmptyHistory)
	}

	btn.TriggerClick()
	if s.voiceHistoryOpen {
		t.Error("the second click did not close the popover")
	}

	// With a session id the popover holds the session's chat panel.
	yes := true
	s.voiceHistoryPanel.SetPresenceOverride(&yes)
	s.voiceSessionProbe = func() string { return "t-voice" }
	btn.TriggerClick()
	if !s.voiceHistoryOpen {
		t.Fatal("the popover did not reopen")
	}
	if got := s.voiceHistoryPanel.TicketID(); got != "t-voice" {
		t.Errorf("panel TicketID = %q, want t-voice", got)
	}
	if s.voiceHistory.Placement != inputs.PopoverEnd {
		t.Errorf("session placement = %v, want PopoverEnd", s.voiceHistory.Placement)
	}
	if got := s.voiceHistory.Content(); got != core.Widget(s.voiceHistoryPanel) {
		t.Errorf("the popover content is %T, want the chat panel", got)
	}

	btn.TriggerClick()
	if s.voiceHistoryOpen {
		t.Error("the popover did not close on the final click")
	}
}

// Controller events no longer write the status line: the rail entry and
// the toast list carry the voice surface, and the status line keeps
// whatever it said before.
func TestStatusLineIgnoresVoice(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	s := newTestShell(t)
	pumpFrames(t, s, 5)
	base := statusText(t, s)

	s.voiceEvent(voicecmd.Event{State: voicecmd.Listening})
	s.voiceEvent(voicecmd.Event{State: voicecmd.Thinking, Heard: "make the button big"})
	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "edits", Said: "Made the button big."})
	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Err: errors.New("ears down")})
	pumpFrames(t, s, 10)

	if got := statusText(t, s); got != base {
		t.Errorf("status line = %q after voice events, want it unchanged at %q", got, base)
	}
}