package projectsync

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Config says what an Engine keeps level with what. Root, State, Server and
// Remote are required.
type Config struct {
	// Root is the folder that stands for the repository's root. It belongs to
	// this project alone: two projects (or two servers) never share a Root,
	// because files above the project's folder would be taken for each other's.
	// The engine keeps a file of its own there (markerName), to know the folder by.
	Root string
	// State is the state file, outside the project's folder. Losing it loses no
	// work, but every file that differs from the server becomes a conflict.
	State string
	// Server names the server and repository, for telling whose state it is.
	Server string
	// Project is the project's folder in the repository, "" for its root.
	Project string
	// Draft is the draft to open when there is no state yet, "" for the main
	// version. With a state, the state's draft stays; use SwitchDraft.
	Draft string
	// DraftName is what new drafts are called; a random end is added.
	DraftName string
	Remote    Remote

	// Busy reports whether the app holds edits for a file that it has not saved.
	// Such a file is not replaced on the disk until it is saved. It is called
	// from the engine's goroutines, with a repository path, and must not wait for
	// the UI. Nil: never.
	Busy func(path string) bool
	// Swap puts the file at tmp in the place of the one at path, or removes path
	// when tmp is "", if path is still the file old describes (nil: no file), and
	// answers false when it is not. A file system that can do this as one step
	// should; without Swap a file saved in the instant between looking and
	// replacing would be lost.
	Swap func(tmp, path string, old fs.FileInfo) (bool, error)

	// Stored waits until what was written so far is there for good, on a file system
	// where that takes a moment longer than the write. The engine calls it before a commit
	// goes out, whose answer may never be seen, and at the end of every call. An error,
	// because there is no room perhaps, stops neither, and after a few seconds ctx ends
	// and they go on too. Nil: a write is enough.
	Stored func(ctx context.Context) error

	// OnStatus has the terms of Engine.OnStatus, and is called from the start, so
	// that it sees the files arrive while Open loads them. Nil: nobody listens.
	OnStatus func(Status)

	// MaxFile is the size up to which files are loaded and sent (default 5 MiB,
	// the server's own limit for one answer).
	MaxFile int64
	// MaxSend bounds the body of one commit (default 7 MiB; the channel to the
	// plugin takes messages of 8 MiB).
	MaxSend int64

	// Debounce is how long after the last change it is sent (1.5 s), Settle how
	// long a file must stand still before it is touched (250 ms; negative: trust
	// no file times and read everything at every scan), ScanEvery how often the
	// folder is searched for changes nobody told of (10 s), PullEvery how often
	// the server is asked while visible (1 min), RetryMin and RetryMax the pauses
	// after failures (2 s, doubling, to 1 min).
	Debounce, Settle, ScanEvery, PullEvery, RetryMin, RetryMax time.Duration
}

func (c *Config) defaults() {
	for _, d := range []struct {
		v   *time.Duration
		def time.Duration
	}{
		{&c.Debounce, 1500 * time.Millisecond}, {&c.Settle, 250 * time.Millisecond},
		{&c.ScanEvery, 10 * time.Second}, {&c.PullEvery, time.Minute},
		{&c.RetryMin, 2 * time.Second}, {&c.RetryMax, time.Minute},
	} {
		if *d.v == 0 {
			*d.v = d.def
		}
	}
	if c.MaxFile <= 0 {
		c.MaxFile = 5 << 20
	}
	if c.MaxSend <= 0 {
		c.MaxSend = 7 << 20
	}
	if c.Busy == nil {
		c.Busy = func(string) bool { return false }
	}
}

// Side is one side of a conflict.
type Side string

// The sides. Mine is the file in this folder; Theirs the server's.
const (
	Mine   Side = "mine"
	Theirs Side = "theirs"
)

