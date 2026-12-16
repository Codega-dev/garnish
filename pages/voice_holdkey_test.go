package pages

import (
	"testing"
	"time"

	"example.com/garnish/app/voicecmd"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
)

// holdKeyStages stages a real dispatcher over the shell with a scripted
// keyboard input and returns F8 press/release helpers: one edge per frame,
// dispatched the way the app's loop delivers it. Nothing is focused, so
// the key bubbles from the root itself — the path every hold key on the
// shell root takes. withMods holds Ctrl across the edge, so the delivered
// event carries a modifier.
func holdKeyStages(t *testing.T, s *MainPage) (press, release func(withMods bool)) {
	t.Helper()
	script := dispatch.NewScriptInput()
	prevInput := dispatch.SetInputSource(script)
	t.Cleanup(func() { dispatch.SetInputSource(prevInput) })
	d := dispatch.NewDispatcher()
	prevDispatcher := dispatch.SetActiveDispatcher(d)
	t.Cleanup(func() { dispatch.SetActiveDispatcher(prevDispatcher) })

	press = func(withMods bool) {
		if withMods {
			script.SetKey(core.KeyControl, true)
		}
		script.SetKey(core.KeyF8, true)
		d.DispatchFrame(s)
		script.NextFrame()
	}
	release = func(withMods bool) {
		script.SetKey(core.KeyF8, false)
		if withMods {
			script.SetKey(core.KeyControl, false)
		}
		d.DispatchFrame(s)
		script.NextFrame()
	}
	return press, release
}

// pumpFrames pumps a few shell frames without a predicate: enough for any
// controller work a stray key event might have started to land, so a
// "nothing happened" assertion cannot pass on timing alone.
func pumpFrames(t *testing.T, s *MainPage, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		s.Update()
		time.Sleep(2 * time.Millisecond)
	}
}

// holdVoice runs one F8 hold past minHold and releases it.
func holdVoice(t *testing.T, s *MainPage, press, release func(bool)) {
	t.Helper()
	press(false)
	time.Sleep(350 * time.Millisecond)
	release(false)
}

// The F8 hold key drives the controller end to end — one recording, one
// question asked, one chat answer delivered — while the system hotkey is
// registered alongside it. A repeat key-down starts nothing more, and F8
// with a modifier does nothing at all.
func TestHoldKeyDrivesController(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	omni := newFakeOmni(t, "")
	signedInSettings(t, omni)
	hk := &fakeHotkey{}

	rec := &fakeRecorder{wav: []byte("RIFFfake")}
	ask := &fakeAsk{answer: `{"kind":"chat","say":"Done."}`}
	chat := &fakeChatLog{ticketID: "t-1"}
	surf := &fakeSurface{}

	s := newTestShell(t)
	installFakeHotkey(s, hk)
	s.voiceSeams = voiceCmdSeams{
		Recorder:   rec,
		Transcribe: fakeTranscriber("insert a button"),
		Ask:        ask.fn,
		Chat:       chat,
		Surface:    func() voicecmd.Surface { return surf },
		Supported:  func() bool { return true },
	}
	// Presence is gained once the seams are in place: the watcher delivers
	// only on change, and a boot probe can record the value before the
	// seams exist — then no delivery ever reaches the shell.
	fake.present.Store(true)
	if !awaitPresence(s, func() bool { return s.voiceCtrl != nil }) {
		t.Fatal("no controller built although mci is present and capture is supported")
	}
	press, release := holdKeyStages(t, s)

	holdVoice(t, s, press, release)
	pumpUntil(t, s, func() bool { return voiceCaptionBody(t, s) == "Sent to the chat." })

	if tools, prompts := ask.counts(); tools != 1 || prompts != 1 {
		t.Errorf("ask called %d times with %d prompts, want 1 and 1", tools, prompts)
	}
	chat.mu.Lock()
	sent := len(chat.sent)
	chat.mu.Unlock()
	if sent != 1 {
		t.Fatalf("chat sends = %d, want 1", sent)
	}
	if starts := rec.starts.Load(); starts != 1 {
		t.Errorf("recorder started %d times, want 1", starts)
	}

	// A repeat key-down starts nothing more: the handler turns it away
	// before the controller ever sees a call.
	s.OnKeyDown(&core.KeyEvent{Key: core.KeyF8, Repeat: true})
	pumpFrames(t, s, 20)
	if starts := rec.starts.Load(); starts != 1 {
		t.Errorf("a repeat key-down started a recording (recorder starts = %d, want 1)", starts)
	}
	if voiceMicLit(t, s) {
		t.Error("a repeat key-down put the mic in listening state")
	}

	// F8 with a modifier does nothing: not a recording, not a hold.
	press(true)
	release(true)
	pumpFrames(t, s, 20)
	if starts := rec.starts.Load(); starts != 1 {
		t.Errorf("modifier+F8 started a recording (recorder starts = %d, want 1)", starts)
	}
	if tools, _ := ask.counts(); tools != 1 {
		t.Errorf("modifier+F8 ran a command (ask called %d times, want 1)", tools)
	}
}

// A platform with no system hotkey — the browser — still gets the
// controller and the F8 hold key: the absence of the hotkey is not an
// error, and the hold key works wherever focus is.
func TestHoldKeyWithoutSystemHotkey(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	omni := newFakeOmni(t, "")
	signedInSettings(t, omni)

	rec := &fakeRecorder{wav: []byte("RIFFfake")}
	ask := &fakeAsk{answer: `{"kind":"chat","say":"Done."}`}
	chat := &fakeChatLog{ticketID: "t-1"}

	s := newTestShell(t)
	s.newVoiceHotkey = func() (voiceHotkey, bool) { return nil, false }
	s.voiceSeams = voiceCmdSeams{
		Recorder:   rec,
		Transcribe: fakeTranscriber("insert a button"),
		Ask:        ask.fn,
		Chat:       chat,
		Surface:    func() voicecmd.Surface { return &fakeSurface{} },
		Supported:  func() bool { return true },
	}
	// Presence is gained once the seams are in place — see
	// TestHoldKeyDrivesController for why the flip cannot happen at boot.
	fake.present.Store(true)
	built := awaitPresence(s, func() bool { return s.voiceCtrl != nil })

	if s.hotkey != nil {
		t.Fatal("a system hotkey registered although the platform has none")
	}
	if !built || s.voiceCtrl == nil {
		t.Fatal("no controller built although mci is present and capture is supported")
	}

	press, release := holdKeyStages(t, s)

	// With no system hotkey the hold still lights the mic: the key the
	// person releases is the in-app F8.
	press(false)
	pumpUntil(t, s, func() bool { return voiceMicLit(t, s) })
	time.Sleep(350 * time.Millisecond)
	release(false)
	pumpUntil(t, s, func() bool { return voiceCaptionBody(t, s) == "Sent to the chat." })

	if starts := rec.starts.Load(); starts != 1 {
		t.Errorf("recorder started %d times, want 1", starts)
	}
	if tools, prompts := ask.counts(); tools != 1 || prompts != 1 {
		t.Errorf("ask called %d times with %d prompts, want 1 and 1", tools, prompts)
	}
	chat.mu.Lock()
	sent := len(chat.sent)
	chat.mu.Unlock()
	if sent != 1 {
		t.Fatalf("chat sends = %d, want 1", sent)
	}
}
