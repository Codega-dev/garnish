package dictation

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/voice"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// rig is a controller with a scripted microphone and a scripted transcriber. ui runs
// what is waiting for the UI goroutine, which here is the test's.
type rig struct {
	*Controller
	t  *testing.T
	ch chan func()

	mu      sync.Mutex
	startOK error
	started int
	stopped int
	answers []answer // the last one stays
	hold    chan struct{}

	events []Event
}

type answer struct {
	text string
	err  error
}

func (r *rig) Start() error { r.mu.Lock(); defer r.mu.Unlock(); r.started++; return r.startOK }
func (r *rig) Stop() ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped++
	return []byte("all"), nil
}

func newRig(t *testing.T, cfg Config, answers ...answer) *rig {
	r := &rig{t: t, ch: make(chan func(), 100), answers: answers}
	cfg.Recorder = r
	cfg.RunOnUI = func(fn func()) { r.ch <- fn }
	cfg.Transcribe = func(ctx context.Context, wav []byte) (string, error) {
		r.mu.Lock()
		a, hold := r.answers[0], r.hold
		if len(r.answers) > 1 {
			r.answers = r.answers[1:]
		}
		r.mu.Unlock()
		if hold != nil {
			<-hold
		}
		return a.text, a.err
	}
	cfg.OnChange = func(e Event) { r.events = append(r.events, e) }
	r.Controller = New(cfg)
	return r
}

// until runs the UI goroutine's work until ok.
func (r *rig) until(what string, ok func() bool) {
	r.t.Helper()
	deadline := time.After(5 * time.Second)
	for !ok() {
		select {
		case fn := <-r.ch:
			fn()
		case <-deadline:
			r.t.Fatalf("it never came to: %s (state %v, events %+v)", what, r.State(), r.events)
		}
	}
}

func (r *rig) listen(t Target) {
	r.t.Helper()
	r.Toggle(t)
	r.until("listening", func() bool { return r.State() == Listening })
	r.began = r.began.Add(-time.Second) // longer than a slip
}

func (r *rig) idle() {
	r.t.Helper()
	r.until("idle", func() bool { return r.State() == Idle })
}

func (r *rig) problem() string { return r.events[len(r.events)-1].Problem }

func editor(src, before string) *editors.Editor {
	ed := editors.NewEditorFromSource("e", src, editors.MarkdownFlavor{})
	for _, l := range editors.LeavesInOrder(ed.Doc) {
		if i := strings.Index(l.Text(), before); i >= 0 {
			p := editors.Position{NodeID: l.NodeID(), Offset: i}
			ed.Selection = editors.Range{Anchor: p, Focus: p}
		}
	}
	return ed
}

func TestTheWordsGoToTheCaretAsTheyCame(t *testing.T) {
	ed := editor("Before after.", "after")
	r := newRig(t, Config{}, answer{text: "  um, so the the\nvalve sticks "})
	r.listen(AtCaret(ed))
	r.Toggle(nil)
	r.idle()
	if got, want := strings.TrimSpace(ed.Source()), "Before um, so the the valve sticks after."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if r.problem() != "" || r.started != 1 || r.stopped != 1 {
		t.Errorf("problem %q, %d starts, %d stops", r.problem(), r.started, r.stopped)
	}
	ed.Undo()
	if got := strings.TrimSpace(ed.Source()); got != "Before after." {
		t.Errorf("one step back: %q", got)
	}
}

