package servedpage

import (
	"strconv"
	"time"
)

// A page has a clock of its own, which runs with its frames: a page that is not on the
// screen asks for nothing.

// wait is something that is to happen on the page at a time.
type wait struct {
	at    time.Time
	do    func()
	typed *command // what sends what somebody typed, nil for anything else
}

// now is a variable for tests.
var now = time.Now

// later has do run after d, in place of what waits under the same name.
func (s *scope) later(name string, d time.Duration, do func()) {
	if s.waits == nil {
		s.waits = map[string]wait{}
	}
	s.waits[name] = wait{at: now().Add(d), do: do}
}

// tick runs what is due.
func (s *scope) tick() {
	for name, w := range s.waits {
		if !now().Before(w.at) {
			delete(s.waits, name)
			w.do()
		}
	}
}

// soon asks the list again after the time that its answer named, see Answer.Again.
func (s *scope) soon(it *list, a Answer) {
	name := "again " + it.Target
	if a.Again <= 0 {
		delete(s.waits, name)
		return
	}
	s.later(name, time.Duration(max(a.Again, 1))*time.Second, func() { s.askAgain(it) })
}

// settle runs c in its turn: now, or once its wire has been quiet for Wire.Wait.
func (s *scope) settle(c command) {
	w := c.wire
	if w.Wait <= 0 {
		s.inTurn(c)
		return
	}
	c.of = s.typed(w)
	c.of.failed, c.of.past = false, false
	name := "wire " + w.SenderID + " " + w.Signal + " " + w.Command + strconv.Itoa(w.Wait)
	s.later(name, time.Duration(w.Wait)*time.Millisecond, func() { s.inTurn(c) })
	at := s.waits[name]
	at.typed = &c
	s.waits[name] = at
}
