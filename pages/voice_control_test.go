package pages

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/canvasedit"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/session"
	"example.com/garnish/app/voicecmd"
	"example.com/garnish/internal/testconfig"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
)

// The voice control on the bar, one part after the other in one shell: a shell is dear, and
// each part begins with a bar that shows no mic, no caption and no toast.
func TestVoiceOnTheBar(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	s := newTestShell(t)
	t.Run("MicHiddenWithoutController", func(t *testing.T) { voiceMicHiddenWithoutController(t, s, fake) })
	for _, part := range []struct {
		name string
		test func(*testing.T, *MainPage)
	}{
		{"MicFollowsStates", voiceMicFollowsStates},
		{"CaptionShowsHeardAndSaid", voiceCaptionShowsHeardAndSaid},
		{"CaptionUndoUndoes", voiceCaptionUndoUndoes},
		{"CaptionKinds", voiceCaptionKinds},
		{"ErrorIsAToast", voiceErrorIsAToast},
		{"HistoryPopover", voiceHistoryPopover},
		{"EventsKeepShellToastsUntouched", voiceEventsKeepShellToastsUntouched},
	} {
		s.setVoiceMicShown(false)
		s.voiceEvent(voicecmd.Event{State: voicecmd.Listening}) // retires what is there
		s.voiceEvent(voicecmd.Event{State: voicecmd.Idle})
		pumpFrames(t, s, 5)
		if got := voiceCaptionBody(t, s); got != "" || voiceMicLit(t, s) || len(mainToasts(t, s)) > 0 {
			t.Fatalf("before %s the bar shows %q, lit %v, %d toasts", part.name, got, voiceMicLit(t, s), len(mainToasts(t, s)))
		}
		t.Run(part.name, func(t *testing.T) { part.test(t, s) })
	}
}

// The mic lives and dies with the controller: hidden while no controller
// exists, shown once presence builds one, hidden again when presence takes
// it away.
func voiceMicHiddenWithoutController(t *testing.T, s *MainPage, fake *fakePresenceCheck) {
	mic := voiceMic(t, s)
	if s.voiceCtrl != nil {
		t.Error("a voice controller exists without presence")
	}
	if mic.IsVisible() {
		t.Error("the mic is visible without a controller")
	}

	installFakeHotkey(s, &fakeHotkey{})
	fake.present.Store(true)
	applyPresence(s)
	if s.voiceCtrl == nil {
		t.Fatal("presence built no voice controller")
	}
	if !mic.IsVisible() {
		t.Error("the mic is still hidden with a controller")
	}

	fake.present.Store(false)
	applyPresence(s)
	if s.voiceCtrl != nil {
		t.Error("the controller survived the presence loss")
	}
	if mic.IsVisible() {
		t.Error("the mic is still visible without a controller")
	}
}

// The mic follows the state table: checked with the mic glyph while the
// command records, checked with a progress glyph while it thinks, back to
// idle with the mic when the ended event lands.
func voiceMicFollowsStates(t *testing.T, s *MainPage) {
	s.setVoiceMicShown(true)
	icon := func() string {
		t.Helper()
		return voiceMic(t, s).IconName
	}

	s.voiceEvent(voicecmd.Event{State: voicecmd.Listening})
	if !voiceMicLit(t, s) {
		t.Error("the mic is not lit while listening")
	}
	if got := icon(); got != voiceMicIcon {
		t.Errorf("listening icon = %q, want %q", got, voiceMicIcon)
	}

	s.voiceEvent(voicecmd.Event{State: voicecmd.Thinking, Heard: "make the button big"})
	if !voiceMicLit(t, s) {
		t.Error("the mic is not lit while thinking")
	}
	if got := icon(); got == voiceMicIcon {
		t.Error("the thinking icon is still the mic")
	}

	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "edits", Said: "Made the button big."})
	if voiceMicLit(t, s) {
		t.Error("the mic is still lit after the command ended")
	}
	if got := icon(); got != voiceMicIcon {
		t.Errorf("ended icon = %q, want %q", got, voiceMicIcon)
	}
}

// The recording events post the heard caption and then the outcome
// caption — one showing at a time, the edits outcome carrying its Undo
// button.
func voiceCaptionShowsHeardAndSaid(t *testing.T, s *MainPage) {
	s.voiceCaptionTTL = time.Hour

	s.voiceEvent(voicecmd.Event{State: voicecmd.Listening})
	if got := voiceCaptionBody(t, s); got != "" {
		t.Errorf("listening posted a caption: %q", got)
	}

	s.voiceEvent(voicecmd.Event{State: voicecmd.Thinking, Heard: "make the button big"})
	if got := voiceCaptionBody(t, s); got != "Heard: make the button big" {
		t.Errorf("heard caption = %q, want %q", got, "Heard: make the button big")
	}
	if voiceUndoShown(t, s) {
		t.Error("the heard caption carries an Undo button")
	}

	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "edits", Said: "Made the button big."})
	if got := voiceCaptionBody(t, s); got != "Made the button big." {
		t.Errorf("outcome caption = %q, want %q", got, "Made the button big.")
	}
	if !voiceUndoShown(t, s) {
		t.Error("the outcome caption carries no Undo button")
	}
}

