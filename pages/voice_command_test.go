package pages

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/canvasedit"
	"example.com/garnish/app/chatclient"
	"example.com/garnish/app/voice"
	"example.com/garnish/app/voicecmd"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// statusText reads the shell status line's text.
func statusText(t *testing.T, s *MainPage) string {
	t.Helper()
	lbl, ok := core.FindByID(s, "main-status").(*inputs.Label)
	if !ok || lbl == nil {
		t.Fatal("main-status label not found")
	}
	return lbl.Text
}

// pumpUntil pumps shell frames until pred holds, failing the test on a
// generous deadline: the controller publishes through RunOnUI, so every
// status change lands on an Update.
func pumpUntil(t *testing.T, s *MainPage, pred func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !pred() {
		s.Update()
		if time.Now().After(deadline) {
			t.Fatal("timed out pumping the shell waiting for the voice status line")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// voiceMic returns the top bar's mic button.
func voiceMic(t *testing.T, s *MainPage) *inputs.Button {
	t.Helper()
	btn, ok := core.FindByID(s, topBarMicID).(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("topbar-voice-mic button not found")
	}
	return btn
}

// voiceMicLit reports whether the top bar's mic wears the checked
// (listening) treatment.
func voiceMicLit(t *testing.T, s *MainPage) bool {
	t.Helper()
	return voiceMic(t, s).Checked()
}

// voiceCaptionBody reads the bar caption's showing text, "" when no
// caption shows — a retired caption hides and clears its text.
func voiceCaptionBody(t *testing.T, s *MainPage) string {
	t.Helper()
	lbl, ok := core.FindByID(s, topBarCaptionID).(*inputs.Label)
	if !ok || lbl == nil {
		t.Fatal("topbar-voice-caption label not found")
	}
	if !lbl.IsVisible() {
		return ""
	}
	return lbl.Text
}

// voiceUndoShown reports whether the bar's Undo button shows — only an
// outcome caption carrying a voice edit wears one.
func voiceUndoShown(t *testing.T, s *MainPage) bool {
	t.Helper()
	btn, ok := core.FindByID(s, topBarUndoID).(*inputs.Button)
	if !ok || btn == nil {
		t.Fatal("topbar-voice-undo button not found")
	}
	return btn.IsVisible()
}

// voiceHotkeyCallbacks returns the fake hotkey's registered callbacks.
func voiceHotkeyCallbacks(t *testing.T, hk *fakeHotkey) (onDown, onUp func()) {
	t.Helper()
	hk.mu.Lock()
	defer hk.mu.Unlock()
	if hk.onDown == nil || hk.onUp == nil {
		t.Fatal("the voice hotkey was never started")
	}
	return hk.onDown, hk.onUp
}

// pressVoiceHotkey runs one hold-and-release on the callbacks' own
// goroutine — the controller's publishes block on RunOnUI until the test
// pumps them — and pumps until both callbacks have run.
func pressVoiceHotkey(t *testing.T, s *MainPage, hk *fakeHotkey, hold time.Duration) {
	t.Helper()
	onDown, onUp := voiceHotkeyCallbacks(t, hk)
	done := make(chan struct{})
	go func() {
		defer close(done)
		onDown()
		time.Sleep(hold)
		onUp()
	}()
	pumpUntil(t, s, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
}

// fakeRecorder hands the controller canned WAV bytes and counts its starts.
type fakeRecorder struct {
	wav    []byte
	starts atomic.Int32
}

func (f *fakeRecorder) Start() error          { f.starts.Add(1); return nil }
func (f *fakeRecorder) Stop() ([]byte, error) { return f.wav, nil }

// fakeTranscriber transcribes every recording to one fixed text.
func fakeTranscriber(text string) voicecmd.TranscribeFunc {
	return func(ctx context.Context, wav []byte) (voice.Transcript, error) {
		return voice.Transcript{Text: text}, nil
	}
}

// fakeAsk answers every question with one fixed JSON object. When gate is
// set, each ask blocks until the gate closes first.
type fakeAsk struct {
	mu      sync.Mutex
	tools   []string
	prompts []string
	answer  string
	gate    chan struct{}
}

func (f *fakeAsk) fn(ctx context.Context, tool, system, prompt string, schema map[string]any) (json.RawMessage, error) {
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tools = append(f.tools, tool)
	f.prompts = append(f.prompts, prompt)
	return json.RawMessage(f.answer), nil
}

func (f *fakeAsk) counts() (tools, prompts int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.tools), len(f.prompts)
}

// fakeChatLog keeps what the controller said and did in memory.
type fakeChatLog struct {
	mu       sync.Mutex
	ticketID string
	sent     []string
	noted    [][]chatclient.NoteRow
}

func (f *fakeChatLog) TicketID(ctx context.Context) (string, error) {
	if f.ticketID == "" {
		return "", errors.New("no session")
	}
	return f.ticketID, nil
}
func (f *fakeChatLog) Reopen(ctx context.Context) (string, error) {
	f.ticketID = "t-new"
	return f.ticketID, nil
}
func (f *fakeChatLog) Note(ctx context.Context, ticketID string, rows []chatclient.NoteRow) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.noted = append(f.noted, rows)
	return nil
}
func (f *fakeChatLog) Send(ctx context.Context, ticketID, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, text)
	return nil
}

// fakeSurface is a surface with nothing under any point.
type fakeSurface struct {
	mu      sync.Mutex
	applied [][]canvasedit.Edit
	labels  []string
	offered []string
}

func (f *fakeSurface) TargetAt(x, y int) (voicecmd.Target, bool) { return voicecmd.Target{}, false }
func (f *fakeSurface) Selected() (voicecmd.Target, bool)         { return voicecmd.Target{}, false }
func (f *fakeSurface) Outline() string                           { return "(fake outline)" }
func (f *fakeSurface) Catalog(types []string) string             { return "(fake catalog)" }
func (f *fakeSurface) Apply(edits []canvasedit.Edit, label string) (canvasedit.Applied, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applied = append(f.applied, edits)
	f.labels = append(f.labels, label)
	return canvasedit.Applied{Nodes: []string{"fake"}}, nil
}
func (f *fakeSurface) OfferVariant(nodeID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.offered = append(f.offered, nodeID)
}

func (f *fakeSurface) last() (edits []canvasedit.Edit, label string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.applied) == 0 {
		return nil, ""
	}
	return f.applied[len(f.applied)-1], f.labels[len(f.labels)-1]
}

