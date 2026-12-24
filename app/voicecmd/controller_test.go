package voicecmd

import (
	"context"
	"encoding/json"
	"errors"
	"example.com/garnish/internal/testwait"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/canvasedit"
	"example.com/garnish/app/chatclient"
	"example.com/garnish/app/voice"
)

type fakeRecorder struct {
	startErr, stopErr error
	starts, stops     int
}

func (f *fakeRecorder) Start() error {
	f.starts++
	return f.startErr
}

func (f *fakeRecorder) Stop() ([]byte, error) {
	f.stops++
	if f.stopErr != nil {
		return nil, f.stopErr
	}
	return []byte("wav-bytes"), nil
}

type fakeSurface struct {
	targetAt func(x, y int) (Target, bool)
	sel      Target
	hasSel   bool
	outline  string
	catalog  string

	applied  []appliedCall
	applyErr error
	needsVar *canvasedit.ErrNeedsVariant
	offered  []string
}

type appliedCall struct {
	edits []canvasedit.Edit
	label string
}

func (f *fakeSurface) TargetAt(x, y int) (Target, bool) {
	if f.targetAt == nil {
		return Target{}, false
	}
	return f.targetAt(x, y)
}

func (f *fakeSurface) Selected() (Target, bool) { return f.sel, f.hasSel }
func (f *fakeSurface) Outline() string          { return f.outline }

func (f *fakeSurface) Catalog(types []string) string {
	if f.catalog != "" {
		return f.catalog
	}
	return "catalog for " + strings.Join(types, ",")
}

func (f *fakeSurface) Apply(edits []canvasedit.Edit, label string) (canvasedit.Applied, error) {
	f.applied = append(f.applied, appliedCall{edits: edits, label: label})
	if f.needsVar != nil {
		return canvasedit.Applied{}, *f.needsVar
	}
	if f.applyErr != nil {
		return canvasedit.Applied{}, f.applyErr
	}
	return canvasedit.Applied{Nodes: []string{"row2"}, Inserted: []string{"btn9"}}, nil
}

func (f *fakeSurface) OfferVariant(nodeID string) { f.offered = append(f.offered, nodeID) }

type fakeChat struct {
	id       string
	opens    int
	reopens  int
	sent     []string
	sentTo   []string
	notes    []noteCall
	noteFail bool
}

type noteCall struct {
	ticketID string
	rows     []chatclient.NoteRow
}

func (f *fakeChat) TicketID(ctx context.Context) (string, error) {
	if f.id == "" {
		f.opens++
		f.id = "t-1"
	}
	return f.id, nil
}

func (f *fakeChat) Reopen(ctx context.Context) (string, error) {
	f.reopens++
	f.id = fmt.Sprintf("t-%d", f.opens+f.reopens)
	return f.id, nil
}

func (f *fakeChat) Note(ctx context.Context, ticketID string, rows []chatclient.NoteRow) error {
	if f.noteFail {
		f.noteFail = false
		return errors.New("no_such_session: ticket " + ticketID + " is gone")
	}
	f.notes = append(f.notes, noteCall{ticketID: ticketID, rows: rows})
	return nil
}

func (f *fakeChat) Send(ctx context.Context, ticketID, text string) error {
	f.sent = append(f.sent, text)
	f.sentTo = append(f.sentTo, ticketID)
	return nil
}

type fakeClock struct{ t time.Time }

func (f *fakeClock) Now() time.Time          { return f.t }
func (f *fakeClock) Advance(d time.Duration) { f.t = f.t.Add(d) }

type askOutcome struct {
	raw json.RawMessage
	err error
}

func rawAnswer(kind, say string, edits []canvasedit.Edit, node string) json.RawMessage {
	b, err := json.Marshal(Answer{Kind: kind, Say: say, Edits: edits, Node: node})
	if err != nil {
		panic(err)
	}
	return b
}

