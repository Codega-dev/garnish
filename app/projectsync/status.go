package projectsync

import (
	"path/filepath"
	"sync"
	"time"
)

// Phase is what an engine is doing.
type Phase string

// The phases.
const (
	PhaseIdle       Phase = "idle"
	PhaseOpening    Phase = "opening"
	PhaseSending    Phase = "sending"
	PhaseFetching   Phase = "fetching"
	PhasePublishing Phase = "publishing"

	// phaseLooking is a scan alone: it is not worth telling and cures no error.
	phaseLooking Phase = "looking"
)

// FileNote is a file and what there is to say about it.
type FileNote struct {
	Path string
	Why  string
}

// Conflict is a file that waits for Resolve.
type Conflict struct {
	Path string
	Why  string
	// Mine and Theirs are the two versions, "" for a deleted file.
	Mine, Theirs string
	// Main: the draft's version (Mine) is in conflict with the main version's
	// (Theirs). It stops Publish only; else the file is in conflict with the
	// draft, and it is not sent.
	Main bool
}

// Status is an Engine's state at one moment. It is a copy.
type Status struct {
	Phase Phase
	// Draft is the draft the folder follows, "" for the main version.
	Draft string
	// Waiting are the files that the server does not have as they are here, or may not
	// have: also one that is what it was before a send whose answer did not come, and one
	// that is still to be removed from the draft after a merge.
	Waiting []string
	// Why has the reason of a file in Waiting, by path, unless it is only that it has changed
	// and was not sent yet.
	Why map[string]string
	// Conflicts wait for the person's choice, by path.
	Conflicts []Conflict
	// Missing are files that disappeared from the folder and are not deleted on
	// the server before the person confirms it with ResolveMissing: so many went at
	// once that it may have been an accident, or what they held is only in an
	// ignored file now. They are in Waiting too.
	Missing []string
	// Unsendable are local files that cannot be sent as they are, and why. They
	// are in Waiting too.
	Unsendable []FileNote
	// Ignored are local files a .gitignore excludes. They stay on this machine.
	Ignored []string
	// NotLoaded are files of the server that are not in the folder, or not at
	// their newest, and why: too large, a name this machine cannot hold, edits in
	// an open tab.
	NotLoaded []FileNote
	// Loaded and ToLoad count files while many are fetched, else 0.
	Loaded, ToLoad int
	// Err is why the server could not be reached or refused, nil when all is
	// well; test it with errors.Is against the errors of Remote. ErrDraftGone
	// says that the draft was published or discarded by somebody else and its
	// changes are kept here, ErrMaybeSent that nobody knows whether there was one. Flush
	// goes on in both cases. Retry is when the next try is made, zero for none.
	Err   error
	Retry time.Time
	// Held is ErrDraftGone or ErrMaybeSent while the changes in Waiting go nowhere before the
	// person says so, by editing or with Flush. Err may be about something else meanwhile.
	Held error

	sendable  int
	unsettled bool
	behind    bool // some file is not at the server's newest
}

// Saved reports whether everything in the folder is on the server, as far as its answers
// tell. Flush and Unsent make sure.
func (s Status) Saved() bool { return len(s.Waiting) == 0 }

// FileChange is a file the engine changed in the folder.
type FileChange struct {
	Path    string // in the repository
	File    string // on the disk
	Removed bool
}

// publisher hands out states and file changes. Its zero value is ready.
type publisher struct {
	mu     sync.Mutex
	status Status
	n      int
	states map[int]func(Status)
	files  map[int]func([]FileChange)
}

func (p *publisher) last() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *publisher) setStatus(s Status) {
	p.mu.Lock()
	p.status = s
	fns := make([]func(Status), 0, len(p.states))
	for _, fn := range p.states {
		fns = append(fns, fn)
	}
	p.mu.Unlock()
	for _, fn := range fns {
		fn(s)
	}
}

func (p *publisher) setFiles(cs []FileChange) {
	p.mu.Lock()
	fns := make([]func([]FileChange), 0, len(p.files))
	for _, fn := range p.files {
		fns = append(fns, fn)
	}
	p.mu.Unlock()
	for _, fn := range fns {
		fn(cs)
	}
}

