package dictation

import (
	"context"
	"errors"
	"strings"
	"time"

	"example.com/garnish/app/voice"
)

// State is what a Controller is doing.
type State int

const (
	// Idle: nothing.
	Idle State = iota
	// Starting: the microphone is being opened. The browser may be asking the person.
	Starting
	// Listening: the person speaks.
	Listening
	// Working: the recording is being written down.
	Working
)

// Event tells of a change: the state now, and what the person should be told when a
// session went wrong.
type Event struct {
	State   State
	Problem string
}

// Recorder records from the microphone. voice.Recorder is one. Start may wait for the
// person's permission.
type Recorder interface {
	Start() error
	Stop() ([]byte, error)
}

// Target is the place that text goes to. A session calls Begin once, when the
// microphone is on, then Working, and at last either Write or Cancel.
type Target interface {
	Begin()
	Working()
	// Write puts text at the place. It reports whether there was still one.
	Write(text string) bool
	Cancel()
}

const (
	// longest is Config.Longest's default. The server takes 8 MiB in one call,
	// which is a little over four minutes.
	longest = 4 * time.Minute
	// shortest is less than any word takes: such a recording is a slip.
	shortest = 300 * time.Millisecond
)

// Config is what a Controller works with.
type Config struct {
	Recorder Recorder
	// Transcribe writes a recording down word for word. It is not called on the UI
	// goroutine.
	Transcribe func(ctx context.Context, wav []byte) (string, error)
	// RunOnUI runs a function on the UI goroutine, later.
	RunOnUI func(func())
	// Longest ends a recording by itself and writes it down. 0 is four minutes, which
	// is what the server takes.
	Longest time.Duration
	// OnChange is told of every change of state and every problem.
	OnChange func(Event)
}

// Controller runs the sessions of one microphone control, one at a time. Its methods
// run on the UI goroutine.
//
// **invariant:** at most one session is under way, and what a session that is over
// still answers is dropped.
type Controller struct {
	cfg     Config
	state   State
	target  Target
	session int // counts up with each session's start and end
	began   time.Time
	stop    context.CancelFunc
}

// New builds a controller.
func New(cfg Config) *Controller {
	if cfg.Longest <= 0 {
		cfg.Longest = longest
	}
	return &Controller{cfg: cfg, stop: func() {}}
}

// State is what the controller is doing.
func (c *Controller) State() State { return c.state }

// Toggle starts dictating to t, or, while a recording is under way, stops it and has it
// written down where it was started; t is not used then. While text is being worked out
// it does nothing.
func (c *Controller) Toggle(t Target) {
	switch c.state {
	case Idle:
		if t != nil {
			c.start(t)
		}
	case Listening:
		c.finish()
	}
}

// Cancel ends the session without any text. It reports whether there was one.
func (c *Controller) Cancel() bool {
	if c.state == Idle {
		return false
	}
	if c.state == Listening {
		go func() { _, _ = c.cfg.Recorder.Stop() }()
	}
	c.end("", true)
	return true
}

func (c *Controller) set(s State, problem string) {
	c.state = s
	if c.cfg.OnChange != nil {
		c.cfg.OnChange(Event{State: s, Problem: problem})
	}
}

// end closes the session. drop takes the target's place away.
func (c *Controller) end(problem string, drop bool) {
	t := c.target
	c.stop()
	c.stop, c.target = func() {}, nil
	c.session++
	if drop && t != nil {
		t.Cancel()
	}
	c.set(Idle, problem)
}

// later runs fn on the UI goroutine if the session is still the one of the call.
func (c *Controller) later(session int, fn func()) {
	c.cfg.RunOnUI(func() {
		if c.session == session {
			fn()
		}
	})
}

func (c *Controller) start(t Target) {
	c.session++
	session := c.session
	ctx, cancel := context.WithCancel(context.Background())
	c.stop = cancel
	c.set(Starting, "")
	go func() {
		err := c.cfg.Recorder.Start()
		c.cfg.RunOnUI(func() {
			switch {
			case c.session != session:
				if err == nil { // canceled while the microphone was being opened
					go func() { _, _ = c.cfg.Recorder.Stop() }()
				}
			case err != nil:
				c.end(problem("The microphone could not be used", err), true)
			default:
				c.target, c.began = t, time.Now()
				t.Begin()
				c.set(Listening, "")
				go c.watch(ctx, session)
			}
		})
	}()
}

// watch ends a recording that is as long as one can be.
func (c *Controller) watch(ctx context.Context, session int) {
	end := time.NewTimer(c.cfg.Longest)
	defer end.Stop()
	select {
	case <-ctx.Done():
	case <-end.C:
		c.later(session, func() {
			if c.state == Listening {
				c.finish()
			}
		})
	}
}

// finish stops the recording and has it written down.
func (c *Controller) finish() {
	if time.Since(c.began) < shortest {
		c.Cancel()
		return
	}
	c.stop()
	ctx, cancel := context.WithCancel(context.Background())
	c.stop = cancel
	session := c.session
	c.target.Working()
	c.set(Working, "")
	go func() {
		wav, err := c.cfg.Recorder.Stop()
		text := ""
		if err == nil {
			text, err = c.cfg.Transcribe(ctx, wav)
		}
		c.later(session, func() {
			text = clean(text)
			switch {
			case errors.Is(err, voice.ErrNoSpeech), err == nil && text == "":
				c.end("No speech was heard. Try again.", true)
			case err != nil:
				c.end(problem("What you said could not be written down", err), true)
			case !c.target.Write(text):
				c.end("There is no place for the text any more. You said: "+text, false)
			default:
				c.end("", false)
			}
		})
	}()
}

// clean makes one line of a transcript.
func clean(text string) string { return strings.Join(strings.Fields(text), " ") }

func problem(what string, err error) string {
	return what + ": " + strings.TrimPrefix(err.Error(), "voice: ")
}
