package gqlsource

import (
	"context"
	"runtime"
	"weak"

	"example.com/garnish/app/server/gqlws"
	"github.com/ricochet2200/glimmer/inputs"
)

// Watch keeps a GraphQL subscription open and republishes every change the
// backend reports to Changes() as a coarse ChangeReload — the bound widget
// re-pages from the top. It blocks until ctx is cancelled or the source is no
// longer in use, reconnecting after any drop, so a caller runs it in its own
// goroutine:
//
//	go src.Watch(ctx)
//
// **invariant:** Watch does not keep its source alive. A source's Changes
// publisher holds the widget bound to it, and that widget's parent chain
// reaches the whole page, so a Watch that held the source would keep a page
// that was removed from the tree (and every surface it painted) reachable for
// as long as ctx lived — forever, for the callers that pass
// context.Background(). Once nothing else references the source, the watch
// ends by itself and the connection closes (see untilCollected).
func (s *Source) Watch(ctx context.Context) {
	ctx, stop, ref := untilCollected(ctx, s)
	defer stop()
	dormant := s.dormantCh
	// From here the goroutine reaches the source only through ref, and only
	// for as long as each use takes.
	s = nil

	// Block until Activate() is called. A dormant source must not open a
	// WebSocket — the endpoint may be unreachable and the reconnect loop would
	// burn goroutines uselessly before the page is ever visited.
	select {
	case <-dormant:
	case <-ctx.Done():
		return
	}
	src := ref.Value()
	if src == nil {
		return
	}
	wsURL, apiKey, subQuery := src.wsURL, src.apiKey, src.subQuery
	src = nil
	gqlws.Watch(ctx, wsURL, apiKey, subQuery, func() {
		if src := ref.Value(); src != nil {
			src.publishReload()
		}
	})
}

// untilCollected is how a Watch avoids keeping its source alive. It returns a
// context that ends when ctx ends or when owner is collected, a stop func the
// Watch defers, and a weak pointer the Watch reaches owner through. The
// Watch must drop its own strong reference to owner after calling it.
//
// The cancellation is a runtime cleanup on owner, so "collected" means the
// garbage collector has found owner unreachable: the watch ends at the next
// collection after the last reference is dropped, not at the instant it is.
func untilCollected[T any](ctx context.Context, owner *T) (context.Context, context.CancelFunc, weak.Pointer[T]) {
	wctx, cancel := context.WithCancel(ctx)
	runtime.AddCleanup(owner, func(c context.CancelFunc) { c() }, cancel)
	return wctx, cancel, weak.Make(owner)
}

// publishReload is the onNext callback Watch installs: each backend event
// becomes a coarse ChangeReload delivered on the UI goroutine via Poll.
//
// **invariant:** backend events never start a second page request beside one
// that is running. Events that arrive during a request share one reload, queued
// when it ends: its answer may be older than they are, and one more fetch
// covers them all. Without this, twenty rows changed one by one run twenty
// equal queries at once, which slow each other down until they spend the
// user's whole query budget and every page answers 429.
func (s *Source) publishReload() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fetching > 0 {
		s.reloadHeld = true
		return
	}
	s.queueReloadLocked()
}

// queueReloadLocked queues one ChangeReload for Poll, unless one is already
// waiting there. Callers hold s.mu.
func (s *Source) queueReloadLocked() {
	s.reloadHeld = false
	s.nextOff = 0
	s.exhausted = false
	for _, p := range s.pending {
		if p.change != nil && p.change.Kind == inputs.ChangeReload {
			return
		}
	}
	s.pending = append(s.pending, pendingResult{change: &inputs.Change{Kind: inputs.ChangeReload}})
}
