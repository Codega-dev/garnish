package servedpage

import (
	"encoding/json"
	"maps"
	"slices"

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
// The server gets the changes of one field one after another, so that what it has in the end is
// what the person left there: while one is on its way, the next waits for its answer. That goes
// for every field whose change a handler gets, such as a box that is ticked and unticked at
// once, and for two fields of which a change of one sends what is in the other to the same
// handler. What is pressed next goes after those that wait.
//
// All that is so for as long as the list is about the same: its arguments, or the row that is
// selected in it. When it is not, the field shows what it holds now, and what was typed goes
// to the server for what it was typed for. So it does when the page or the card is closed.

// field is a field that somebody types in.
type field struct {
	in *scope
	id string
}

// typed is what the server does not have yet of the changes of a field.
type typed struct {
	text   bool     // of a wire that waits
	failed bool     // the server did not take it
	past   bool     // the field is about something else by now
	out    *command // the one that is on its way to a handler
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
	of   *typed // the changes of the field that it is one of, nil for what is no change
}

// run carries out the command, also where its page or card is closed.
func (c command) run() {
	if c.in.over() {
		c.late()
		return
	}
	c.in.do(c)
}

// late carries out what the person did before the page or the card was closed: a handler gets
// it still.
func (c command) late() {
	v := c.in.View
	if !ownedBy(c.wire.Command, v.o.Owner) {
		c.ended(nil)
		v.goOn()
		return
	}
	v.o.Call(c.wire.Command, c.args, func(raw json.RawMessage, err error) {
		defer v.goOn()
		c.ended(err)
		if v.over {
			return
		}
		v.tell(raw, err)
		v.all.later("closed", 0, v.Refresh)
	})
}

// typed is what is under way of the field that sends w.
func (s *scope) typed(w Wire) *typed {
	if s.typing == nil {
		s.typing = map[field]*typed{}
	}
	at := field{s, w.SenderID}
	t := s.typing[at]
	if t == nil {
		t = &typed{}
		s.typing[at] = t
	}
	t.text = t.text || w.Wait > 0
	return t
}

// change sends c, a change of a field for a handler, once those before it are answered.
func (s *scope) change(c command) {
	if c.of == nil {
		c.of = s.typed(c.wire)
	}
	s.next = append(slices.DeleteFunc(s.next, c.replaces), c)
	s.sendNext()
}

// sendNext sends the changes whose turn it is.
func (v *View) sendNext() {
	for i := 0; i < len(v.next); i++ {
		c := v.next[i]
		if slices.ContainsFunc(v.next[:i], c.follows) || v.isOut(c.follows) {
			continue
		}
		v.next = slices.Delete(v.next, i, i+1)
		c.of.out = &c
		c.run()
		i = -1 // a host may have answered already
	}
}

// isOut reports whether a change that is one of these is on its way.
func (v *View) isOut(these func(command) bool) bool {
	for _, t := range v.typing {
		if t.out != nil && these(*t.out) {
			return true
		}
	}
	return false
}

// follows reports whether c has to wait for the older change o: they are of one field, or for
// one handler that gets with one of them what the field of the other holds.
func (c command) follows(o command) bool {
	return c.of == o.of || c.wire.Command == o.wire.Command && (c.sends(o) || o.sends(c))
}

// sends reports whether c has among its arguments what the field of o holds.
func (c command) sends(o command) bool {
	for at := c.in; at != nil; at = at.outer {
		if at == o.in {
			return slices.ContainsFunc(c.wire.Args, func(a Arg) bool { return a.Widget == o.wire.SenderID && a.Column == "" })
		}
	}
	return false
}

// replaces reports whether nobody needs the older o once there is c: they are of one wire, and
// only what the field itself holds is another. One about another row is needed.
func (c command) replaces(o command) bool {
	w := c.wire
	if o.in != c.in || o.wire.SenderID != w.SenderID || o.wire.Signal != w.Signal || o.wire.Command != w.Command || o.wire.Wait != w.Wait {
		return false
	}
	now, was := maps.Clone(c.args), maps.Clone(o.args)
	for i, a := range w.Args {
		if a.Widget == w.SenderID && a.Column == "" {
			delete(now, nameOf(a, i))
			delete(was, nameOf(a, i))
		}
	}
	return same(now, was)
}

// ended notes that c has been carried out, or that its handler has answered. goOn follows, once
// that has been shown.
func (c command) ended(err error) {
	s, t := c.in, c.of
	if t == nil {
		return
	}
	if ownedBy(c.wire.Command, s.o.Owner) {
		t.out = nil
	}
	switch {
	case t.out != nil:
		// this was a command of the page beside it
	case slices.ContainsFunc(s.next, func(o command) bool { return o.of == t }) || s.waitsFor(c.wire.SenderID):
		// more was typed meanwhile
	case err != nil && t.text:
		t.failed = true
		s.turn = nil // what came after rests on what was typed
		if s.over() {
			delete(s.typing, field{s, c.wire.SenderID})
		}
	default:
		delete(s.typing, field{s, c.wire.SenderID})
	}
}

// waitsFor reports whether somebody types in the field id, and may go on.
func (s *scope) waitsFor(id string) bool {
	for _, w := range s.waits {
		if w.typed != nil && w.typed.wire.SenderID == id {
			return true
		}
	}
	return false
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

// inTurn runs c, for a handler once the server has what was typed before.
func (s *scope) inTurn(c command) {
	w := c.wire
	switch {
	case !ownedBy(w.Command, s.o.Owner):
		c.run()
	case c.isChange() && (w.Wait > 0 || len(s.turn) == 0 && !s.hasText()):
		s.change(c)
	case s.isTyped():
		s.await(c)
		s.all.sendAll()
	default:
		c.run()
	}
}

func (c command) isChange() bool { return c.wire.Wait > 0 || c.wire.Signal == "Changed" }

// await has c wait for what is typed. It takes the place of an older change that waits for the
// same, where nothing was pressed between them.
func (v *View) await(c command) {
	at := len(v.turn)
	for at > 0 && c.isChange() && v.turn[at-1].isChange() {
		at--
	}
	v.turn = append(v.turn[:at], append(slices.DeleteFunc(v.turn[at:], c.replaces), c)...)
}

// isTyped reports whether something is typed that the server does not have, or a change waits
// for the one before it.
func (v *View) isTyped() bool { return len(v.next) > 0 || v.hasText() }

// hasText reports whether something is typed, in a field with a wire that waits, that the
// server does not have.
func (v *View) hasText() bool {
	for _, t := range v.typing {
		if t.text && !t.failed {
			return true
		}
	}
	return false
}

// goOn sends the changes whose turn it is, and runs what waited for the last thing typed, in
// the order in which it was asked for.
func (v *View) goOn() {
	v.sendNext()
	if len(v.turn) == 0 || v.isTyped() {
		return
	}
	next := v.turn
	v.turn = nil
	for _, c := range next {
		c.in.inTurn(c)
	}
}

func (s *scope) sendAll() {
	s.send("")
	for _, c := range s.cards {
		c.sendAll()
	}
}

// forgetTyped sends what is typed in a scope that is closed, and lets go of what the server
// refused.
func (s *scope) forgetTyped() {
	s.send("")
	for at, t := range s.typing {
		if at.in == s && t.failed && t.out == nil {
			delete(s.typing, at)
		}
	}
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