// harness wires a Controller to fakes and collects its events. Every write
// the pipeline makes to a fake happens before the command's final event is
// appended, so a test that waits for the events may read the fakes.
type harness struct {
	ctrl  *Controller
	rec   *fakeRecorder
	surf  *fakeSurface
	chat  *fakeChat
	clock *fakeClock

	noSurface    bool
	transcript   voice.Transcript
	transcribeEr error
	askQueue     []askOutcome

	mu      sync.Mutex
	events  []Event
	prompts []string
}

func newHarness() *harness {
	h := &harness{
		rec:   &fakeRecorder{},
		chat:  &fakeChat{},
		clock: &fakeClock{t: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)},
		surf: &fakeSurface{
			targetAt: func(x, y int) (Target, bool) {
				return Target{
					NodeID: "row2", Type: "Container", Variant: "Plain",
					ParentID: "row2", ParentType: "Container", Index: 2,
				}, true
			},
			outline: "row2 (Container)",
		},
		transcript: voice.Transcript{
			Text: "put a button here",
			Words: []voice.Word{
				{Text: "put", StartMS: 0, EndMS: 100},
				{Text: "a", StartMS: 100, EndMS: 200},
				{Text: "button", StartMS: 200, EndMS: 400},
				{Text: "here", StartMS: 400, EndMS: 600},
			},
		},
	}
	h.ctrl = NewController(Config{
		Recorder: h.rec,
		Transcribe: func(ctx context.Context, wav []byte) (voice.Transcript, error) {
			if h.transcribeEr != nil {
				return voice.Transcript{}, h.transcribeEr
			}
			return h.transcript, nil
		},
		Ask: func(ctx context.Context, tool, system, prompt string, schema map[string]any) (json.RawMessage, error) {
			h.mu.Lock()
			h.prompts = append(h.prompts, prompt)
			h.mu.Unlock()
			if len(h.askQueue) == 0 {
				return nil, errors.New("harness: no answer queued")
			}
			a := h.askQueue[0]
			h.askQueue = h.askQueue[1:]
			if a.err != nil {
				return nil, a.err
			}
			return a.raw, nil
		},
		Chat:    h.chat,
		Surface: func() Surface { return h.surfaceOrNil() },
		Now:     h.clock.Now,
	})
	h.ctrl.Subscribe(h.onEvent)
	return h
}

func (h *harness) surfaceOrNil() Surface {
	if h.noSurface {
		return nil
	}
	return h.surf
}

func (h *harness) onEvent(ev Event) {
	h.mu.Lock()
	h.events = append(h.events, ev)
	h.mu.Unlock()
}

// speak holds the hotkey for a second with one pointer sample at 500 ms,
// which lands on the middle of the transcript's last word.
func (h *harness) speak() {
	h.ctrl.KeyDown()
	h.clock.Advance(500 * time.Millisecond)
	h.ctrl.AddPointer(10, 10)
	h.clock.Advance(500 * time.Millisecond)
	h.ctrl.KeyUp()
}

func (h *harness) waitEvents(t *testing.T, n int) {
	t.Helper()
	testwait.Until(t, 5*time.Second, fmt.Sprintf("%d events", n), func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.events) >= n
	})
}

func (h *harness) eventSlice() []Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Event(nil), h.events...)
}

func (h *harness) promptSlice() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.prompts...)
}

func statesOf(evs []Event) []State {
	out := make([]State, len(evs))
	for i, ev := range evs {
		out[i] = ev.State
	}
	return out
}

const row2Line = "[1] node row2 (Container, variant Plain); insert position: parent row2 (Container), index 2"

func TestPointingWordsGetMarks(t *testing.T) {
	h := newHarness()
	h.askQueue = []askOutcome{
		{raw: rawAnswer(kindEdits, "Added a button.", []canvasedit.Edit{{Op: canvasedit.OpInsert, Widget: "Button", Parent: "row2", Index: 2}}, "")},
	}
	h.speak()
	h.waitEvents(t, 4)

	prompts := h.promptSlice()
	if len(prompts) != 1 {
		t.Fatalf("asked %d times, want 1", len(prompts))
	}
	if !strings.Contains(prompts[0], "Command: put a button here[1]") {
		t.Errorf("command line not marked:\n%s", prompts[0])
	}
	if !strings.Contains(prompts[0], row2Line) {
		t.Errorf("mark line missing:\n%s", prompts[0])
	}
	evs := h.eventSlice()
	last := evs[len(evs)-1]
	if last.Kind != kindEdits || last.Said != "Added a button." {
		t.Errorf("final event = %+v, want kind edits said %q", last, "Added a button.")
	}
}