// Undo on the caption runs the voice edit back: the document returns to
// its pre-edit state and the undo's own mutation retires the caption. A
// canvas edit made after the caption was posted retires it too — Undo can
// never undo something else.
func voiceCaptionUndoUndoes(t *testing.T, s *MainPage) {
	s.voiceCaptionTTL = time.Hour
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
	if got := voiceCaptionBody(t, s); got != "Made the button big." {
		t.Fatalf("caption = %q, want the outcome caption", got)
	}
	if !voiceUndoShown(t, s) {
		t.Fatal("the outcome caption carries no Undo button")
	}

	disp := dispatch.NewDispatcher()
	prev := dispatch.SetActiveDispatcher(disp)
	defer dispatch.SetActiveDispatcher(prev)
	disp.SetFocus(core.Widget(canvas))

	s.voiceUndoTapped()
	after, err := json.Marshal(canvas.Doc().Root)
	if err != nil {
		t.Fatalf("marshalling the document after the undo: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Error("the document did not return to its pre-edit state")
	}
	if got := voiceCaptionBody(t, s); got != "" {
		t.Errorf("the caption survived its own undo: %q", got)
	}
	if voiceUndoShown(t, s) {
		t.Error("the Undo button survived its own undo")
	}

	// A canvas edit after a post retires the caption without an undo.
	if _, err := surf.Apply([]canvasedit.Edit{
		{Op: canvasedit.OpInsert, Widget: "Label", Parent: "root", Index: 0},
	}, "Voice: add a label"); err != nil {
		t.Fatalf("applying the second voice edit: %v", err)
	}
	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "edits", Said: "Added a label."})
	if got := voiceCaptionBody(t, s); got != "Added a label." {
		t.Fatalf("caption = %q, want the second outcome caption", got)
	}
	if _, err := canvas.ApplyEdits([]canvasedit.Edit{
		{Op: canvasedit.OpInsert, Widget: "Label", Parent: "root", Index: 1},
	}, "hand"); err != nil {
		t.Fatalf("applying the hand edit: %v", err)
	}
	if got := voiceCaptionBody(t, s); got != "" {
		t.Errorf("the caption survived a later canvas edit: %q", got)
	}
}

// The ended kinds post the table's text: no_fit and unclear carry the
// sentence the controller said, and chat carries Sent to the chat. None of them carries an action — the Undo
// button belongs to the edits kind alone, and history is a mic click.
func voiceCaptionKinds(t *testing.T, s *MainPage) {
	s.voiceCaptionTTL = time.Hour
	cases := []struct {
		name string
		ev   voicecmd.Event
		body string
	}{
		{
			"no_fit",
			voicecmd.Event{State: voicecmd.Idle, Kind: "no_fit", Said: "That look will not fit here."},
			"That look will not fit here.",
		},
		{
			"unclear",
			voicecmd.Event{State: voicecmd.Idle, Kind: "unclear", Said: "Which button?"},
			"Which button?",
		},
		{
			"chat",
			voicecmd.Event{State: voicecmd.Idle, Kind: "chat", Said: "Sent to the chat."},
			"Sent to the chat.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s.voiceEvent(tc.ev)
			if got := voiceCaptionBody(t, s); got != tc.body {
				t.Errorf("caption = %q, want %q", got, tc.body)
			}
			if voiceUndoShown(t, s) {
				t.Error("the caption carries an Undo button")
			}
		})
	}
}

// A failed command is an error toast and leaves nothing on the bar, so a long
// error never pushes the bar's layout around. It stays until closed, and the
// next recording takes it away.
func voiceErrorIsAToast(t *testing.T, s *MainPage) {
	s.voiceCaptionTTL = time.Hour
	s.setVoiceMicShown(true)
	pumpFrames(t, s, 5)

	s.voiceEvent(voicecmd.Event{State: voicecmd.Thinking, Heard: "make the button big"})
	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Err: errors.New("voice: ears down")})
	pumpFrames(t, s, 5)

	if got := voiceCaptionBody(t, s); got != "" {
		t.Errorf("caption after an error = %q, want none", got)
	}
	if voiceUndoShown(t, s) {
		t.Error("an error shows the Undo button")
	}
	got := mainToasts(t, s)
	if len(got) != 1 || got[0].Body != "Voice: ears down" || got[0].Severity != inputs.NoticeError {
		t.Fatalf("toasts after an error = %+v, want one error saying %q", got, "Voice: ears down")
	}

	s.voiceEvent(voicecmd.Event{State: voicecmd.Listening})
	pumpFrames(t, s, 5)
	if got := mainToasts(t, s); len(got) != 0 {
		t.Errorf("toasts after the next recording started = %+v, want none", got)
	}
}