// Errors of the engine itself.
var (
	// ErrOtherProject: the state file belongs to another project or server.
	// Nothing was touched.
	ErrOtherProject = errors.New("projectsync: the state file is another project's")
	// ErrAlreadyOpen: this program has an engine on that state file.
	ErrAlreadyOpen = errors.New("projectsync: the project is open already")
	// ErrClosed: the engine was closed.
	ErrClosed = errors.New("projectsync: closed")
	// ErrNothingToPublish: there is no draft.
	ErrNothingToPublish = errors.New("there is nothing to publish")
	// ErrMaybeSent: a change that was to start a draft got no answer, there is no such draft,
	// and nobody can tell whether it was published or discarded since, or never made. The
	// changes are kept here; Flush sends them again.
	ErrMaybeSent = errors.New("nobody can tell whether the server got it")
	// ErrNoConflict: Resolve was asked for a file that is in no conflict.
	ErrNoConflict = errors.New("projectsync: the file is in no conflict")
	// ErrChangedAgain: what the person was shown is no longer how it is, so what
	// they said about it was not carried out. Show them again.
	ErrChangedAgain = errors.New("it has changed since it was shown")
)

// UnsentError is why something that needs everything on the server first did not
// happen: these files have changes that are not there, each with the reason.
type UnsentError struct {
	Files []FileNote
}

// Error implements error.
func (e *UnsentError) Error() string {
	if len(e.Files) == 1 {
		return fmt.Sprintf("%s is not on the server: %s", e.Files[0].Path, e.Files[0].Why)
	}
	return fmt.Sprintf("%d files are not on the server; %s: %s", len(e.Files), e.Files[0].Path, e.Files[0].Why)
}

// BusyError refuses to replace files the app holds unsaved edits for.
type BusyError struct{ Paths []string }

// Error implements error.
func (e *BusyError) Error() string {
	return "there are unsaved edits in " + strings.Join(e.Paths, ", ")
}

// Engine keeps a folder and a draft on the server level. See the package
// comment.
//
// Methods that say they block do so on the server and the disk: call them on a
// goroutine of their own, never on the UI's. They run one after another. The
// others return at once.
type Engine struct {
	cfg  Config
	ctx  context.Context // ends with Close
	stop context.CancelFunc
	op   chan struct{} // holds one token; who has it owns the fields below
	// cut ends the running operation, if there is one.
	cut atomic.Pointer[context.CancelFunc]

	st      *state
	file    stateFile
	disk    *disk
	server  map[string]ListedFile // the last listing; nil before there was one
	seen    string                // a commit that has all of it
	skipped []FileNote            // files of the server that are left alone
	blocked map[string]string     // why the last attempt to write a file failed
	refused map[string]string     // files the server would not take, by "path version"
	toLoad  int                   // files being fetched, and how many are here
	loaded  int
	lastErr error         // the last call to the server failed so
	wait    time.Duration // the pause after it
	retry   time.Time

	poke      chan struct{}
	refresh   chan struct{}
	partFiles int           // the constant, less in some tests
	partSize  int64         // Config.MaxSend, less once the server took less
	storeTime time.Duration // the constant, less in some tests
	noted     noted
	visible   chan bool
	strays    map[string]time.Time // ignored files that are new, and since when
	pub       publisher
	closeOne  sync.Once
}

// noted is when NotifyChanged was called since the last look.
type noted struct {
	mu          sync.Mutex
	first, last time.Time
}

// open holds the state files of this program's engines.
var open sync.Map

// Open makes the folder level with the server and returns the engine for it.
// Changes in the folder that were never sent are kept and wait to be sent. It
// blocks; ctx bounds only the opening.
//
// When the server cannot be reached and the project was loaded before, the
// engine opens all the same, with the files as they are and the error in its
// Status. Call Run to keep going, and Close.
//
// A folder that is missing or has none of its files, while the state knows some,
// was lost by accident and is loaded again. No deletion is read from it.
//
// **Requires:** Root and State belong to this project on this server alone.
// **On error:** ErrOtherProject, ErrAlreadyOpen, an error of the disk, or the
// server's when the project cannot be loaded; there is no engine, what was
// loaded stays for the next try.
func Open(ctx context.Context, cfg Config) (*Engine, error) {
	if cfg.Remote == nil {
		return nil, errors.New("projectsync: Remote is required")
	}
	e, err := openFolder(cfg)
	if err != nil {
		return nil, err
	}
	err = e.do(ctx, PhaseOpening, func(ctx context.Context) error {
		err := e.pull(ctx, true)
		if err != nil && e.st.Loaded && ctx.Err() == nil {
			e.note(err)
			return nil
		}
		return err
	})
	if err != nil {
		e.Close()
		return nil, err
	}
	return e, nil
}