func TestNoMarkOffSurfaceOrTooFar(t *testing.T) {
	t.Run("too far in time", func(t *testing.T) {
		h := newHarness()
		h.transcript = voice.Transcript{
			Text: "put a button here",
			Words: []voice.Word{
				{Text: "put", StartMS: 0, EndMS: 100},
				{Text: "a", StartMS: 100, EndMS: 200},
				{Text: "button", StartMS: 200, EndMS: 400},
				{Text: "here", StartMS: 600, EndMS: 800},
			},
		}
		h.askQueue = []askOutcome{{raw: rawAnswer(kindUnclear, "Which one?", nil, "")}}
		h.ctrl.KeyDown()
		h.ctrl.AddPointer(10, 10) // ms 0; "here" is mid 700, far past the radius
		h.clock.Advance(500 * time.Millisecond)
		h.ctrl.KeyUp()
		h.waitEvents(t, 4)

		prompt := h.promptSlice()[0]
		if strings.Contains(prompt, "[1]") {
			t.Errorf("a far sample marked the word:\n%s", prompt)
		}
		if !strings.Contains(prompt, "Command: put a button here\n") {
			t.Errorf("command line changed:\n%s", prompt)
		}
	})
	t.Run("off the surface", func(t *testing.T) {
		h := newHarness()
		h.surf.targetAt = func(x, y int) (Target, bool) { return Target{}, false }
		h.askQueue = []askOutcome{{raw: rawAnswer(kindUnclear, "Which one?", nil, "")}}
		h.speak()
		h.waitEvents(t, 4)

		prompt := h.promptSlice()[0]
		if strings.Contains(prompt, "[1]") {
			t.Errorf("an off-surface sample marked the word:\n%s", prompt)
		}
		if !strings.Contains(prompt, "Pointer at release: not on the page") {
			t.Errorf("release not reported as off the page:\n%s", prompt)
		}
	})
}

func TestSameTargetReusesMark(t *testing.T) {
	h := newHarness()
	h.transcript = voice.Transcript{
		Text: "put this here",
		Words: []voice.Word{
			{Text: "put", StartMS: 0, EndMS: 200},
			{Text: "this", StartMS: 0, EndMS: 200},
			{Text: "here", StartMS: 200, EndMS: 400},
		},
	}
	h.askQueue = []askOutcome{{raw: rawAnswer(kindUnclear, "Say again?", nil, "")}}
	h.ctrl.KeyDown()
	h.clock.Advance(100 * time.Millisecond)
	h.ctrl.AddPointer(10, 10) // "this" is mid 100
	h.clock.Advance(200 * time.Millisecond)
	h.ctrl.AddPointer(20, 20) // "here" is mid 300
	h.clock.Advance(200 * time.Millisecond)
	h.ctrl.KeyUp()
	h.waitEvents(t, 4)

	prompt := h.promptSlice()[0]
	if !strings.Contains(prompt, "Command: put this[1] here[1]") {
		t.Errorf("same target did not reuse mark 1:\n%s", prompt)
	}
	if strings.Contains(prompt, "[2]") {
		t.Errorf("a second mark number appeared:\n%s", prompt)
	}
	markLines := 0
	for _, line := range strings.Split(prompt, "\n") {
		if strings.HasPrefix(line, "[1] ") {
			markLines++
		}
	}
	if markLines != 1 {
		t.Errorf("mark [1] has %d lines, want 1:\n%s", markLines, prompt)
	}
}

