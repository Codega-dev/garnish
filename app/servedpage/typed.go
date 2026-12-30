package servedpage

import (
	"encoding/json"

	"github.com/ricochet2200/glimmer/inputs"
)

// What a person types is theirs until the server has it.
//
// A field with a wire that waits (Wire.Wait) is typed in from its first change until the
// command has been answered, and longer when that failed. Until then no list says what the
// field holds, and the page's other handlers have their turn after it: what is saved,
// counted or answered has what was typed just before.
//
// A list that says the same of a text field as the last time does not set it either, nor does
// one that could not be asked. So what is typed in a field without such a wire stays, too.
//
// All that is so for as long as the list is about the same: its arguments, or the row that is
// selected in it. When it is not, the field shows what it holds now, and what was typed goes
// to the server for what it was typed for. So it does when the page or the card is closed.

// field is a field that somebody types in.
type field struct {
	in *scope
	id string
}

type typed struct {
	turn   int  // counts the changes
	failed bool // the server did not take it
	past   bool // the field is about something else by now
}

// told is what says the text of a field: a list, or the row selected in it.
type told struct {
	list     string
	selected bool
	field    Field
}

// said is what it said last, and what about.
type said struct{ about, text string }

// command is a wire's, with its arguments as they were when it was asked for.
type command struct {
	in   *scope
	wire Wire
	args Args
	row  *inputs.RowActivated
}

// run carries out the command, where its page or card is not closed.
func (c command) run() { c.in.do(c.wire, c.args, c.row) }

// late carries out what the person did before the page or the card was closed: a handler gets
// it still.
func (c command) late() {
	v := c.in.View
	if !ownedBy(c.wire.Command, v.o.Owner) {
		return
	}
	v.o.Call(c.wire.Command, c.args, func(raw json.RawMessage, err error) {
		if v.over {
			return
		}
		v.tell(raw, err)
		v.all.later("closed", 0, v.Refresh)
	})
}

// typed notes that w's sender is typed in.
func (s *scope) typed(w Wire) {
	if s.typing == nil {
		s.typing = map[field]*typed{}
	}
	at := field{s, w.SenderID}
	t := s.typing[at]
	if t == nil {
		t = &typed{}
		s.typing[at] = t
	}
	t.turn, t.failed, t.past = t.turn+1, false, false
}

// sending is run when w's command goes out, and what it answers once that has ended.
func (s *scope) sending(w Wire) func(error) {
	at := field{s, w.SenderID}
	t := s.typing[at]
	if w.Wait <= 0 || t == nil {
		return func(error) {}
	}
	turn := t.turn
	return func(err error) {
		switch {
		case s.typing[at] != t || t.turn != turn:
			// more was typed meanwhile
		case err != nil:
			t.failed = true
			s.turn = nil // what came after rests on what was typed
		default:
			delete(s.typing, at)
		}
	}
}

// typedIn reports whether the field f keeps what is in it when the list id, or the row
// selected in it, has these columns.
func (s *scope) typedIn(id string, selected bool, f Field, columns map[string]any) bool {
	in, ok := s.find(f.Target).(*inputs.TextInput)
	if !ok || id == "" { // the host's own row
		return false
	}
	if spec, ok := s.fieldOf(f); !ok || spec.Name != "Text" {
		return false
	}
	t := s.typing[field{s, f.Target}]
	it := s.list(id)
	if it == nil { // the answer to something that the person did
		return t != nil && !t.past
	}
	about := text(columns["key"])
	if !selected {
		raw, _ := json.Marshal(it.about) // it was JSON before
		about = string(raw)
	}
	value, there := columns[f.Column]
	from, now := told{id, selected, f}, said{about, text(value)}
	was, before := s.said[from]
	if s.said == nil {
		s.said = map[told]said{}
	}
	if before && was.about != about {
		s.leave(f.Target)
		s.said[from] = now
		return false
	}
	if _, failed := columns["error"]; failed && !there && columns["answered"] == false {
		return true
	}
	if t != nil && !t.past {
		return true
	}
	s.said[from] = now
	return was.text == now.text && in.Text() != now.text
}

// leave sends what is typed in a field that is to be about something else.
func (s *scope) leave(id string) {
	if t := s.typing[field{s, id}]; t != nil {
		t.past = true
		s.send(id)
	}
}

// send sends what is typed in the field id, or in all for "", without waiting for more.
func (s *scope) send(id string) {
	for name, w := range s.waits {
		if w.typed != nil && (id == "" || w.typed.wire.SenderID == id) {
			delete(s.waits, name)
			w.do()
		}
	}
}

// holdsTyped reports whether something is typed in the scope that the lists have not said.
func (s *scope) holdsTyped() bool {
	for at, t := range s.typing {
		for in := at.in; in != nil && !t.past; in = in.outer {
			if in == s {
				return true
			}
		}
	}
	for from, was := range s.said {
		if in, ok := s.find(from.field.Target).(*inputs.TextInput); ok && in.Text() != was.text {
			return true
		}
	}
	return false
}

// inTurn runs c, once the server has what was typed when it is for a handler.
func (s *scope) inTurn(c command) {
	if c.wire.Wait > 0 || !ownedBy(c.wire.Command, s.o.Owner) || !s.isTyped() {
		c.run()
		return
	}
	s.turn = append(s.turn, c)
	s.all.sendAll()
}

func (v *View) isTyped() bool {
	for _, t := range v.typing {
		if !t.failed {
			return true
		}
	}
	return false
}

// goOn runs what waited for the last thing typed.
func (v *View) goOn() {
	if len(v.turn) == 0 || v.isTyped() {
		return
	}
	next := v.turn
	v.turn = nil
	for _, c := range next {
		if c.in.over() {
			c.late()
		} else {
			c.run()
		}
	}
}

func (s *scope) sendAll() {
	s.send("")
	for _, c := range s.cards {
		c.sendAll()
	}
}

// forgetTyped sends what is typed in a scope that is closed, and lets go of its fields.
func (s *scope) forgetTyped() {
	for name, w := range s.waits {
		if w.typed != nil {
			delete(s.waits, name)
			w.typed.late()
		}
	}
	for at := range s.typing {
		if at.in == s {
			delete(s.typing, at)
		}
	}
	s.goOn()
}

// tell shows the message of a handler's answer, or its error.
func (v *View) tell(raw json.RawMessage, err error) {
	var a struct{ Message string }
	if err != nil {
		a.Message = err.Error()
	} else if json.Unmarshal(raw, &a) != nil {
		a.Message = "" // an answer without a message says nothing
	}
	if say := v.o.Commands["message"]; say != nil && a.Message != "" {
		say(Args{"text": a.Message, "error": err != nil})
	}
}
