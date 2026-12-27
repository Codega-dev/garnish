package serverproject

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/atomicfile"
	"example.com/garnish/app/projectfs"
	"example.com/garnish/app/projectsync"
	"example.com/garnish/app/session"
)

// Storage is where the browser keeps a person's copy: app/projectfs, or a folder in a
// test. Its functions have the terms of projectfs. Swap and Flush may be nil on a disk.
type Storage struct {
	Root       string
	Mount      func(ctx context.Context, user string) error
	Unmount    func(ctx context.Context) error
	Erase      func(ctx context.Context) error
	Flush      func(ctx context.Context) error
	Swap       func(tmp, path string, old fs.FileInfo) (bool, error)
	SetUnsent  func(bool)
	Persistent func() bool
	LastError  func() error
	OnStatus   func(fn func()) (stop func())
}

// Browser is the storage of the browser build.
func Browser() Storage {
	return Storage{Root: projectfs.Root, Mount: projectfs.Mount, Unmount: projectfs.Unmount, Erase: projectfs.Erase,
		Flush: projectfs.Flush, Swap: projectfs.Swap, SetUnsent: projectfs.SetUnsent, Persistent: projectfs.Persistent,
		LastError: projectfs.LastError, OnStatus: projectfs.OnStatus}
}

// Config is what a Host works with. All but Watch and Tune are required.
type Config struct {
	Storage Storage
	// Remote is the server as the person with that token (their API key) sees it. token
	// may be asked from any goroutine.
	Remote func(token func() string) projectsync.Remote
	// Server names the server and its repository.
	Server string
	// Busy reports whether a tab holds edits for a file (its path on the disk) that it
	// has not saved. Any goroutine calls it, and it must not wait for the UI.
	Busy func(file string) bool
	// Watch calls changed whenever the main version changed on the server, until ctx
	// ends or the server says that this person may not know. It blocks. Nil: nobody
	// tells, and the engine asks now and then.
	Watch func(ctx context.Context, token string, changed func())
	// Tune changes how often the engine does things, in tests.
	Tune func(*projectsync.Config)
}

// Project is a project of the server that is open.
type Project struct {
	Folder string // in the repository, "" for its root
	Dir    string // on the disk
}

// Opening is how far a project that is being opened has got.
type Opening struct {
	Folder         string
	Loaded, ToLoad int
}

// State is a Host's state at one moment.
type State struct {
	User     string // whose copy is there, "" for nobody's
	NoCopy   error  // why the copy of the person who is signed in is not there
	Project  *Project
	Opening  *Opening
	Sync     projectsync.Status // of Project
	Storage  error              // why the browser does not keep what is written, nil when it does
	Unstored bool               // closing the tab loses what is not on the server
}

// Errors of a Host.
var (
	// ErrNoProject: no project is open.
	ErrNoProject = errors.New("no project is open")
	// ErrNoCopy: nobody's copy is there, see State.NoCopy.
	ErrNoCopy = errors.New("this browser has no place for projects at the moment")
	// ErrNotKept: SignOut would lose changes, because the browser does not store them.
	ErrNotKept = errors.New("this browser cannot keep the changes")
	// ErrLeaving: the person is signing out, and what would be saved now might be erased.
	ErrLeaving = errors.New("you are signing out")
	// ErrExists: Create was asked for a folder that has files already.
	ErrExists = errors.New("the repository has a folder of this name already")
	// ErrAnother: DoOn was asked for a project or a draft that is not open any more.
	ErrAnother = errors.New("another project or version is open")
)

// Host is one person's projects in this browser, and the one that is open. Methods that
// block run one after another; none of them may run on the UI goroutine.
type Host struct {
	cfg    Config
	remote projectsync.Remote
	turn   chan struct{} // holds a token; who has it may change user and open

	mu      sync.Mutex
	state   State
	token   string // of state.User
	open    *opened
	files   []projectsync.FileChange
	changed bool
	hidden  bool
	leaving bool   // signOut has begun to count
	stop    func() // the storage's OnStatus

	storeTime time.Duration // the constant, less in a test
}

// opened is the open project.
type opened struct {
	Project
	engine *projectsync.Engine
	end    context.CancelFunc // of Run and Watch
}

// New returns a Host with nobody's copy.
func New(cfg Config) *Host {
	h := &Host{cfg: cfg, turn: make(chan struct{}, 1), storeTime: storeTime}
	h.remote = cfg.Remote(h.key)
	h.stop = cfg.Storage.OnStatus(func() { h.update(func() {}) })
	session.SetPerson(cfg.Storage.Root, "")
	return h
}