// Unsent lists the files of a project that is not open whose changes are not on
// the server, by path, and apart from them those that never go there because a
// .gitignore excludes them (Status.Ignored). Whoever deletes the folder deletes
// the only copy of both. It asks no server (cfg needs no Remote).
//
// **On error:** as Open, or ErrNotCompared; there may be changes then.
func Unsent(cfg Config) (waiting, ignored []string, err error) {
	e, err := openFolder(cfg)
	if err != nil {
		return nil, nil, err
	}
	defer e.Close()
	return e.onlyHere()
}

// Unsent is the function Unsent for a project that is open. It cuts a running call
// short, looks at the folder and asks no server, so it answers soon also when the server
// does not. It blocks.
//
// **On error:** ErrClosed, ErrNotCompared or the disk's; there may be changes then.
func (e *Engine) Unsent() (waiting, ignored []string, err error) {
	for {
		if cut := e.cut.Load(); cut != nil {
			(*cut)()
		}
		select {
		case e.op <- struct{}{}:
			defer func() { <-e.op }()
			if err := e.scan(); err != nil {
				return nil, nil, err
			}
			if err := e.save(); err != nil {
				return nil, nil, err
			}
			return e.onlyHere()
		case <-e.ctx.Done():
			return nil, nil, ErrClosed
		case <-time.After(20 * time.Millisecond): // the next one was quicker
		}
	}
}

// openFolder is the part of Open that needs no server.
func openFolder(cfg Config) (*Engine, error) {
	if cfg.Root == "" || cfg.State == "" {
		return nil, errors.New("projectsync: Root and State are required")
	}
	if cfg.Project != "" && unsafePath(cfg.Project) != "" {
		return nil, fmt.Errorf("projectsync: %q is not a folder of the repository", cfg.Project)
	}
	cfg.defaults()
	var err error
	if cfg.Root, err = filepath.Abs(cfg.Root); err != nil {
		return nil, fmt.Errorf("projectsync: %w", err)
	}
	if cfg.State, err = filepath.Abs(cfg.State); err != nil {
		return nil, fmt.Errorf("projectsync: %w", err)
	}
	if rel, err := filepath.Rel(filepath.Join(cfg.Root, filepath.FromSlash(cfg.Project)), cfg.State); err == nil && filepath.IsLocal(rel) {
		return nil, errors.New("projectsync: the state file must be outside the project's folder")
	}
	if _, taken := open.LoadOrStore(cfg.State, true); taken {
		return nil, ErrAlreadyOpen
	}
	e := &Engine{
		cfg: cfg, op: make(chan struct{}, 1), poke: make(chan struct{}, 1), refresh: make(chan struct{}, 1), visible: make(chan bool, 1),
		blocked: map[string]string{}, refused: map[string]string{}, file: stateFile{path: cfg.State},
		partFiles: partFiles, partSize: cfg.MaxSend, storeTime: storeTime, disk: newDisk(cfg.Root, scope{cfg.Project}, cfg.Settle, cfg.Swap),
	}
	e.ctx, e.stop = context.WithCancel(context.Background())
	if cfg.OnStatus != nil {
		e.OnStatus(cfg.OnStatus)
	}
	if err := e.load(); err != nil {
		e.Close()
		return nil, err
	}
	return e, nil
}

func (e *Engine) load() error {
	st, raw, err := loadState(e.cfg.State)
	fresh := errors.Is(err, errNoState)
	switch {
	case fresh:
		st = &state{Format: stateFormat, Server: e.cfg.Server, Project: e.cfg.Project, Draft: e.cfg.Draft,
			Files: map[string]*fileState{}, Main: map[string]mainFile{}, MainConflicts: map[string]*mainConflict{}, Removals: map[string]string{}}
	case err != nil:
		return err
	case st.Server != e.cfg.Server || st.Project != e.cfg.Project:
		return ErrOtherProject
	}
	e.st, e.file.last = st, raw
	if err := os.MkdirAll(e.disk.full(e.cfg.Project), 0o755); err != nil {
		return fmt.Errorf("projectsync: %w", err)
	}
	e.disk.removeTemps()
	if err := e.disk.scan(e.tracked(), true); err != nil {
		return err
	}
	if raw == nil { // what was sent after this older state is not known
		st.Listed = ""
	}
	e.finishWrites()
	if err := e.checkFolder(); err != nil {
		return err
	}
	e.restoreLost(!fresh && raw == nil)
	return e.save()
}

