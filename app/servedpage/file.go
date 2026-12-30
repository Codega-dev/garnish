package servedpage

import (
	"encoding/base64"
	"strings"
)

// A page can have the person choose a file for one of its owner's handlers (Arg.File). The
// host asks, every time, and gives nothing but the file that they chose.

// file is the argument of w that is a file, and why it will never be there, "" when it can. at
// is negative when w has none.
func (s *scope) file(w Wire) (at int, why string) {
	at = -1
	for i, a := range w.Args {
		switch {
		case a.File == "":
			continue
		case at >= 0:
			return at, "a second file for one command"
		case s.o.PickFile == nil:
			why = "this application cannot ask for a file"
		case !ownedBy(w.Command, s.o.Owner):
			why = "a file is for a handler, and not for " + w.Command
		case w.Wait > 0 || strings.HasSuffix(w.Signal, "Changed"):
			why = "a file is asked for after a press, and not after " + w.Signal
		}
		at = i
	}
	return at, why
}

// hasFile reports whether one of the arguments in list is a file.
func hasFile(list []Arg) bool {
	for _, a := range list {
		if a.File != "" {
			return true
		}
	}
	return false
}

// withFile asks the person for the file that w wants, puts it into args as {name, data}, data
// in base64, and goes on. For a wire that wants none it goes on at once, and not at all when
// the person chooses none, or it cannot be read.
//
// **Requires:** a press of the person's just before, without which a browser asks nothing.
func (s *scope) withFile(w Wire, args Args, do func()) {
	at, why := s.file(w)
	if at < 0 {
		do()
		return
	}
	if why != "" {
		return // a gap
	}
	a := w.Args[at]
	s.o.PickFile(strings.Fields(a.File), func(name string, data []byte, err error) {
		if s.over() {
			return
		}
		if err != nil {
			if say := s.o.Commands["message"]; say != nil {
				say(Args{"text": name + " could not be read: " + err.Error(), "error": true})
			}
			return
		}
		args[nameOf(a, at)] = map[string]any{"name": name, "data": base64.StdEncoding.EncodeToString(data)}
		do()
	})
}
