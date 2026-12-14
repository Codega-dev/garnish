package voicecmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/canvasedit"
	"example.com/garnish/app/chatclient"
	"example.com/garnish/app/voice"
)

// The kinds an answer can be, and the event's Kind when a command ends.
const (
	kindEdits   = "edits"
	kindChat    = "chat"
	kindNoFit   = "no_fit"
	kindUnclear = "unclear"
)

// minHold is the shortest recording that counts as a command; anything
// shorter is a tap of the hotkey and is dropped.
const minHold = 300 * time.Millisecond

// labelRunes is the transcript's limit in the undo label.
const labelRunes = 60

// Controller runs the voice hotkey's commands. It holds the recording state
// and nothing else: every collaborator is a seam from Config, every surface
// call goes through RunOnUI, and everything it has to tell the user travels
// as an Event to its subscribers.
type Controller struct {
	cfg Config

	mu      sync.Mutex
	state   State
	samples []pointerSample
	records time.Time
	subs    []*subscription
}

type subscription struct {
	fn    func(Event)
	alive bool
}

// NewController builds a controller from its collaborators. Now, Logf and
// RunOnUI default to time.Now, a no-op, and running closures directly.
func NewController(cfg Config) *Controller {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	if cfg.RunOnUI == nil {
		cfg.RunOnUI = func(fn func()) { fn() }
	}
	return &Controller{cfg: cfg, state: Idle}
}

// KeyDown starts one command: the start cue, the recorder, the Listening
// event. In any other state it does nothing.
func (c *Controller) KeyDown() {
	c.mu.Lock()
	if c.state != Idle {
		c.mu.Unlock()
		return
	}
	c.state = Listening
	c.samples = nil
	c.records = c.cfg.Now()
	c.mu.Unlock()

	if c.cfg.StartCue != nil {
		c.cfg.StartCue()
	}
	if err := c.cfg.Recorder.Start(); err != nil {
		c.finish(Event{State: Idle, Err: err, Said: "I could not start recording."})
		return
	}
	c.publish(Event{State: Listening})
}

// KeyUp ends the recording: the stop cue, the recorder, and — when the
// recording was long enough — the Thinking event and the command itself. A
// recording shorter than minHold is dropped with no event at all.
func (c *Controller) KeyUp() {
	c.mu.Lock()
	if c.state != Listening {
		c.mu.Unlock()
		return
	}
	samples := append([]pointerSample(nil), c.samples...)
	held := c.cfg.Now().Sub(c.records)
	c.mu.Unlock()

	if c.cfg.StopCue != nil {
		c.cfg.StopCue()
	}
	wav, err := c.cfg.Recorder.Stop()
	if err != nil {
		c.finish(Event{State: Idle, Err: err, Said: "I could not finish recording."})
		return
	}
	if held < minHold {
		c.mu.Lock()
		c.state = Idle
		c.mu.Unlock()
		return
	}
	c.publish(Event{State: Thinking})
	go c.command(wav, samples)
}

// AddPointer stores one pointer position, timed from the recorder's start.
// It is only meaningful while Listening.
func (c *Controller) AddPointer(x, y int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != Listening {
		return
	}
	ms := int(c.cfg.Now().Sub(c.records) / time.Millisecond)
	c.samples = append(c.samples, pointerSample{x: x, y: y, ms: ms})
}

// Subscribe adds fn to the events; remove undoes it.
func (c *Controller) Subscribe(fn func(Event)) (remove func()) {
	s := &subscription{fn: fn, alive: true}
	c.mu.Lock()
	c.subs = append(c.subs, s)
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		s.alive = false
		for i, sub := range c.subs {
			if sub == s {
				c.subs = append(c.subs[:i], c.subs[i+1:]...)
				break
			}
		}
	}
}

