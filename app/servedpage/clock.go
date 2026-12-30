package servedpage

import (
	"strconv"
	"time"
)

// A page has a clock of its own, which runs with its frames: a page that is not on the
// screen asks for nothing.

// wait is something that is to happen on the page at a time.
type wait struct {
	at time.Time
	do func()
}

// now is a variable for tests.
var now = time.Now

// later has do run after d, in place of what waits under the same name.
func (s *scope) later(name string, d time.Duration, do func()) {
	if s.waits == nil {
		s.waits = map[string]wait{}
	}
	s.waits[name] = wait{now().Add(d), do}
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

// settle runs do once the wire has been quiet for w.Wait, or now when it does not wait.
func (s *scope) settle(w Wire, do func()) {
	if w.Wait <= 0 {
		do()
		return
	}
	s.later("wire "+w.SenderID+" "+w.Signal+" "+w.Command+strconv.Itoa(w.Wait), time.Duration(w.Wait)*time.Millisecond, do)
}