// key is the token of the person whose copy is there. It is not the one of whoever has
// just signed in: nobody's changes are sent in the name of another.
func (h *Host) key() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.token
}

// Remote is the server as the person sees it whose copy is there.
func (h *Host) Remote() projectsync.Remote { return h.remote }

// update changes the state, and brings what depends on it up to date.
func (h *Host) update(fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn()
	s := &h.state
	session.SetPerson(h.cfg.Storage.Root, s.User)
	s.Storage, s.Unstored = h.cfg.Storage.LastError(), false
	unsent := h.open != nil && (!s.Sync.Saved() || len(s.Sync.Ignored) > 0)
	if unsent {
		s.Unstored = s.Storage != nil || !h.cfg.Storage.Persistent()
	}
	if s.User != "" {
		h.cfg.Storage.SetUnsent(unsent)
	}
	h.changed = true
}

// State returns the state as it is. It returns at once.
func (h *Host) State() State {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state
}

// Changed reports whether anything happened since it was last asked: the state is
// another one, or files is not empty. Those are files the engine wrote or removed on the
// disk. It returns at once.
func (h *Host) Changed() (files []projectsync.FileChange, yes bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	files, yes = h.files, h.changed
	h.files, h.changed = nil, false
	return files, yes
}

// begin waits for the turn to change what is mounted and open.
func (h *Host) begin(ctx context.Context) (end func(), err error) {
	select {
	case h.turn <- struct{}{}:
		return func() { <-h.turn }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// SignIn brings the copy of the person who has that token; who finds out their id.
// Another person's copy goes first, as with SignOut and with that person's own token. It
// blocks.
//
// **On error:** State.NoCopy says it too. projectfs.ErrOtherTab: another tab of this
// browser has the copy; close it and call again.
func (h *Host) SignIn(ctx context.Context, token string, who func(ctx context.Context, token string) (string, error)) error {
	end, err := h.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	user, err := who(ctx, token)
	if err != nil {
		h.update(func() { h.state.NoCopy = err })
		return err
	}
	if h.State().User == user {
		h.update(func() { h.state.NoCopy, h.token = nil, token })
		return nil
	}
	if h.State().User != "" {
		if _, err := h.signOut(ctx, false); err != nil {
			h.update(func() { h.state.NoCopy = err })
			return err
		}
	}
	err = h.cfg.Storage.Mount(ctx, user)
	h.update(func() {
		h.state.NoCopy = err
		if err == nil {
			h.state.User, h.token = user, token
		}
	})
	return err
}

// flushTime is how long leaving a project waits for its changes to be sent, storeTime how
// long signing out waits for the browser to store what is left.
const (
	flushTime = 10 * time.Second
	storeTime = 5 * time.Second
)

// Kept is what only this browser has of a person's projects, or may have.
type Kept struct {
	// Changes counts the files with changes that the server is not known to have, and as
	// one each project that nobody could compare with it since the last change went out.
	Changes int
	Ignored []string // files that a .gitignore excludes, which are never sent
}

// Any reports whether there is anything.
func (k Kept) Any() bool { return k.Changes > 0 || len(k.Ignored) > 0 }

// SignOut sends what can be sent and takes the person's copy away. When kept is Any, the
// copy is stored for the next time they sign in, else it is erased: only when the server
// has shown that it has everything (projectsync.ErrNotCompared). With lose it is erased
// in any case. It blocks. The page may go away as soon as it returns: the copy is stored or
// erased by then.
//
// **On error:** ErrNotKept: the browser would not store what is kept, or not in time. It is
// all there still, and the project is open, unless a file was written in the very last moment.
// After another error the copy may still be there.
func (h *Host) SignOut(ctx context.Context, lose bool) (kept Kept, err error) {
	end, err := h.begin(ctx)
	if err != nil {
		return Kept{}, err
	}
	defer end()
	return h.signOut(ctx, lose)
}

func (h *Host) signOut(ctx context.Context, lose bool) (kept Kept, err error) {
	if h.State().User == "" {
		h.update(func() { h.state.NoCopy = nil })
		return Kept{}, nil
	}
	h.send(ctx)
	// The status is from before the last calls, or from long ago when the server does not
	// answer. So the files are looked at, and what is saved from here on is refused.
	h.update(func() { h.leaving = true })
	defer h.update(func() { h.leaving = false })
	notKept := func() error {
		if lose || !kept.Any() {
			return nil
		}
		return h.stored(ctx)
	}
	kept = h.unsent()
	if err := notKept(); err != nil {
		return kept, err
	}
	last := h.State().Project
	h.close()
	if last != nil {
		// Not everybody who writes files goes through Exclusive.
		kept = h.unsent(last.Folder)
		if err := notKept(); err != nil {
			return kept, err
		}
	}
	// What is in memory only is not all that the browser may have of this person.
	if lose || !kept.Any() && h.cfg.Storage.Persistent() {
		err = h.cfg.Storage.Erase(ctx)
	} else {
		err = h.cfg.Storage.Unmount(ctx)
	}
	h.update(func() {
		if err == nil {
			h.state, h.token = State{}, ""
		}
	})
	return kept, err
}

// stored waits until the copy, as it is now, will be there after the page is gone.
//
// **On error:** ErrNotKept, with the browser's reason. Taking too long is one.
func (h *Host) stored(ctx context.Context) error {
	var err error
	if h.cfg.Storage.Flush != nil {
		soon, cancel := context.WithTimeout(ctx, h.storeTime)
		err = h.cfg.Storage.Flush(soon)
		cancel()
	}
	if err == nil {
		err = h.cfg.Storage.LastError()
	}
	switch {
	case err != nil && ctx.Err() != nil && errors.Is(err, ctx.Err()):
		return err
	case err != nil:
		return fmt.Errorf("%w: %w", ErrNotKept, err)
	case !h.cfg.Storage.Persistent():
		return ErrNotKept
	}
	return nil
}

// send sends the open project's changes, unless they are held because the draft they
// were in is gone, or nobody can tell whether there was one: then it is up to the person to
// make a new one of them.
func (h *Host) send(ctx context.Context) {
	h.mu.Lock()
	err := h.state.Sync.Err
	o, held := h.open, errors.Is(err, projectsync.ErrDraftGone) || errors.Is(err, projectsync.ErrMaybeSent)
	h.mu.Unlock()
	if o == nil || held {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, flushTime)
	defer cancel()
	_ = o.engine.Flush(ctx) // what is left over is in the status
}

// unsent finds the files of all projects that the server is not known to have as they are. A
// project that cannot be read, or that was not compared with the server, counts as one, and
// so does a state that projects.json does not know: they are not known to have none. It looks at the files as they are now, those
// of the open project too, and cuts a call of its engine short. more are folders that
// projects.json may not know.
func (h *Host) unsent(more ...string) Kept {
	k := Kept{}
	count := func(waiting, ignored []string, err error) {
		if err != nil {
			k.Changes++
		}
		k.Changes += len(waiting)
		k.Ignored = append(k.Ignored, ignored...)
	}
	h.mu.Lock()
	o := h.open
	h.mu.Unlock()
	if o != nil {
		count(o.engine.Unsent())
		more = append(more, o.Folder)
	}
	states, _ := filepath.Glob(filepath.Join(h.cfg.Storage.Root, "*.json"))
	unknown := map[string]bool{}
	for _, file := range states {
		unknown[file] = file != h.indexFile()
	}
	folders := append(h.index().Folders, more...)
	slices.Sort(folders)
	for _, folder := range slices.Compact(folders) {
		delete(unknown, h.root(folder)+".json")
		if o == nil || folder != o.Folder {
			count(projectsync.Unsent(h.syncConfig(folder)))
		}
	}
	for _, yes := range unknown {
		if yes {
			k.Changes++
		}
	}
	return k
}

// close ends the open project. It sends nothing.
func (h *Host) close() {
	h.mu.Lock()
	o := h.open
	h.mu.Unlock()
	if o == nil {
		return
	}
	o.end()
	o.engine.Close()
	h.update(func() { h.open, h.state.Project, h.state.Sync, h.files = nil, nil, projectsync.Status{}, nil })
}

// index is projects.json.
type index struct {
	Last    *string  `json:"last"` // the folder of the project that was open last
	Folders []string `json:"folders"`
}

func (h *Host) indexFile() string { return filepath.Join(h.cfg.Storage.Root, "projects.json") }

// index reads projects.json. One that is missing or damaged is empty.
func (h *Host) index() index {
	var x index
	b, err := os.ReadFile(h.indexFile())
	if err != nil || json.Unmarshal(b, &x) != nil {
		return index{}
	}
	return x
}

// remember makes the project in folder the last one, nil for none. What the browser does
// not store is in State.Storage.
func (h *Host) remember(folder *string) {
	x := h.index()
	x.Last = folder
	if folder != nil && !slices.Contains(x.Folders, *folder) {
		x.Folders = append(x.Folders, *folder)
	}
	if b, err := json.Marshal(x); err == nil {
		_ = atomicfile.Write(h.indexFile(), b, 0o600)
	}
}

// Last is the folder of the project that this person had open last in this browser. It
// returns at once.
func (h *Host) Last() (folder string, ok bool) {
	if h.State().User == "" {
		return "", false
	}
	if x := h.index(); x.Last != nil {
		return *x.Last, true
	}
	return "", false
}

// Dir is where a project's folder is on the disk, whether it is there or not.
func (h *Host) Dir(folder string) string {
	return filepath.Join(h.root(folder), filepath.FromSlash(folder))
}

func (h *Host) root(folder string) string {
	sum := sha256.Sum256([]byte(h.cfg.Server + "\n" + folder))
	return filepath.Join(h.cfg.Storage.Root, hex.EncodeToString(sum[:6]))
}

func (h *Host) syncConfig(folder string) projectsync.Config {
	root := h.root(folder)
	cfg := projectsync.Config{Root: root, State: root + ".json", Server: h.cfg.Server, Project: folder,
		DraftName: path.Base("/" + folder), Remote: h.remote, Swap: h.cfg.Storage.Swap, Stored: h.cfg.Storage.Flush,
		Busy: func(p string) bool { return h.cfg.Busy(filepath.Join(root, filepath.FromSlash(p))) }}
	if h.cfg.Tune != nil {
		h.cfg.Tune(&cfg)
	}
	return cfg
}

// Open opens the project in a folder of the repository and closes the one that was open,
// whose changes are sent if the server answers. draft names the draft to open it on, ""
// for the main version; nil leaves it where it was in this browser. A project this browser
// has had before opens without the server too. It blocks; State.Opening tells how far
// it is.
//
// **On error:** the project that was open stays open, but for an error of SwitchDraft:
// then the new one is open, on the draft it was on before.
func (h *Host) Open(ctx context.Context, folder string, draft *string) error {
	end, err := h.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	return h.openProject(ctx, folder, draft)
}

func (h *Host) openProject(ctx context.Context, folder string, draft *string) error {
	if h.State().User == "" {
		return ErrNoCopy
	}
	h.mu.Lock()
	o := h.open
	h.mu.Unlock()
	if o == nil || o.Folder != folder {
		fresh, err := h.start(ctx, folder, draft)
		if err != nil {
			return err
		}
		if o != nil {
			h.send(ctx)
			h.close()
		}
		o = fresh
		h.use(o)
		h.remember(&folder)
	}
	if draft == nil || *draft == o.engine.Status().Draft {
		return nil
	}
	return o.engine.SwitchDraft(ctx, *draft)
}

// start opens an engine beside the one that is open.
func (h *Host) start(ctx context.Context, folder string, draft *string) (*opened, error) {
	h.update(func() { h.state.Opening = &Opening{Folder: folder} })
	defer h.update(func() { h.state.Opening = nil })
	cfg := h.syncConfig(folder)
	if draft != nil {
		cfg.Draft = *draft
	}
	o := &opened{Project: Project{Folder: folder, Dir: h.Dir(folder)}}
	cfg.OnStatus = func(s projectsync.Status) {
		h.update(func() {
			if h.open == o {
				h.state.Sync = s
			} else if h.state.Opening != nil {
				h.state.Opening = &Opening{Folder: folder, Loaded: s.Loaded, ToLoad: s.ToLoad}
			}
		})
	}
	var err error
	if o.engine, err = projectsync.Open(ctx, cfg); err != nil {
		return nil, err
	}
	o.engine.OnFiles(func(files []projectsync.FileChange) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.open == o {
			h.files = append(h.files, files...)
			h.changed = true
		}
	})
	return o, nil
}

// use makes o the open project and lets it run.
func (h *Host) use(o *opened) {
	ctx, end := context.WithCancel(context.Background())
	o.end = end
	h.update(func() {
		h.open, h.files = o, nil
		h.state.Project, h.state.Sync = &o.Project, o.engine.Status()
		o.engine.SetVisible(!h.hidden)
	})
	go o.engine.Run(ctx)
	if h.cfg.Watch != nil {
		go h.cfg.Watch(ctx, h.key(), o.engine.Refresh)
	}
}

// CloseProject sends the open project's changes, if the server answers, and closes it.
// What could not be sent stays in this browser. It blocks.
func (h *Host) CloseProject(ctx context.Context) error {
	end, err := h.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	h.send(ctx)
	h.close()
	h.remember(nil)
	return nil
}

// Create makes a new project in a folder of the repository and opens it. scaffold
// writes its files into dir, which does not exist yet. They go to the server like any
// change: into a draft. It blocks.
//
// **Requires:** BadName has nothing to say of folder.
// **On error:** ErrExists, scaffold's, or one of Open. Then there is no such project, and
// the one that was open stays.
func (h *Host) Create(ctx context.Context, folder string, scaffold func(dir string) error) error {
	if why := BadName(folder); why != "" {
		return errors.New(why)
	}
	end, err := h.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	if h.State().User == "" {
		return ErrNoCopy
	}
	l, err := h.remote.List(ctx, "", folder+"/")
	if err != nil {
		return err
	}
	root, dir := h.root(folder), h.Dir(folder)
	if _, err := os.Stat(root + ".json"); len(l.Files) > 0 || err == nil && hasFiles(dir) {
		return ErrExists
	}
	if p := h.State().Project; p != nil && p.Folder == folder {
		h.close() // nothing is left of it, perhaps because its draft was discarded
	}
	// The files are there before the project has a state: a stop halfway leaves what the
	// next Create cleans away.
	clean := func() { _ = os.RemoveAll(root); _ = os.Remove(root + ".json") }
	clean()
	if err = os.MkdirAll(filepath.Dir(dir), 0o755); err == nil {
		err = scaffold(dir)
	}
	main := ""
	if err == nil {
		err = h.openProject(ctx, folder, &main)
	}
	if err != nil && (h.State().Project == nil || h.State().Project.Folder != folder) {
		clean()
	}
	return err
}

func hasFiles(dir string) bool {
	found := errors.New("found")
	return filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			return found
		}
		return nil
	}) == found
}