// Status returns the engine's state. It returns at once.
func (e *Engine) Status() Status { return e.pub.last() }

// OnStatus has fn called with every new state until stop. fn runs on the
// engine's goroutine: it hands the state on and returns, and calls no method
// that blocks.
func (e *Engine) OnStatus(fn func(Status)) (stop func()) {
	p := &e.pub
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.states == nil {
		p.states = map[int]func(Status){}
	}
	p.n++
	id := p.n
	p.states[id] = fn
	return func() { p.mu.Lock(); delete(p.states, id); p.mu.Unlock() }
}

// OnFiles has fn called with the files the engine has just written or removed
// in the folder, until stop, on the terms of OnStatus.
//
// A tab that shows such a file reloads it. If the tab got unsaved edits since
// Busy was asked, the app must merge the new file into them: saving over it
// would take back what others wrote, and the engine could not tell.
func (e *Engine) OnFiles(fn func([]FileChange)) (stop func()) {
	p := &e.pub
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.files == nil {
		p.files = map[int]func([]FileChange){}
	}
	p.n++
	id := p.n
	p.files[id] = fn
	return func() { p.mu.Lock(); delete(p.files, id); p.mu.Unlock() }
}

// tell publishes the state as it is now.
func (e *Engine) tell(ph Phase) {
	c := e.changes()
	held := e.holds(c)
	var waiting []string
	why := map[string]string{}
	for _, f := range e.unsettled(c) {
		waiting = append(waiting, f.Path)
		if f.Why == "" && held {
			f.Why = e.whyHeld(f.Path)
		}
		if f.Why != "" {
			why[f.Path] = f.Why
		}
	}
	s := Status{
		Phase: ph, Draft: e.st.Draft, Waiting: waiting, Why: why, Missing: c.missing,
		Unsendable: c.unsendable, Ignored: c.ignored, Err: e.lastErr, Retry: e.retry,
		NotLoaded: append([]FileNote(nil), e.skipped...),
		Loaded:    e.loaded, ToLoad: e.toLoad,
		sendable: len(c.send) + e.owes(), unsettled: e.disk.unsettled(), behind: e.st.Head == "",
	}
	if held {
		s.sendable, s.Held = 0, e.held()
		if s.Err == nil {
			s.Err = s.Held
		}
	}
	for _, p := range sortedKeys(e.blocked) {
		if e.st.Files[p] == nil {
			s.NotLoaded = append(s.NotLoaded, FileNote{p, e.blocked[p]})
		}
	}
	for _, p := range e.tracked() {
		f := e.st.Files[p]
		if f.Conflict != nil {
			s.Conflicts = append(s.Conflicts, Conflict{Path: p, Why: f.Conflict.Why, Mine: f.Conflict.Mine, Theirs: f.Conflict.Theirs})
		} else if f.Large {
			s.NotLoaded = append(s.NotLoaded, FileNote{p, "it is too large"})
		} else if why := e.behind(p, f); why != "" {
			s.NotLoaded = append(s.NotLoaded, FileNote{p, why})
		}
	}
	for _, p := range sortedKeys(e.st.MainConflicts) {
		if m := e.st.MainConflicts[p]; m.Pick == "" {
			s.Conflicts = append(s.Conflicts, Conflict{Path: p, Why: m.Why, Mine: m.Draft, Theirs: m.Main, Main: true})
		}
	}
	e.pub.setStatus(s)
}

// behind says why the folder does not have the server's version of p, "" when
// it does or that is not known.
func (e *Engine) behind(p string, f *fileState) string {
	if e.server == nil || f.Base == e.server[p].Version {
		return ""
	}
	if why := e.blocked[p]; why != "" {
		return why
	}
	return "it is being edited"
}

// change tells of files the engine changed.
func (e *Engine) change(cs []FileChange) {
	if len(cs) == 0 {
		return
	}
	for i := range cs {
		cs[i].File = filepath.Join(e.cfg.Root, filepath.FromSlash(cs[i].Path))
	}
	e.pub.setFiles(cs)
}
