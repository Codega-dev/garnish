package gql

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

const defaultLoaderWindow = 1 * time.Millisecond

// Loader coalesces BatchedOp calls. The first Enqueue starts a one-shot
// timer; subsequent Enqueues within the same window pile onto the same
// batch. When the timer fires the queue is drained — one HTTP roundtrip
// per op shape, with a goroutine per shape so a slow shape doesn't
// head-of-line block a fast one.
//
// **invariant:** every Enqueue resolves through its delivery channel
// exactly once — either with a projected response or an error.
// **invariant:** a key that arrives N times in one window dedupes on the
// wire (one slot in the keys list) but every caller still receives an
// independent projected response.
type Loader struct {
	client *Client
	window time.Duration

	mu     sync.Mutex
	queues map[string][]pending
	timer  *time.Timer
}

type pending struct {
	op      BatchedOp
	deliver chan<- loaderResult
}

type loaderResult struct {
	raw json.RawMessage
	err error
}

// NewLoader returns a Loader bound to client. The batching window
// defaults to 1ms — short enough to feel synchronous, long enough for
// parallel goroutines on the same call site to coalesce. New installs a
// Loader on every Client automatically; call NewLoader directly only when
// you want a custom window via SetWindow.
func NewLoader(client *Client) *Loader {
	return &Loader{
		client: client,
		window: defaultLoaderWindow,
		queues: make(map[string][]pending),
	}
}

// SetWindow overrides the batching window. Useful in tests that need to
// control timing. window <= 0 falls back to the default.
func (l *Loader) SetWindow(window time.Duration) {
	if window <= 0 {
		window = defaultLoaderWindow
	}
	l.mu.Lock()
	l.window = window
	l.mu.Unlock()
}

// Enqueue registers op for the next batch and blocks until the batch
// flushes and op's slice of the response is ready. Cancelling ctx
// abandons the wait — the dispatch may still happen, but the caller
// exits without consuming the result.
func (l *Loader) Enqueue(ctx context.Context, op BatchedOp) (json.RawMessage, error) {
	ch := make(chan loaderResult, 1)
	shape := op.GraphQL()

	l.mu.Lock()
	l.queues[shape] = append(l.queues[shape], pending{op: op, deliver: ch})
	if l.timer == nil {
		l.timer = time.AfterFunc(l.window, l.flush)
	}
	l.mu.Unlock()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-ch:
		return r.raw, r.err
	}
}

// flush is called by the timer goroutine when the window elapses. It
// snapshots the pending queues, clears them, and hands each shape off to
// dispatch in its own goroutine.
func (l *Loader) flush() {
	l.mu.Lock()
	queues := l.queues
	l.queues = make(map[string][]pending)
	l.timer = nil
	l.mu.Unlock()

	for _, pendings := range queues {
		go l.dispatch(pendings)
	}
}

// dispatch sends one batched HTTP roundtrip for pendings (all the same
// shape) and routes the response back to each caller via ProjectInto.
// A dedup pass on BatchKey keeps the wire keys unique even when multiple
// callers ask for the same row.
func (l *Loader) dispatch(pendings []pending) {
	if len(pendings) == 0 {
		return
	}
	seen := make(map[any]bool, len(pendings))
	keys := make([]any, 0, len(pendings))
	for _, p := range pendings {
		k := p.op.BatchKey()
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	query, vars := pendings[0].op.BatchedGraphQL(keys)
	raw, err := l.client.Execute(context.Background(), query, vars)
	if err != nil {
		for _, p := range pendings {
			p.deliver <- loaderResult{err: err}
		}
		return
	}
	for _, p := range pendings {
		projected, perr := p.op.ProjectInto(raw, p.op.BatchKey())
		p.deliver <- loaderResult{raw: projected, err: perr}
	}
}