// command is one recording's pipeline, off the UI goroutine: transcribe,
// resolve the marks against the surface, ask, act, note, finish.
func (c *Controller) command(wav []byte, samples []pointerSample) {
	ctx := context.Background()
	tr, err := c.cfg.Transcribe(ctx, wav)
	if err != nil {
		c.finishFail("", err, "I could not understand that.")
		return
	}
	heard := strings.TrimSpace(tr.Text)
	if heard == "" {
		c.finishFail("", errors.New("voice: nothing was transcribed from that recording"), "I could not understand that.")
		return
	}
	c.publish(Event{State: Thinking, Heard: heard})

	r := c.resolve(heard, tr.Words, samples)
	if r.surface == nil {
		if serr := c.sendChat(ctx, heard); serr != nil {
			c.finishFail(heard, serr, "I could not reach the chat.")
			return
		}
		c.finish(Event{State: Idle, Heard: heard, Kind: kindChat, Said: "Sent to the chat."})
		return
	}

	prompt := buildPrompt(r)
	ans, aerr := c.ask(ctx, prompt)
	if aerr != nil {
		c.finishFail(heard, refusal(aerr), "I could not get an answer.")
		return
	}
	c.act(ctx, heard, r, ans, prompt, false)
}

// resolution is everything the UI goroutine resolved for one command.
type resolution struct {
	surface    Surface
	cmdline    string
	marks      []wordMark
	release    Target
	releaseOK  bool
	selected   Target
	selectedOK bool
	outline    string
	catalog    string
}

// resolve runs every Surface call for one command on the UI goroutine: the
// marks, the pointer at release, the selection, the outline and the catalog.
func (c *Controller) resolve(heard string, words []voice.Word, samples []pointerSample) resolution {
	var r resolution
	c.onUI(func() {
		if c.cfg.Surface != nil {
			r.surface = c.cfg.Surface()
		}
		if r.surface == nil {
			return
		}
		r.marks = resolveMarks(words, samples, r.surface)
		r.cmdline = markCommandLine(heard, words, r.marks)
		if len(samples) > 0 {
			last := samples[len(samples)-1]
			r.release, r.releaseOK = r.surface.TargetAt(last.x, last.y)
		}
		r.selected, r.selectedOK = r.surface.Selected()
		r.outline = r.surface.Outline()
		r.catalog = r.surface.Catalog(catalogTypes(r))
	})
	return r
}

// act works one answer out: edits are applied (and asked about once more if
// they fail), no_fit offers the Variants tab, chat sends the command to the
// session, and anything else is unclear.
func (c *Controller) act(ctx context.Context, heard string, r resolution, ans Answer, prompt string, retried bool) {
	switch ans.Kind {
	case kindEdits:
		c.actEdits(ctx, heard, r, ans, prompt, retried)
	case kindNoFit:
		c.noFit(ctx, heard, r, ans.Say, ans.Node)
	case kindChat:
		c.chatAnswer(ctx, heard, r)
	default:
		c.noteAndFinish(ctx, heard, r, Event{State: Idle, Heard: heard, Kind: kindUnclear, Said: ans.Say})
	}
}

func (c *Controller) actEdits(ctx context.Context, heard string, r resolution, ans Answer, prompt string, retried bool) {
	label := "Voice: " + truncate(heard, labelRunes)
	var aerr error
	c.onUI(func() { _, aerr = r.surface.Apply(ans.Edits, label) })
	if aerr == nil {
		c.noteAndFinish(ctx, heard, r, Event{State: Idle, Heard: heard, Kind: kindEdits, Said: ans.Say})
		return
	}
	var nv canvasedit.ErrNeedsVariant
	if errors.As(aerr, &nv) {
		c.noFit(ctx, heard, r, ans.Say, nv.Node)
		return
	}
	if !retried {
		ans2, err2 := c.ask(ctx, retryPrompt(prompt, aerr))
		if err2 != nil {
			c.finishFail(heard, refusal(err2), "I could not get an answer.")
			return
		}
		c.act(ctx, heard, r, ans2, prompt, true)
		return
	}
	c.finishFail(heard, aerr, "I could not make that change.")
}

func (c *Controller) noFit(ctx context.Context, heard string, r resolution, say, node string) {
	c.onUI(func() { r.surface.OfferVariant(node) })
	c.noteAndFinish(ctx, heard, r, Event{
		State: Idle,
		Heard: heard,
		Kind:  kindNoFit,
		Node:  node,
		Said:  noFitSaid(say),
	})
}