// The hotkey's hold drives the controller: the question is asked once, a
// chat answer reaches the session, and nothing is filed as a ticket — the
// fake server sees no new request.
func TestVoiceHotkeyDrivesController(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	omni := newFakeOmni(t, "")
	signedInSettings(t, omni)
	hk := &fakeHotkey{}

	rec := &fakeRecorder{wav: []byte("RIFFfake")}
	ask := &fakeAsk{answer: `{"kind":"chat","say":"Done."}`}
	chat := &fakeChatLog{ticketID: "t-1"}
	var surf voicecmd.Surface = &fakeSurface{}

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
	applyPresence(s)
	// The watcher's own probe goroutine can record the flip first and post
	// its delivery after our PollNow saw no change: pump until the delivery
	// that starts the hotkey has landed, then pin that it started once.
	pumpUntil(t, s, func() bool {
		starts, _ := hk.counts()
		return starts >= 1
	})
	if starts, _ := hk.counts(); starts != 1 {
		t.Fatalf("hotkey started %d times, want 1", starts)
	}

	// Let any boot-time load land, then pin the server's traffic: the
	// command's seams are all fake, so nothing may reach omni.
	before := settlePluginCalls(s, omni)
	mutationsBefore := omni.mutations()

	pressVoiceHotkey(t, s, hk, 350*time.Millisecond)
	pumpUntil(t, s, func() bool { return voiceCaptionBody(t, s) == "Sent to the chat." })

	if tools, prompts := ask.counts(); tools != 1 || prompts != 1 {
		t.Errorf("ask called %d times with %d prompts, want 1 and 1", tools, prompts)
	}
	chat.mu.Lock()
	sent := append([]string(nil), chat.sent...)
	chat.mu.Unlock()
	if len(sent) != 1 {
		t.Fatalf("chat sends = %d, want 1", len(sent))
	}
	if after := settlePluginCalls(s, omni); after != before {
		t.Errorf("%d new mci handler calls during the command, want 0", after-before)
	}
	if got := omni.mutations(); got != mutationsBefore {
		t.Errorf("%d GraphQL mutations during the command, want 0 (no ticket was filed)", got-mutationsBefore)
	}
}