func TestEditsAreAppliedAndNoted(t *testing.T) {
	h := newHarness()
	edits := []canvasedit.Edit{{Op: canvasedit.OpInsert, Widget: "Button", Parent: "row2", Index: 2}}
	h.askQueue = []askOutcome{{raw: rawAnswer(kindEdits, "Added a button.", edits, "")}}
	h.speak()
	h.waitEvents(t, 4)

	if len(h.surf.applied) != 1 {
		t.Fatalf("applied %d times, want 1", len(h.surf.applied))
	}
	got := h.surf.applied[0]
	if !sameEdits(got.edits, edits) {
		t.Errorf("applied edits = %+v, want %+v", got.edits, edits)
	}
	if !strings.HasPrefix(got.label, "Voice: ") {
		t.Errorf("label = %q, want it to start with %q", got.label, "Voice: ")
	}
	if got.label != "Voice: put a button here" {
		t.Errorf("label = %q, want the transcript after Voice: ", got.label)
	}
	last := h.eventSlice()[3]
	if last.Kind != kindEdits || last.Said != "Added a button." {
		t.Errorf("final event = %+v", last)
	}
	if len(h.chat.notes) != 1 {
		t.Fatalf("noted %d times, want 1", len(h.chat.notes))
	}
	rows := h.chat.notes[0].rows
	if len(rows) != 2 || rows[0].Role != "user" || rows[1].Role != "assistant" {
		t.Fatalf("note rows = %+v, want a user row then an assistant row", rows)
	}
	wantUser := "Command: put a button here[1]\n" + row2Line
	if rows[0].Text != wantUser {
		t.Errorf("user row = %q, want %q", rows[0].Text, wantUser)
	}
	if rows[1].Text != "Added a button." {
		t.Errorf("assistant row = %q, want the said sentence", rows[1].Text)
	}
}

func TestFailedEditsAreAskedAgainOnce(t *testing.T) {
	h := newHarness()
	h.surf.applyErr = errors.New("no such widget btn9")
	edits := []canvasedit.Edit{{Op: canvasedit.OpInsert, Widget: "Btn9", Parent: "row2", Index: 2}}
	h.askQueue = []askOutcome{
		{raw: rawAnswer(kindEdits, "Added btn9.", edits, "")},
		{raw: rawAnswer(kindEdits, "Added btn9.", edits, "")},
	}
	h.speak()
	h.waitEvents(t, 4)

	prompts := h.promptSlice()
	if len(prompts) != 2 {
		t.Fatalf("asked %d times, want exactly 2", len(prompts))
	}
	want := "\nYour last answer could not be applied: no such widget btn9"
	if !strings.HasSuffix(prompts[1], want) {
		t.Errorf("second prompt does not end with the retry line:\n%s", prompts[1])
	}
	if len(h.surf.applied) != 2 {
		t.Errorf("applied %d times, want 2", len(h.surf.applied))
	}
	last := h.eventSlice()[3]
	if last.Err == nil {
		t.Errorf("final event has no Err: %+v", last)
	}
	if last.Kind != "" {
		t.Errorf("final event Kind = %q, want empty on failure", last.Kind)
	}
}

func TestNeedsVariantOffersVariant(t *testing.T) {
	h := newHarness()
	h.surf.needsVar = &canvasedit.ErrNeedsVariant{Node: "row2", Widget: "Button", Field: "Color"}
	h.askQueue = []askOutcome{
		{raw: rawAnswer(kindEdits, "Made it red.", []canvasedit.Edit{{Op: canvasedit.OpSetField, Node: "row2", Field: "Color", Value: "Red"}}, "")},
	}
	h.speak()
	h.waitEvents(t, 4)

	if len(h.prompts) != 1 {
		t.Errorf("asked %d times, want 1 (no second ask)", len(h.prompts))
	}
	if len(h.surf.offered) != 1 || h.surf.offered[0] != "row2" {
		t.Errorf("OfferVariant calls = %v, want [row2]", h.surf.offered)
	}
	last := h.eventSlice()[3]
	if last.Kind != kindNoFit || last.Node != "row2" {
		t.Errorf("final event = %+v, want kind no_fit node row2", last)
	}
	wantSaid := "Made it red. The Variants tab is open on it: duplicate a variant to make that look."
	if last.Said != wantSaid {
		t.Errorf("Said = %q, want %q", last.Said, wantSaid)
	}
	if len(h.chat.notes) != 1 {
		t.Errorf("noted %d times, want 1", len(h.chat.notes))
	}
}

