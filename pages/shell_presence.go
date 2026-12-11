package pages

import (
	"context"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/mcipresence"
	"example.com/garnish/app/server/gql"
)

// presencePollInterval is how often the shell re-asks whether mci is
// attached. The first check runs at Start; the ticker only notices a mci
// restart or stop after the fact, so sign-in flips nudge Refresh directly.
const presencePollInterval = 30 * time.Second

// PresenceCheck reports whether mci is attached right now. Tests substitute
// a fake; production reads the plugins row through the data server.
type PresenceCheck func(ctx context.Context) bool

// shellPresenceCheck is the probe newMainPage installs on its watcher: not
// signed in counts as absent without touching the network, otherwise the
// plugins row says whether mci is behind the server. A failed query counts
// as absent (mcipresence.Available). Overridden by tests to fake mci
// appearing and disappearing.
var shellPresenceCheck PresenceCheck = func(ctx context.Context) bool {
	if !appsettings.Load().HasDataToken() {
		return false
	}
	return mcipresence.Available(ctx, gql.ClientFromAppSettings())
}

// PresenceWatcher tracks whether mci is attached: it probes at Start and
// every 30 seconds after, off the UI goroutine, and delivers changes to the
// UI goroutine through post (the shell's existing post queue, drained by
// MainPage.Update).
//
// **invariant:** subscribers run on the UI goroutine — the watcher never
// calls them from its probe goroutine, so they may mutate widgets directly.
// **invariant:** Present is safe from any goroutine.
// **invariant:** results apply in the order their probes started: a probe
// that finishes after a newer one has recorded is dropped, so a slow stale
// answer never undoes a fresh one.
type PresenceWatcher struct {
	mu      sync.Mutex
	present bool
	// started numbers probes as they begin; applied is the number of the
	// newest probe whose result was recorded.
	started  uint64
	applied  uint64
	subs     []func(bool)
	check    PresenceCheck
	post     func(func())
	interval time.Duration
	stopCh   chan struct{}
}

// NewPresenceWatcher builds a watcher that probes with check and delivers
// changes through post. It starts absent: the shell hides the dev-only
// surfaces until the first probe says mci is there, so nothing loads against
// a missing mci.
func NewPresenceWatcher(check PresenceCheck, post func(func())) *PresenceWatcher {
	return &PresenceWatcher{check: check, post: post, interval: presencePollInterval}
}

// Present reports the last probe result. Safe from any goroutine.
func (w *PresenceWatcher) Present() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.present
}

// Subscribe registers fn for presence changes. The returned func
// unsubscribes. Callbacks run on the UI goroutine via post — never from the
// probe goroutine — and fire only on change, so subscribing never replays
// the current value.
func (w *PresenceWatcher) Subscribe(fn func(bool)) (unsubscribe func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.subs = append(w.subs, fn)
	at := len(w.subs) - 1
	return func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if at < len(w.subs) {
			w.subs[at] = nil
		}
	}
}

// Start probes now and every interval, off the UI goroutine. Idempotent —
// starting twice restarts the loop rather than stacking tickers.
func (w *PresenceWatcher) Start() {
	w.mu.Lock()
	if w.stopCh != nil {
		close(w.stopCh)
	}
	stop := make(chan struct{})
	w.stopCh = stop
	w.mu.Unlock()
	go w.loop(stop)
}

// Stop ends the probe loop. Safe before Start and safe to call twice.
func (w *PresenceWatcher) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopCh != nil {
		close(w.stopCh)
		w.stopCh = nil
	}
}

// Refresh re-probes once, off the UI goroutine — the nudge for events the
// ticker would only notice late (a sign-in flip). Changes still deliver
// through post, on the UI goroutine.
func (w *PresenceWatcher) Refresh() {
	go w.PollNow()
}

// PollNow probes synchronously on the caller's goroutine and posts a change
// delivery to the UI goroutine when the value moved. Production calls this
// off the UI goroutine (the probe loop, Refresh); tests call it directly
// and then drain the shell to apply the delivery deterministically.
func (w *PresenceWatcher) PollNow() {
	w.mu.Lock()
	w.started++
	seq := w.started
	w.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	w.set(seq, w.check(ctx))
}

// loop probes until stop closes: once at once, then every interval.
func (w *PresenceWatcher) loop(stop chan struct{}) {
	w.PollNow()
	t := time.NewTicker(w.interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			w.PollNow()
		}
	}
}

// set records the result of probe seq, delivering changes to the UI
// goroutine. A result older than one already recorded is dropped.
func (w *PresenceWatcher) set(seq uint64, present bool) {
	w.mu.Lock()
	if seq < w.applied {
		w.mu.Unlock()
		return
	}
	w.applied = seq
	if present == w.present {
		w.mu.Unlock()
		return
	}
	w.present = present
	subs := append([]func(bool){}, w.subs...)
	post := w.post
	w.mu.Unlock()
	if post == nil {
		return
	}
	post(func() {
		for _, fn := range subs {
			if fn != nil {
				fn(present)
			}
		}
	})
}
