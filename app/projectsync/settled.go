package projectsync

import (
	"context"
	"errors"
	"slices"
)

// ErrNotCompared: nothing here is known to wait, but no listing of the draft has shown so
// since the last change went out.
var ErrNotCompared = errors.New("nobody could make sure that the server has everything")

// unsettled lists by path what the server does not have as it is here, or may not have,
// with the reason if there is one: files that differ, in a conflict or not, those that a
// send without an answer was about, although they are what they were before it by now, and
// those that the draft has against the person's choice (state.Removals).
//
// Whoever has to know whether work is only here asks this and nothing else. A send that was
// seen not to be there counts no longer (send.Absent).
func (e *Engine) unsettled(c *changeSet) []FileNote {
	why := map[string]string{}
	asked := map[string]string{} // the version that was sent last
	for p := range e.st.Removals {
		why[p] = "publishing brought it back into the draft, and it has to be removed there again"
	}
	for _, s := range e.st.Sends {
		if s.Absent {
			continue
		}
		for _, p := range s.paths() {
			why[p] = "the server did not say whether it got the last change of it"
		}
		for p, f := range s.Files {
			asked[p] = f.Version
		}
	}
	for _, p := range c.waiting {
		v, known := e.disk.version(p)
		if sent, ok := asked[p]; !known || !ok || sent != v || c.why[p] != "" {
			why[p] = c.why[p] // it has changed since, or something else keeps it back
		}
	}
	out := make([]FileNote, 0, len(why))
	for _, p := range sortedKeys(why) {
		out = append(out, FileNote{p, why[p]})
	}
	return out
}

// owes is how many things wait for the server that are no changes of files.
func (e *Engine) owes() int {
	n := len(e.st.Removals)
	for _, s := range e.st.Sends {
		if !s.Absent {
			n++
		}
	}
	return n
}

// unsent is an *UnsentError for what is unsettled, or nil.
func (e *Engine) unsent() error {
	files := e.unsettled(e.changes())
	if len(files) == 0 {
		return nil
	}
	for i := range files {
		if files[i].Why == "" {
			files[i].Why = "it has just changed"
			if e.st.Hold != "" {
				files[i].Why = e.whyHeld(files[i].Path)
			}
		}
	}
	return &UnsentError{Files: files}
}

// holds reports whether c waits for the person to go on (state.Hold).
func (e *Engine) holds(c *changeSet) bool {
	return e.st.Hold == holdAll || e.st.Hold != "" && e.st.Hold == c.fingerprint()
}

// held is why the changes are held (state.Hold).
func (e *Engine) held() error {
	if len(e.st.Maybe) > 0 {
		return ErrMaybeSent
	}
	return ErrDraftGone
}

// whyHeld is why the file at p is held. That nobody can tell whether the server got it is
// said only of what was sent.
func (e *Engine) whyHeld(p string) string {
	if v, known := e.disk.version(p); len(e.st.Maybe) > 0 && (!known || !slices.Contains(e.st.Maybe[p], v)) {
		return "it was not sent as it is now, and waits with the changes that may have been"
	}
	return e.held().Error()
}

// onlyHere is Unsent, of the folder as it was scanned last.
func (e *Engine) onlyHere() (waiting, ignored []string, err error) {
	c := e.changes()
	for _, f := range e.unsettled(c) {
		waiting = append(waiting, f.Path)
	}
	if len(waiting) == 0 && !e.proven() && (e.disk.any() || len(e.st.Files) > 0) {
		err = ErrNotCompared
	}
	return waiting, c.ignored, err
}

// proven reports whether a listing of the draft showed every file in the version that this
// folder goes by, and nothing was sent since. With nothing unsettled the server has all
// that is here then.
func (e *Engine) proven() bool { return e.st.Listed != "" && e.st.Listed == e.st.Head }

// deliver finds out what became of the sends without an answer, and then sends everything.
//
// **Requires:** the folder was scanned just now.
func (e *Engine) deliver(ctx context.Context) error {
	for range 3 {
		if slices.ContainsFunc(e.st.Sends, func(s *send) bool { return !s.Absent }) {
			if err := e.pull(ctx, true); err != nil {
				return err
			}
		}
		if err := e.finishRemovals(ctx); err != nil {
			return err
		}
		if err := e.sendAll(ctx); err != nil {
			return err
		}
		// The last look at the draft may have shown that a send had arrived. What is here is
		// a change of that then, or a merge has brought back what is to go.
		if e.st.Hold != "" || len(e.compare(true).send) == 0 && len(e.st.Removals) == 0 {
			break
		}
	}
	return nil
}

// prove lists the draft until that shows what is here (proven), and fetches and sends what
// it takes.
//
// **Requires:** deliver has just returned nil, and nothing was unsettled.
// **On error:** the Remote's, or an *UnsentError with what keeps the two apart.
func (e *Engine) prove(ctx context.Context) error {
	for range 5 {
		l, err := e.list(ctx, e.st.Draft, "")
		if err != nil && !errors.Is(err, ErrDraftGone) {
			return err
		}
		if err == nil && e.shows(l) {
			e.st.Head, e.st.Listed, e.server, e.seen = l.head, l.head, l.files, l.head
			return e.save()
		}
		if err := e.pull(ctx, true); err != nil {
			return err
		}
		if err := e.deliver(ctx); err != nil {
			return err
		}
		if err := e.unsent(); err != nil {
			return err
		}
	}
	return e.notLevel()
}

// shows reports whether l has every file in the version that is here, and all sends are in
// it or were seen not to be.
func (e *Engine) shows(l *listing) bool {
	e.filter(l)
	for _, p := range e.paths(l.files) {
		f := e.st.Files[p]
		if f == nil {
			f = &fileState{}
		}
		if f.Base != l.files[p].Version || f.Drop != nil {
			return false
		}
	}
	for _, s := range e.st.Sends {
		if s.Draft == e.st.Draft && (s.New || s.Head != l.head) {
			return false
		}
	}
	return true
}