func TestEverySessionThatFailsSaysSo(t *testing.T) {
	for _, c := range []struct {
		name string
		a    answer
		want string
	}{
		{"nothing said", answer{err: voice.ErrNoSpeech}, "No speech was heard. Try again."},
		{"white space", answer{text: " \n"}, "No speech was heard. Try again."},
		{"the server fails", answer{err: errors.New("voice: it is down")}, "What you said could not be written down: it is down"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ed := editor("Text.", "Text")
			src := ed.Source()
			r := newRig(t, Config{}, c.a)
			r.listen(AtCaret(ed))
			r.Toggle(nil)
			r.idle()
			if r.problem() != c.want || ed.Source() != src {
				t.Errorf("problem %q, text %q", r.problem(), ed.Source())
			}
		})
	}
	t.Run("no permission", func(t *testing.T) {
		r := newRig(t, Config{}, answer{text: "x"})
		r.startOK = errors.New("voice: microphone permission was denied")
		r.Toggle(AtCaret(editor("Text.", "Text")))
		r.idle()
		if want := "The microphone could not be used: microphone permission was denied"; r.problem() != want {
			t.Errorf("problem %q", r.problem())
		}
	})
	t.Run("no place any more", func(t *testing.T) {
		ed := editor("Text.", "Text")
		r := newRig(t, Config{}, answer{text: "kept words"})
		r.listen(AtCaret(ed))
		ed.SetEditable(false)
		r.Toggle(nil)
		r.idle()
		if !strings.Contains(r.problem(), "kept words") {
			t.Errorf("the words are lost: %q", r.problem())
		}
	})
}

func TestCancelThrowsAway(t *testing.T) {
	ed := editor("Text.", "Text")
	src := ed.Source()
	r := newRig(t, Config{}, answer{text: "late"})
	if r.Cancel() {
		t.Error("there was nothing to cancel")
	}
	r.listen(AtCaret(ed))
	if !r.Cancel() || r.State() != Idle {
		t.Fatal("it goes on")
	}
	r.listen(AtCaret(ed))
	r.hold = make(chan struct{})
	r.Toggle(nil)
	r.Cancel()
	close(r.hold)
	(<-r.ch)() // the answer that comes too late
	if ed.Source() != src || r.problem() != "" {
		t.Errorf("text %q, problem %q", ed.Source(), r.problem())
	}
}

func TestCancelWhileTheBrowserAsks(t *testing.T) {
	r := newRig(t, Config{}, answer{text: "x"})
	r.Toggle(AtCaret(editor("Text.", "Text")))
	r.Cancel()
	(<-r.ch)() // the microphone is on by now
	testwait.Until(t, 5*time.Second, "the microphone to go off", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.stopped == 1
	})
	if r.State() != Idle {
		t.Errorf("state %v", r.State())
	}
}

func TestALongRecordingEndsByItself(t *testing.T) {
	ed := editor("Text.", "Text")
	r := newRig(t, Config{Longest: 400 * time.Millisecond}, answer{text: "a long story"})
	r.Toggle(AtCaret(ed))
	r.until("listening", func() bool { return r.State() == Listening })
	r.idle()
	if got := strings.TrimSpace(ed.Source()); got != "a long story Text." {
		t.Errorf("got %q", got)
	}
}

func TestAField(t *testing.T) {
	field := func(text string, caret int) *inputs.TextInput {
		f := inputs.NewTextInput("f")
		f.SetText(text)
		f.SetSelection(caret, caret)
		return f
	}
	f := field("find now", 4)
	r := newRig(t, Config{}, answer{text: "the red  valve"})
	r.listen(InField(f))
	r.Toggle(nil)
	r.idle()
	if f.Text() != "find the red valve now" || f.CaretPosition() != len("find the red valve") {
		t.Errorf("%q, caret %d", f.Text(), f.CaretPosition())
	}

	// The person goes on typing while it is written down.
	f = field("", 0)
	r = newRig(t, Config{}, answer{text: "the red valve"})
	r.listen(InField(f))
	f.SetText("find")
	f.SetSelection(4, 4)
	r.Toggle(nil)
	r.idle()
	if f.Text() != "find the red valve" {
		t.Errorf("typed meanwhile: %q", f.Text())
	}

	f = field("find", 4)
	r = newRig(t, Config{}, answer{text: "the red valve"})
	r.listen(InField(f))
	r.Cancel()
	if f.Text() != "find" {
		t.Errorf("canceled: %q", f.Text())
	}
}