// The bar surface follows the controller's events: the mic lights while
// the command records, the outcome arrives as a caption — the edits kind
// carrying its Undo button — and the failure when the recording cannot be
// transcribed.
func TestVoiceSurfaceFollowsEvents(t *testing.T) {
	fake := &fakePresenceCheck{}
	installFakePresence(t, fake)
	omni := newFakeOmni(t, "")
	signedInSettings(t, omni)
	hk := &fakeHotkey{}

	var failed atomic.Bool
	transcribe := func(ctx context.Context, wav []byte) (voice.Transcript, error) {
		if failed.Load() {
			return voice.Transcript{}, errors.New("ears down")
		}
		return voice.Transcript{Text: "make the button big"}, nil
	}
	gate := make(chan struct{})
	ask := &fakeAsk{
		answer: `{"kind":"edits","say":"Made the button big.","edits":[{"op":"insert","widget":"Button","parent":"root","index":0}]}`,
		gate:   gate,
	}
	surf := &fakeSurface{}
	chat := &fakeChatLog{ticketID: "t-1"}

	s := newTestShell(t)
	installFakeHotkey(s, hk)
	s.voiceSeams = voiceCmdSeams{
		Recorder:   &fakeRecorder{wav: []byte("RIFFfake")},
		Transcribe: transcribe,
		Ask:        ask.fn,
		Chat:       chat,
		Surface:    func() voicecmd.Surface { return surf },
		Supported:  func() bool { return true },
	}
	// Presence is gained once the seams are in place — see
	// TestVoiceHotkeyDrivesController for why the flip cannot happen at boot.
	fake.present.Store(true)
	applyPresence(s)
	pumpUntil(t, s, func() bool {
		starts, _ := hk.counts()
		return starts >= 1
	})
	onDown, onUp := voiceHotkeyCallbacks(t, hk)

	// Hold: the mic wears the listening treatment.
	go func() { onDown(); time.Sleep(350 * time.Millisecond); onUp() }()
	pumpUntil(t, s, func() bool { return voiceMicLit(t, s) })

	// Release: the recording is transcribed and the heard caption lands on
	// the bar while the answer is still held at the gate.
	pumpUntil(t, s, func() bool { return voiceCaptionBody(t, s) == "Heard: make the button big" })
	if voiceUndoShown(t, s) {
		t.Error("the heard caption carries an Undo button")
	}
	if !voiceMicLit(t, s) {
		t.Error("the mic is not lit while the command is thinking")
	}

	// The answer lands: the edits apply under a Voice undo label, the
	// history is noted, and the caption carries its Undo button.
	close(gate)
	pumpUntil(t, s, func() bool { return voiceCaptionBody(t, s) == "Made the button big." })
	if !voiceUndoShown(t, s) {
		t.Error("the edits caption carries no Undo button")
	}
	edits, label := surf.last()
	if len(edits) != 1 || edits[0].Op != canvasedit.OpInsert {
		t.Fatalf("applied edits = %+v, want one insert", edits)
	}
	if label != "Voice: make the button big" {
		t.Errorf("undo label = %q, want %q", label, "Voice: make the button big")
	}
	chat.mu.Lock()
	noted := append([][]chatclient.NoteRow(nil), chat.noted...)
	chat.mu.Unlock()
	if len(noted) != 1 || len(noted[0]) != 2 {
		t.Fatalf("noted history = %d rows in %d calls, want 2 rows in 1 call", len(noted), len(noted))
	}

	// A recording that cannot be transcribed ends on the failure caption:
	// the error's own text, prefixed. Let the previous command's goroutine
	// return to Idle first.
	for i := 0; i < 10; i++ {
		s.Update()
		time.Sleep(10 * time.Millisecond)
	}
	failed.Store(true)
	go func() { onDown(); time.Sleep(350 * time.Millisecond); onUp() }()
	pumpUntil(t, s, func() bool { return voiceCaptionBody(t, s) == "Voice: ears down" })
}