func TestNoFitAnswerOffersVariant(t *testing.T) {
	h := newHarness()
	h.askQueue = []askOutcome{
		{raw: rawAnswer(kindNoFit, "No variant has a red border.", nil, "lbl3")},
	}
	h.speak()
	h.waitEvents(t, 4)

	if len(h.surf.offered) != 1 || h.surf.offered[0] != "lbl3" {
		t.Errorf("OfferVariant calls = %v, want [lbl3]", h.surf.offered)
	}
	last := h.eventSlice()[3]
	if last.Kind != kindNoFit || last.Node != "lbl3" {
		t.Errorf("final event = %+v, want kind no_fit node lbl3", last)
	}
	wantSaid := "No variant has a red border. The Variants tab is open on it: duplicate a variant to make that look."
	if last.Said != wantSaid {
		t.Errorf("Said = %q, want %q", last.Said, wantSaid)
	}
}

func TestUnclearAnswerIsSaid(t *testing.T) {
	h := newHarness()
	h.askQueue = []askOutcome{{raw: rawAnswer(kindUnclear, "Which button did you mean?", nil, "")}}
	h.speak()
	h.waitEvents(t, 4)

	last := h.eventSlice()[3]
	if last.Kind != kindUnclear || last.Said != "Which button did you mean?" {
		t.Errorf("final event = %+v, want kind unclear with the answer's say", last)
	}
	if len(h.chat.notes) != 1 {
		t.Errorf("noted %d times, want 1", len(h.chat.notes))
	}
}

func TestChatAnswerIsSentToSession(t *testing.T) {
	h := newHarness()
	h.askQueue = []askOutcome{{raw: rawAnswer(kindChat, "", nil, "")}}
	h.speak()
	h.waitEvents(t, 4)

	if len(h.chat.sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(h.chat.sent))
	}
	want := "Command: put a button here[1]\n" + row2Line
	if h.chat.sent[0] != want {
		t.Errorf("sent = %q, want %q", h.chat.sent[0], want)
	}
	if len(h.surf.applied) != 0 {
		t.Errorf("applied %d times, want 0", len(h.surf.applied))
	}
	last := h.eventSlice()[3]
	if last.Kind != kindChat || last.Said != "Sent to the chat." {
		t.Errorf("final event = %+v, want kind chat said %q", last, "Sent to the chat.")
	}
	if len(h.chat.notes) != 0 {
		t.Errorf("noted %d times, want 0 for a chat answer", len(h.chat.notes))
	}
}

func TestNoSurfaceGoesToChat(t *testing.T) {
	h := newHarness()
	h.noSurface = true
	h.askQueue = []askOutcome{{raw: rawAnswer(kindEdits, "Should never be asked.", nil, "")}}
	h.speak()
	h.waitEvents(t, 4)

	if len(h.prompts) != 0 {
		t.Errorf("asked %d times with no surface, want 0", len(h.prompts))
	}
	if len(h.chat.sent) != 1 || h.chat.sent[0] != "put a button here" {
		t.Errorf("sent = %v, want the transcript alone", h.chat.sent)
	}
	if len(h.surf.applied) != 0 {
		t.Errorf("applied %d times, want 0", len(h.surf.applied))
	}
	last := h.eventSlice()[3]
	if last.Kind != kindChat || last.Said != "Sent to the chat." {
		t.Errorf("final event = %+v, want kind chat", last)
	}
}

