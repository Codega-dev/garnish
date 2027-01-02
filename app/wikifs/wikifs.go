package wikifs

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
)

// ChangeSubscription is the GraphQL subscription a host opens to hear that
// published pages or a draft changed; it needs a subscribe grant on
// channel:wiki.changed. DecodeChange reads its payloads.
const ChangeSubscription = `subscription { events(types: ["wiki.changed"]) { eventType payload } }`

// Change is one wiki.changed event. Draft "" is the published pages. Paths are
// the FS paths that changed; nil means "not known, or too many to list".
type Change struct {
	Repo  string // the repository, "" for the first
	Draft files.Ref
	Head  string
	Paths []string
}

// DecodeChange reads one payload of ChangeSubscription or RepoChangeSubscription. It is false for
// anything else, a payload that names no draft included.
func DecodeChange(raw json.RawMessage) (Change, bool) {
	var frame struct {
		Data struct {
			Events *struct {
				EventType string `json:"eventType"`
				Payload   *struct {
					Repo  string   `json:"repo"`
					Draft *string  `json:"draft"`
					Head  string   `json:"head"`
					Paths []string `json:"paths"`
				} `json:"payload"`
			} `json:"events"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &frame) != nil || frame.Data.Events == nil {
		return Change{}, false
	}
	ev := frame.Data.Events
	if ev.EventType != "wiki.changed" && ev.EventType != "wiki.repo.changed" || ev.Payload == nil || ev.Payload.Draft == nil {
		return Change{}, false
	}
	c := Change{Repo: ev.Payload.Repo, Draft: files.Ref(*ev.Payload.Draft), Head: ev.Payload.Head}
	for _, p := range ev.Payload.Paths {
		c.Paths = append(c.Paths, cleanPath(p))
	}
	return c, true
}

// Compile-time interface assertions.
var (
	_ files.FS      = (*WikiFS)(nil)
	_ files.Refser  = (*WikiFS)(nil)
	_ files.Ordered = (*WikiFS)(nil)
	_ files.Batcher = (*WikiFS)(nil)
)

// conn is one server binding. epoch changes with every SetServer, so an answer
// from an earlier binding is recognised.
type conn struct {
	base, token string
	epoch       int
	repo        string // the repository the calls are about, see SetRepo
}

// pageKey names one page at one ref.
type pageKey struct {
	ref  files.Ref
	path string // FS path
}

// pageState is what the host was last given, or last wrote, for a page.
type pageState struct {
	seq     uint64 // order of the request or write that produced it
	data    []byte
	removed bool
	version string // the base of the next write; "" = never read
	head    string
}

// WikiFS is a files.FS, files.Refser, files.Ordered and files.Batcher over the
// wiki plugin (POST /plugin/wiki.<op>).
//
// Every call runs its HTTP on a background goroutine; done callbacks, Changes,
// errors and save results are delivered by Poll on the UI goroutine.
//
// **invariant:** done is invoked exactly once per call, from Poll.
// **invariant:** no lock is held while a callback or subscriber runs.
// **invariant:** writes are sent one at a time, in call order.
// **invariant:** an answer from before a server switch, a refresh or a newer
// write never replaces what came after it.
type WikiFS struct {
	http    *http.Client
	patient *http.Client // for what a model works at, and for large files

	changes core.Publisher[files.FSChange]
	errs    core.Publisher[error]
	saves   core.Publisher[SaveResult]
	refused core.Publisher[struct{}]

	mu       sync.Mutex
	conn     conn
	draft    files.Ref
	lang     string    // the languages the person wants, best first; see SetLanguage
	menu     wikiTree  // the last tree in: its languages
	listed   files.Ref // ref of the latest ReadDir, what an explorer shows
	seq      uint64
	queue    []func() // awaiting Poll
	trees    map[files.Ref]*treeState
	views    map[files.Ref]*View
	modern   bool // the bound plugin names folder pages in its tree
	pages    map[pageKey]*pageState
	titles   map[pageKey]string     // of the pages read, for those the tree does not list
	folders  map[files.Ref][]string // pending empty folders, in creation order
	names    map[files.Ref]string   // draft names as last listed, also of those that are gone
	jobs     []*writeJob
	writing  bool
	lastSave SaveResult
	message  func([]files.BatchOp) string
}

// New returns a WikiFS over the wiki plugin of the omni server at serverURL
// (a GraphQL endpoint's trailing "/query" is trimmed), authenticated with
// token. No draft is set.
func New(serverURL, token string) *WikiFS {
	w := &WikiFS{
		http: &http.Client{Timeout: 60 * time.Second},
		// The server gives a model three minutes (wiki.improve).
		patient: &http.Client{Timeout: 200 * time.Second},
	}
	w.conn = conn{base: serverBase(serverURL), token: token}
	w.reset()
	return w
}

// serverBase derives the server origin from a GraphQL endpoint URL.
func serverBase(u string) string {
	return strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(u), "/"), "/query")
}

// reset drops everything learned from the bound server.
//
// **Requires:** mu held, or w not yet shared.
func (w *WikiFS) reset() {
	w.draft, w.listed = "", ""
	w.pages = map[pageKey]*pageState{}
	w.titles = map[pageKey]string{}
	w.folders = map[files.Ref][]string{}
	w.names = map[files.Ref]string{}
	w.lastSave = SaveResult{}
	w.modern = false
	if w.trees == nil {
		w.trees = map[files.Ref]*treeState{}
	}
}

// SetServer binds another server or token. The current draft, remembered
// versions, pending folders and cached trees are dropped; reads in flight are
// asked again of the new server. Writes already called still go to the server
// they were called against. Safe from any goroutine.
func (w *WikiFS) SetServer(serverURL, token string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.conn = conn{base: serverBase(serverURL), token: token, epoch: w.conn.epoch + 1, repo: w.conn.repo}
	w.reset()
	for ref, st := range w.trees {
		st.tree = nil
		w.invalidateLocked(ref)
	}
	w.publishAllLocked()
}

// SetToken replaces the token of the bound server, for a person who signed in
// again: everything remembered stays. Safe from any goroutine.
func (w *WikiFS) SetToken(token string) {
	w.mu.Lock()
	w.conn.token = token
	w.mu.Unlock()
}

// SetDraft makes ref the draft writes land in; "" refuses writes.
func (w *WikiFS) SetDraft(ref files.Ref) {
	w.mu.Lock()
	w.draft = ref
	w.mu.Unlock()
}

// Draft returns the current draft, "" when none is set.
func (w *WikiFS) Draft() files.Ref {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.draft
}

// SetMessage sets how a save's commit message is made from its ops. nil, or a
// blank result, uses the default. fn runs on the goroutine that called the
// write.
func (w *WikiFS) SetMessage(fn func([]files.BatchOp) string) {
	w.mu.Lock()
	w.message = fn
	w.mu.Unlock()
}

// Changes implements files.FS.
func (w *WikiFS) Changes() *core.Publisher[files.FSChange] { return &w.changes }

// SubscribeError registers fn for operation failures.
func (w *WikiFS) SubscribeError(fn func(error)) func() { return w.errs.Subscribe(fn) }

// SubscribeSaved registers fn for every accepted save, with its diagnostics.
// It runs before that save's done.
func (w *WikiFS) SubscribeSaved(fn func(SaveResult)) func() { return w.saves.Subscribe(fn) }

// Refused tells of a call that the server refused because it does not take the bound
// token (401): it is over, or was revoked.
func (w *WikiFS) Refused() *core.Publisher[struct{}] { return &w.refused }

// tokenRefused queues the news that the server refused token, while it is bound.
func (w *WikiFS) tokenRefused(token string) {
	w.enqueue(func() {
		if w.current().token == token {
			w.refused.Publish(struct{}{})
		}
	})
}

// LastSave returns the latest accepted save, the zero value when none.
func (w *WikiFS) LastSave() SaveResult {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lastSave
}

// Ordered implements files.Ordered: the listing order is the plugin's.
func (w *WikiFS) Ordered(string) bool { return true }

// BaseVersion returns the version a write of path in ref would be based on,
// and whether one is remembered.
func (w *WikiFS) BaseVersion(p string, ref files.Ref) (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	st := w.pages[pageKey{ref, cleanPath(p)}]
	if st == nil || st.version == "" {
		return "", false
	}
	return st.version, true
}

// Head returns the commit path was last read or written at in ref, or "".
func (w *WikiFS) Head(p string, ref files.Ref) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if st := w.pages[pageKey{ref, cleanPath(p)}]; st != nil {
		return st.head
	}
	return ""
}

// Refresh drops every cached tree and publishes a reload. Remembered versions
// stay: the server still checks them. Safe from any goroutine.
func (w *WikiFS) Refresh() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for ref := range w.trees {
		w.invalidateLocked(ref)
	}
	w.publishAllLocked()
}

// ServerChanged is Refresh for the pages one wiki.changed event names: that
// draft's cached tree is dropped and its listings reload. The plugin publishes
// the event only once it answers the new state, so nothing else is needed. Safe
// from any goroutine.
func (w *WikiFS) ServerChanged(c Change) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.invalidateLocked(c.Draft)
	w.publishLocked(c.Draft, files.FSChange{Kind: files.FSChangeReload})
}

// Poll runs the callbacks queued by finished operations. Call it on the UI
// goroutine each frame.
func (w *WikiFS) Poll() {
	w.mu.Lock()
	q := w.queue
	w.queue = nil
	w.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

func (w *WikiFS) current() conn {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.conn
}

func (w *WikiFS) enqueue(fn func()) {
	w.mu.Lock()
	w.queue = append(w.queue, fn)
	w.mu.Unlock()
}

// publishLocked queues the news of a change at ref, for Changes and for ref's
// View. **Requires:** mu held.
func (w *WikiFS) publishLocked(ref files.Ref, c files.FSChange) {
	v := w.views[ref]
	w.queue = append(w.queue, func() {
		w.changes.Publish(c)
		if v != nil {
			v.changes.Publish(c)
		}
	})
}

// publishAllLocked queues a reload of every ref. **Requires:** mu held.
func (w *WikiFS) publishAllLocked() {
	c := files.FSChange{Kind: files.FSChangeReload}
	views := make([]*View, 0, len(w.views))
	for _, v := range w.views {
		views = append(views, v)
	}
	slices.SortFunc(views, func(a, b *View) int { return strings.Compare(string(a.ref), string(b.ref)) })
	w.queue = append(w.queue, func() {
		w.changes.Publish(c)
		for _, v := range views {
			v.changes.Publish(c)
		}
	})
}