func (c *Controller) chatAnswer(ctx context.Context, heard string, r resolution) {
	if serr := c.sendChat(ctx, commandText(r.cmdline, r.marks)); serr != nil {
		c.finishFail(heard, serr, "I could not reach the chat.")
		return
	}
	c.finish(Event{State: Idle, Heard: heard, Kind: kindChat, Said: "Sent to the chat."})
}

// noteAndFinish keeps the history of a command that ended with edits,
// no_fit or unclear, then publishes its final event.
func (c *Controller) noteAndFinish(ctx context.Context, heard string, r resolution, ev Event) {
	if c.cfg.Chat != nil {
		c.noteHistory(ctx, r, ev.Said)
	}
	c.finish(ev)
}

func (c *Controller) noteHistory(ctx context.Context, r resolution, said string) {
	rows := []chatclient.NoteRow{
		{Role: "user", Text: commandText(r.cmdline, r.marks)},
		{Role: "assistant", Text: said},
	}
	id, err := c.cfg.Chat.TicketID(ctx)
	if err != nil {
		c.cfg.Logf("voice: the history session could not be opened: %v", err)
		return
	}
	if err := c.noteOnce(ctx, id, rows); err != nil {
		c.cfg.Logf("voice: the history could not be noted: %v", err)
	}
}

func (c *Controller) noteOnce(ctx context.Context, ticketID string, rows []chatclient.NoteRow) error {
	err := c.cfg.Chat.Note(ctx, ticketID, rows)
	if !isNoSuchSession(err) {
		return err
	}
	id, rerr := c.cfg.Chat.Reopen(ctx)
	if rerr != nil {
		return rerr
	}
	return c.cfg.Chat.Note(ctx, id, rows)
}

// sendChat sends one message to the session, opening a new one once when
// the current session is gone.
func (c *Controller) sendChat(ctx context.Context, text string) error {
	if c.cfg.Chat == nil {
		return errors.New("voice: there is no chat session to send to")
	}
	id, err := c.cfg.Chat.TicketID(ctx)
	if err != nil {
		return err
	}
	err = c.cfg.Chat.Send(ctx, id, text)
	if !isNoSuchSession(err) {
		return err
	}
	newID, rerr := c.cfg.Chat.Reopen(ctx)
	if rerr != nil {
		return rerr
	}
	return c.cfg.Chat.Send(ctx, newID, text)
}

// ask puts one structured question and decodes the answer.
func (c *Controller) ask(ctx context.Context, prompt string) (Answer, error) {
	raw, err := c.cfg.Ask(ctx, toolName, systemText, prompt, schema())
	if err != nil {
		return Answer{}, err
	}
	var ans Answer
	if err := json.Unmarshal(raw, &ans); err != nil {
		return Answer{}, fmt.Errorf("voice: decode the model's answer: %w", err)
	}
	return ans, nil
}

// refusal maps a coded refusal to what the person is told; no_answer reads
// "no model is free right now".
func refusal(err error) error {
	if strings.Contains(err.Error(), "no_answer") {
		return errors.New("no model is free right now")
	}
	return err
}

func isNoSuchSession(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no_such_session")
}

func noFitSaid(say string) string {
	suffix := "The Variants tab is open on it: duplicate a variant to make that look."
	say = strings.TrimSpace(say)
	if say == "" {
		return suffix
	}
	return say + " " + suffix
}

func (c *Controller) finishFail(heard string, err error, said string) {
	c.finish(Event{State: Idle, Heard: heard, Err: err, Said: said})
}

// finish publishes the command's final event, then returns to Idle.
func (c *Controller) finish(ev Event) {
	c.publish(ev)
	c.mu.Lock()
	c.state = Idle
	c.mu.Unlock()
}

func (c *Controller) publish(ev Event) {
	c.mu.Lock()
	subs := make([]*subscription, 0, len(c.subs))
	for _, s := range c.subs {
		if s.alive {
			subs = append(subs, s)
		}
	}
	c.mu.Unlock()
	if len(subs) == 0 {
		return
	}
	c.cfg.RunOnUI(func() {
		for _, s := range subs {
			if s.alive {
				s.fn(ev)
			}
		}
	})
}

func (c *Controller) onUI(fn func()) {
	done := make(chan struct{})
	c.cfg.RunOnUI(func() {
		defer close(done)
		fn()
	})
	<-done
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
