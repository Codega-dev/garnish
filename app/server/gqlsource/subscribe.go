package gqlsource

import (
	"context"
	"runtime"
	"strconv"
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
func (s *Source) publishReload() {
	s.mu.Lock()
	s.nextOff = 0
	s.exhausted = false
	s.pending = append(s.pending, pendingResult{change: &inputs.Change{Kind: inputs.ChangeReload}})
	s.mu.Unlock()
}

// ChatStreamQuery builds the session stream subscription for one chat
// session: the ephemeral channel chat.<sessionID> the plugin's worker
// publishes its chunk envelopes on. It rides alongside the
// ChatMessages row-events subscription — the channel is live progress,
// the row is the transcript truth — so a watcher opens both and
// reconciles the stream against a row refetch on its terminal envelope.
func ChatStreamQuery(sessionID string) string {
	return `subscription { events(types: [` + strconv.Quote("chat."+sessionID) + `]) { eventType resourceType payload actorUserID occurredAt } }`
}