func TestShortTapIsDropped(t *testing.T) {
	h := newHarness()
	h.askQueue = []askOutcome{{raw: rawAnswer(kindEdits, "Never.", nil, "")}}
	h.ctrl.KeyDown()
	h.clock.Advance(100 * time.Millisecond)
	h.ctrl.KeyUp()

	testwait.Stays(t, 20*time.Millisecond, "a short tap not to publish Thinking", func() bool {
		for _, ev := range h.eventSlice() {
			if ev.State == Thinking {
				return false
			}
		}
		return true
	})
	evs := h.eventSlice()
	for _, ev := range evs {
		if ev.State == Thinking {
			t.Fatalf("a 100 ms recording published a Thinking event: %+v", evs)
		}
	}
	if len(evs) != 1 || evs[0].State != Listening {
		t.Fatalf("events = %+v, want only Listening", evs)
	}
	if h.rec.stops != 1 {
		t.Errorf("recorder stopped %d times, want 1", h.rec.stops)
	}
	// The controller is back to Idle: the next press starts a command.
	h.ctrl.KeyDown()
	evs = h.eventSlice()
	if len(evs) != 2 || evs[1].State != Listening {
		t.Fatalf("after the tap the controller is not Idle: %+v", evs)
	}
}

func TestStatesRunListeningThinkingIdle(t *testing.T) {
	h := newHarness()
	h.askQueue = []askOutcome{{raw: rawAnswer(kindEdits, "Added a button.", nil, "")}}
	h.speak()
	h.waitEvents(t, 4)

	evs := h.eventSlice()
	want := []State{Listening, Thinking, Thinking, Idle}
	got := statesOf(evs)
	if len(got) != len(want) {
		t.Fatalf("states = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("states = %v, want %v", got, want)
		}
	}
	if evs[1].Heard != "" {
		t.Errorf("the first Thinking carries Heard %q, want it empty", evs[1].Heard)
	}
	if evs[2].Heard != "put a button here" {
		t.Errorf("the second Thinking carries Heard %q, want the transcript", evs[2].Heard)
	}
}

func TestSessionOpenedOnceAndReopenedWhenGone(t *testing.T) {
	h := newHarness()
	edits := []canvasedit.Edit{{Op: canvasedit.OpInsert, Widget: "Button", Parent: "row2", Index: 2}}
	h.askQueue = []askOutcome{
		{raw: rawAnswer(kindEdits, "One.", edits, "")},
		{raw: rawAnswer(kindEdits, "Two.", edits, "")},
		{raw: rawAnswer(kindEdits, "Three.", edits, "")},
	}

	h.speak()
	h.waitEvents(t, 4)
	if h.chat.opens != 1 {
		t.Fatalf("opened %d sessions, want 1", h.chat.opens)
	}
	if len(h.chat.notes) != 1 || h.chat.notes[0].ticketID != "t-1" {
		t.Fatalf("first note = %+v, want ticket t-1", h.chat.notes)
	}

	h.speak()
	h.waitEvents(t, 8)
	if h.chat.opens != 1 {
		t.Errorf("opened %d sessions after two commands, want 1", h.chat.opens)
	}
	if len(h.chat.notes) != 2 || h.chat.notes[1].ticketID != "t-1" {
		t.Fatalf("second note = %+v, want the same ticket t-1", h.chat.notes)
	}

	h.chat.noteFail = true
	h.speak()
	h.waitEvents(t, 12)
	if h.chat.reopens != 1 {
		t.Errorf("reopened %d sessions, want 1", h.chat.reopens)
	}
	if len(h.chat.notes) != 3 || h.chat.notes[2].ticketID != "t-2" {
		t.Fatalf("third note = %+v, want the reopened ticket t-2", h.chat.notes)
	}
	last := h.eventSlice()[11]
	if last.Err != nil {
		t.Errorf("final event failed after the reopen: %v", last.Err)
	}
	if last.Kind != kindEdits {
		t.Errorf("final event Kind = %q, want edits", last.Kind)
	}
}

func sameEdits(a, b []canvasedit.Edit) bool {
	return reflect.DeepEqual(a, b)
}