// finishWrites settles what a crash left open: a file that has the version the
// engine was about to give it was written.
func (e *Engine) finishWrites() {
	for p, f := range e.st.Files {
		if f.Next == nil {
			continue
		}
		if v, known := e.disk.version(p); known && v == f.Next.Local {
			*f = fileState{Base: f.Next.Base}
			e.replaced(p)
		}
		f.Next = nil
	}
}

// restoreLost has every missing file loaded again when none is left at all, or
// when the state is an older one: then what it says of missing files may be
// from before they were lost, and a file that comes back does less harm than one
// that is deleted for everybody.
func (e *Engine) restoreLost(older bool) {
	if !older && (e.disk.any() || len(e.disk.odd) > 0) {
		return
	}
	for p, f := range e.st.Files {
		if v, known := e.disk.version(p); known && v == "" && (f.Base != "" || len(f.Sent) > 0) &&
			!f.Large && !f.Gone && (f.Conflict == nil || f.Conflict.Mine != "") {
			none := ""
			f.Drop, f.Lost, f.Conflict = &none, false, nil
			e.st.Head = ""
		}
	}
}

// Close ends the engine: calls that are running are cut short, and whether they
// got through is settled at the next Open. It sends nothing; call Flush before.
// It blocks until the running call has ended.
func (e *Engine) Close() {
	e.closeOne.Do(func() {
		e.stop()
		e.op <- struct{}{} // never given back
		open.Delete(e.cfg.State)
	})
}

// do runs fn as the one operation, under ctx and until Close, and tells the
// subscribers how it went.
func (e *Engine) do(ctx context.Context, ph Phase, fn func(context.Context) error) error {
	select {
	case e.op <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	case <-e.ctx.Done():
		return ErrClosed
	}
	defer func() { <-e.op }()
	if e.ctx.Err() != nil {
		return ErrClosed
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	e.cut.Store(&cancel)
	defer context.AfterFunc(e.ctx, cancel)()
	if ph != phaseLooking {
		e.lastErr = nil
		e.tell(ph)
	}
	err := fn(ctx)
	if serr := e.save(); err == nil {
		err = serr
	}
	e.stored(ctx)
	if err != nil && e.ctx.Err() != nil {
		return ErrClosed
	}
	if err != nil {
		e.note(err)
	}
	if e.lastErr == nil {
		e.wait, e.retry = 0, time.Time{}
	}
	e.tell(PhaseIdle)
	return err
}

// storeTime is how long a call waits for Config.Stored.
const storeTime = 5 * time.Second

func (e *Engine) stored(ctx context.Context) {
	if e.cfg.Stored != nil {
		ctx, cancel := context.WithTimeout(ctx, e.storeTime)
		defer cancel()
		_ = e.cfg.Stored(ctx)
	}
}

// note keeps an error for Status, and lengthens the pause before the next try
// when it is one that waiting may cure.
func (e *Engine) note(err error) {
	var unsent *UnsentError
	var busy *BusyError
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded),
		errors.As(err, &unsent), errors.As(err, &busy), errors.Is(err, ErrNothingToPublish), errors.Is(err, ErrNoConflict),
		errors.Is(err, ErrChangedAgain):
		return // an answer to the caller, not a state of things
	}
	e.lastErr = err
	switch {
	case errors.Is(err, ErrSignedOut), errors.Is(err, ErrDenied), errors.Is(err, ErrTooOld), errors.Is(err, ErrTooLarge):
		e.wait = e.cfg.RetryMax
	default:
		e.wait = min(max(e.wait*2, e.cfg.RetryMin), e.cfg.RetryMax)
	}
	e.retry = time.Now().Add(e.wait)
}

func (e *Engine) save() error { return e.file.save(e.st) }