// Clicking the mic toggles the history popover below the bar: the
// empty-state caption while the project has no voice session, the
// session's chat panel once it has one.
func voiceHistoryPopover(t *testing.T, s *MainPage) {
	t.Cleanup(func() {
		if s.voiceHistoryPanel != nil {
			s.voiceHistoryPanel.Close()
		}
	})
	s.setVoiceMicShown(true)
	btn := voiceMic(t, s)

	btn.TriggerClick()
	if !s.voiceHistoryOpen || s.voiceHistory == nil {
		t.Fatal("the click opened no history popover")
	}
	if s.voiceHistory.Placement != inputs.PopoverBelow {
		t.Errorf("placement = %v, want PopoverBelow", s.voiceHistory.Placement)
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
	if s.voiceHistory.Placement != inputs.PopoverBelow {
		t.Errorf("session placement = %v, want PopoverBelow", s.voiceHistory.Placement)
	}
	if got := s.voiceHistory.Content(); got != core.Widget(s.voiceHistoryPanel) {
		t.Errorf("the popover content is %T, want the chat panel", got)
	}

	btn.TriggerClick()
	if s.voiceHistoryOpen {
		t.Error("the popover did not close on the final click")
	}
}

// A command that works writes nothing to the shell's message surface: the
// bar's mic and caption carry it, and main-toasts keeps whatever it held
// before.
func voiceEventsKeepShellToastsUntouched(t *testing.T, s *MainPage) {
	pumpFrames(t, s, 5)
	s.showNote(notify.Note{Topic: "t", Kind: notify.Info, Text: "before"})

	s.voiceEvent(voicecmd.Event{State: voicecmd.Listening})
	s.voiceEvent(voicecmd.Event{State: voicecmd.Thinking, Heard: "make the button big"})
	s.voiceEvent(voicecmd.Event{State: voicecmd.Idle, Kind: "edits", Said: "Made the button big."})
	pumpFrames(t, s, 10)

	got := mainToasts(t, s)
	if len(got) != 1 || got[0].Body != "before" {
		t.Errorf("toasts after voice events = %+v, want only the pre-existing note", got)
	}
}

// Whoever signs in next does not write into the voice chat of the person before, nor see
// it, also where the session state is not stored. Each person finds their own again.
func TestVoiceChat_IsThePersonsOwn(t *testing.T) {
	testconfig.Redirect(t)
	session.EnablePersistence()
	opened := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/plugin/mci.chat.open" {
			opened++
			_, _ = fmt.Fprintf(w, `{"ticketId":"chat %d of %s"}`, opened, who)
			return
		}
		_, _ = fmt.Fprintf(w, `{"data":{"viewer":{"id":"id of %s","name":""}}}`, who)
	}))
	t.Cleanup(srv.Close)
	seedTestSettings(t, appsettings.Settings{})
	signIn := func(who string) {
		if err := appsettings.Save(appsettings.Settings{ServerURL: srv.URL + "/query", APIKey: who}); err != nil {
			t.Fatal(err)
		}
	}
	s := &MainPage{designer: newTestDesigner(t)}
	chat := &voiceChatLog{s: s}
	is := func(want string) {
		t.Helper()
		if id, err := chat.TicketID(t.Context()); err != nil || id != want {
			t.Errorf("the chat is %q, %v, want %q", id, err, want)
		}
	}
	signIn("ann")
	is("chat 1 of ann")
	signIn("bea")
	is("chat 2 of bea")
	signIn("ann")
	is("chat 1 of ann")

	if got := s.voiceSessionID(); got != "chat 1 of ann" {
		t.Errorf("the history is %q", got)
	}
	chat = &voiceChatLog{s: s} // the app has started again
	is("chat 1 of ann")
	signIn("bea")
	if got := s.voiceSessionID(); got != "" {
		t.Errorf("before it is known who that is, the history is %q", got)
	}
	is("chat 2 of bea")

	forget := func() {
		if err := os.Remove(session.Path()); err != nil {
			t.Fatal(err)
		}
	}
	forget()
	is("chat 3 of bea")
	forget()
	is("chat 3 of bea")
	signIn("ann")
	is("chat 4 of ann")
}