// BadName says what is wrong with the name of a new project's folder, "" for a good one.
// The scaffold names a Go command after it.
func BadName(name string) string {
	if name == "" {
		return "Give the project a name."
	}
	for part := range strings.SplitSeq(name, "/") {
		good := part != "" && len(part) <= 60 && part[0] >= 'a' && part[0] <= 'z'
		for _, r := range part {
			good = good && (r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_')
		}
		if !good {
			return "Use small letters, digits and dashes, beginning with a letter, such as lab-orders."
		}
	}
	return ""
}

// Do runs fn with the open project's engine, for its methods that block. It blocks.
//
// **On error:** ErrNoProject, or fn's.
func (h *Host) Do(fn func(*projectsync.Engine) error) error {
	h.mu.Lock()
	o := h.open
	h.mu.Unlock()
	if o == nil {
		return ErrNoProject
	}
	return fn(o.engine)
}

// DoOn is Do for what the person decided about one project on one draft, "" for the main
// version.
//
// **On error:** also ErrAnother, when that is not what is open; fn did not run then.
func (h *Host) DoOn(folder, draft string, fn func(*projectsync.Engine) error) error {
	h.mu.Lock()
	o := h.open
	h.mu.Unlock()
	if o == nil || o.Folder != folder || o.engine.Status().Draft != draft {
		return ErrAnother
	}
	return fn(o.engine)
}

// Exclusive runs fn, which reads or writes files of the project, as one step for the
// engine (projectsync.Engine.Exclusive), and has what it wrote sent soon. The UI may call
// it.
//
// **On error:** fn's, or ErrLeaving while the person signs out: fn did not run.
func (h *Host) Exclusive(fn func() error) error {
	h.mu.Lock()
	o, leaving := h.open, h.leaving
	h.mu.Unlock()
	if o == nil {
		if leaving {
			return ErrLeaving
		}
		return fn()
	}
	defer o.engine.NotifyChanged()
	return o.engine.Exclusive(func() error {
		// Asked again inside: whoever is let in here is seen by the last look.
		h.mu.Lock()
		leaving := h.leaving
		h.mu.Unlock()
		if leaving {
			return ErrLeaving
		}
		return fn()
	})
}

// SetVisible says whether the page is in front. When it goes away the changes are sent
// at once, because it may never come back. It returns at once.
func (h *Host) SetVisible(yes bool) {
	h.mu.Lock()
	h.hidden = !yes
	o := h.open
	unsent := !h.state.Sync.Saved()
	h.mu.Unlock()
	if o == nil {
		return
	}
	o.engine.SetVisible(yes)
	if !yes && unsent {
		go h.send(context.Background())
	}
}

// Focused says that the person has come back to the window. It returns at once.
func (h *Host) Focused() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.open != nil {
		h.open.engine.Refresh()
	}
}

// Close ends the open project and forgets the storage's events, without sending or
// unmounting anything: the program goes on without this Host. It blocks.
func (h *Host) Close() {
	h.stop()
	end, _ := h.begin(context.Background())
	defer end()
	h.close()
}