// tracked lists the files the state knows.
func (e *Engine) tracked() []string {
	out := make([]string, 0, len(e.st.Files))
	for p := range e.st.Files {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// fileOf returns what is known of p, making room for it.
func (e *Engine) fileOf(p string) *fileState {
	f := e.st.Files[p]
	if f == nil {
		f = &fileState{}
		e.st.Files[p] = f
	}
	return f
}

// NotifyChanged tells the engine that something in the folder changed. Any
// goroutine may call it, for one's own writes and for the engine's; it returns
// at once. A change nobody tells of is found by the next scan.
func (e *Engine) NotifyChanged() {
	now := time.Now()
	e.noted.mu.Lock()
	if e.noted.first.IsZero() {
		e.noted.first = now
	}
	e.noted.last = now
	e.noted.mu.Unlock()
	select {
	case e.poke <- struct{}{}:
	default:
	}
}

// Exclusive runs fn, which reads or writes files of the folder, as one step for
// the engine: meanwhile it neither looks at the folder nor writes in it. So what
// fn writes is sent together, and a file fn has just read is still the same when
// it writes it. fn is short and calls no method of the engine but NotifyChanged.
// Exclusive waits at most for a look at the folder, never for the server, so the
// UI may call it.
func (e *Engine) Exclusive(fn func() error) error {
	e.disk.mu.Lock()
	defer e.disk.mu.Unlock()
	return fn()
}

// Refresh has Run ask the server for changes now instead of at the next round,
// if anybody is looking (SetVisible). It returns at once.
func (e *Engine) Refresh() {
	select {
	case e.refresh <- struct{}{}:
	default:
	}
}

// SetVisible says whether anybody is looking. Hidden, the server is not asked
// for changes by others; coming back asks at once. It returns at once. An
// engine starts visible.
func (e *Engine) SetVisible(v bool) {
	for {
		select {
		case e.visible <- v:
			return
		default:
			select { // the older word no longer counts
			case <-e.visible:
			default:
			}
		}
	}
}

// Run sends and fetches changes until ctx ends or Close. It blocks; run it once,
// on its own goroutine.
func (e *Engine) Run(ctx context.Context) {
	visible := true
	scanAt := time.Now()
	pullAt := scanAt.Add(e.cfg.PullEvery)
	var sendAt time.Time // zero: nothing to send
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		// After a failure nothing goes to the server before its time.
		retry := e.pub.last().Retry
		send, pull := later(sendAt, retry), later(pullAt, retry)
		next := scanAt
		if !sendAt.IsZero() && send.Before(next) {
			next = send
		}
		if visible && pull.Before(next) {
			next = pull
		}
		timer.Reset(max(time.Until(next), 0))
		select {
		case <-ctx.Done():
			return
		case <-e.ctx.Done():
			return
		case v := <-e.visible:
			if v && !visible {
				_ = e.Pull(ctx)
				pullAt = time.Now().Add(e.cfg.PullEvery)
				scanAt = time.Now()
			}
			visible = v
			continue
		case <-e.refresh:
			pullAt = time.Now()
			continue
		case <-e.poke:
			// The last change starts the clock again, but not for ever.
			e.noted.mu.Lock()
			sendAt = e.noted.last.Add(e.cfg.Debounce)
			if limit := e.noted.first.Add(10 * e.cfg.Debounce); limit.Before(sendAt) {
				sendAt = limit
			}
			e.noted.mu.Unlock()
			scanAt = time.Now() // so that Status says at once that something waits
			continue
		case <-timer.C:
		}
		now := time.Now()
		switch {
		case !sendAt.IsZero() && !now.Before(send):
			sendAt = time.Time{}
			e.noted.mu.Lock()
			e.noted.first = time.Time{}
			e.noted.mu.Unlock()
			_ = e.do(ctx, PhaseSending, func(ctx context.Context) error {
				if err := e.settle(ctx); err != nil {
					return err
				}
				return e.deliver(ctx)
			})
		case visible && !now.Before(pull):
			pullAt = now.Add(e.cfg.PullEvery)
			_ = e.Pull(ctx)
		case !now.Before(scanAt):
			scanAt = now.Add(e.cfg.ScanEvery)
			_ = e.do(ctx, phaseLooking, func(context.Context) error { return e.scan() })
		}
		// Whatever the look at the folder found, told of or not, is sent.
		s := e.pub.last()
		if s.sendable > 0 && sendAt.IsZero() {
			sendAt = time.Now().Add(e.cfg.Debounce)
		}
		if s.behind && s.Err != nil && s.Retry.Before(pullAt) {
			pullAt = s.Retry // it stopped halfway: do not wait for the next round
		}
		if s.unsettled {
			if at := time.Now().Add(max(e.cfg.Settle, 10*time.Millisecond)); at.Before(scanAt) {
				scanAt = at
			}
		}
	}
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// scan looks at the folder.
func (e *Engine) scan() error {
	if err := e.disk.scan(e.tracked(), false); err != nil {
		return err
	}
	return e.checkFolder()
}

// checkFolder compares the folder with what the state says of files that are missing. It
// finds out whether somebody made one in the place of one that was not loaded
// (fileState.Large), and whether files disappeared without anybody deleting them: all of
// them, when this is not the folder the state speaks of, or many (noteLost). Whoever asks
// what is only here needs both.
//
// **Requires:** the folder was scanned just now. A loss after that shows next time.
// **Ensures:** in a new folder no file has a base but those whose version this
// folder is known to have had, and the missing ones are loaded again. The state
// says so before the folder gets its new id, so a stop in between is a loss again.
func (e *Engine) checkFolder() error {
	for p, f := range e.st.Files {
		if v, known := e.disk.version(p); f.Large && known && v != "" && v != f.Base {
			// They have not seen the server's.
			*f = fileState{Conflict: &conflict{Mine: v, Theirs: f.Base, Why: whyBothAdded}}
		}
	}
	marker := e.disk.full(markerName)
	raw, err := os.ReadFile(marker)
	if err != nil && !missing(err) {
		return fmt.Errorf("projectsync: %w", err)
	}
	id := string(raw)
	if e.st.Folder == "" {
		e.st.Folder = id // the state is new
	}
	if id != "" && id == e.st.Folder {
		e.noteLost()
		e.noteStrays()
		return nil
	}
	if e.st.Folder != "" {
		e.st.Head = ""
		for _, p := range e.tracked() {
			f := e.st.Files[p]
			v, known := e.disk.version(p)
			switch {
			case f.Large, known && f.had(v):
			case known && v == "":
				none := ""
				*f = fileState{Base: f.Base, Drop: &none}
			default:
				e.anew(p) // if the server has one too, both added it
			}
		}
		// Also a file that only a send still knows of was lost, not deleted.
		for _, s := range e.st.Sends {
			for p, sent := range s.Files {
				if v, known := e.disk.version(p); known && v == "" && sent.Version != "" {
					e.replaced(p)
				}
			}
		}
	}
	e.st.Folder = rand.Text()
	if err := e.save(); err != nil {
		return err
	}
	if err := os.MkdirAll(e.disk.root, 0o755); err != nil {
		return fmt.Errorf("projectsync: %w", err)
	}
	tmp, err := writeTemp(e.disk.root, []byte(e.st.Folder), 0o644)
	if err == nil {
		err = os.Rename(tmp, marker)
	}
	if err != nil {
		return fmt.Errorf("projectsync: %w", err)
	}
	return nil
}

// settle scans until nothing in the folder is in the middle of being written,
// for a while at most.
func (e *Engine) settle(ctx context.Context) error {
	for i := 0; ; i++ {
		if err := e.scan(); err != nil {
			return err
		}
		if e.cfg.Settle <= 0 || !e.disk.unsettled() || i == 20 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(e.cfg.Settle/2 + time.Millisecond):
		}
	}
}

// newDraftName names a draft that nobody else can have named: the engine finds
// it again by its name when the answer to its creation is lost. The server makes
// names of at most 60 letters, digits and dashes and adds "-2" to a taken one.
func (e *Engine) newDraftName() string {
	name := e.cfg.DraftName
	if name == "" {
		name = path.Base("/" + e.cfg.Project)
	}
	var sb strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			sb.WriteRune(r)
		} else if s := sb.String(); s != "" && !strings.HasSuffix(s, "-") {
			sb.WriteByte('-')
		}
	}
	name = strings.Trim(sb.String()[:min(sb.Len(), 40)], "-")
	if name == "" {
		name = "project"
	}
	var b [5]byte
	_, _ = rand.Read(b[:]) // never fails
	return name + "-" + hex.EncodeToString(b[:])
}
