//go:build !js

package gqlsource

import (
	"context"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"example.com/garnish/internal/wstest"
	"github.com/ricochet2200/glimmer/inputs"
)

// quietSubServer accepts subscriptions and keeps each one open, answering
// pings and sending no events, until the client hangs up.
func quietSubServer(t *testing.T) (wsURL string, subs *wstest.Server) {
	t.Helper()
	subs = &wstest.Server{}
	srv := httptest.NewServer(subs)
	t.Cleanup(srv.Close)
	t.Cleanup(func() { subs.Drop(true) })
	return "ws" + strings.TrimPrefix(srv.URL, "http"), subs
}

// waitFor polls cond, collecting between polls, for up to five seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	testwait.UntilDo(t, 5*time.Second, what, runtime.GC, cond)
}

// startDroppedWatch builds a source, starts Watch on it the way every caller
// does, optionally activates it and waits for the subscription to open, and
// returns with no reference to the source left anywhere but the Watch. The
// returned channel closes when Watch returns. Not inlined, so the source
// cannot linger in the caller's frame.
//
//go:noinline
func startDroppedWatch(t *testing.T, wsURL string, activate bool, subs *wstest.Server) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	s := &Source{dormant: true, dormantCh: make(chan struct{}), wsURL: wsURL, subQuery: "subscription { x }"}
	// A subscriber, as a bound widget would have: it is what makes a held
	// source hold a page.
	s.Changes().Subscribe(func(inputs.Change) {})
	go func() {
		defer close(done)
		s.Watch(context.Background())
	}()
	if activate {
		s.Activate()
		waitFor(t, "the activated source to open its subscription", func() bool { return subs.Open() == 1 })
	}
	// The source must stay referenced until here: waitFor collects, and a
	// source dropped while its subscription is still connecting is, rightly,
	// never connected. The reference ends with this call.
	runtime.KeepAlive(s)
	return done
}

// TestWatch_EndsWhenItsSourceIsDropped is the regression for pages that could
// never be freed. Every bound page starts `go src.Watch(ctx)`, most with
// context.Background(); the goroutine held the source, the source's Changes
// publisher held the bound widget, and the widget's parents reached the whole
// app shell. garnish's pages tests kept every shell they built — 60 MB each
// once painted, 3 GB by the end of the package.
//
// A source nothing else references must stop watching: dormant (the page was
// never opened) and active (the subscription is connected) alike.
func TestWatch_EndsWhenItsSourceIsDropped(t *testing.T) {
	wsURL, subs := quietSubServer(t)

	for _, tc := range []struct {
		name     string
		activate bool
	}{
		{"dormant", false},
		{"active", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			done := startDroppedWatch(t, wsURL, tc.activate, subs)
			waitFor(t, "Watch to end after its source is dropped", func() bool {
				select {
				case <-done:
					return true
				default:
					return false
				}
			})
			waitFor(t, "subscriptions to close after the watch ended", func() bool { return subs.Open() == 0 })
		})
	}
}

// TestWatch_KeepsWatchingASourceInUse is the other half: collection must not
// end the watch of a source something still holds, and events must still
// reach it.
func TestWatch_KeepsWatchingASourceInUse(t *testing.T) {
	wsURL, subs := quietSubServer(t)

	s := &Source{dormant: true, dormantCh: make(chan struct{}), wsURL: wsURL, subQuery: "subscription { x }"}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Watch(ctx)
	}()

	// Dormant, across collections.
	testwait.StaysDo(t, 50*time.Millisecond, "Watch to keep a dormant source in use", runtime.GC, func() bool {
		select {
		case <-done:
			return false
		default:
			return true
		}
	})

	// Active, across collections.
	s.Activate()
	waitFor(t, "the subscription to open", func() bool { return subs.Open() == 1 })
	testwait.StaysDo(t, 50*time.Millisecond, "Watch to keep an active source in use", runtime.GC, func() bool {
		select {
		case <-done:
			return false
		default:
			return true
		}
	})
	if subs.Open() != 1 {
		t.Fatalf("open subscriptions = %d, want 1", subs.Open())
	}

	// An event is a reload.
	reloads := 0
	s.Changes().Subscribe(func(c inputs.Change) {
		if c.Kind == inputs.ChangeReload {
			reloads++
		}
	})
	// Deliver the reload Activate queued before sending the event, so only
	// the event's reload can be counted below; otherwise one Poll could
	// deliver both and reloads would go 0→2, never hitting == 1.
	s.Poll()
	reloads = 0
	subs.Event("x", nil)
	testwait.Until(t, 5*time.Second, "the event to reach the source", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.pending) == 1
	})
	s.Poll()
	if reloads != 1 {
		t.Fatalf("reloads = %d, want 1", reloads)
	}
	if subs.Opened() != 1 {
		t.Fatalf("opened subscriptions = %d, want 1", subs.Opened())
	}

	// Cancelling the caller's context still ends it.
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Watch did not end when its context was cancelled")
	}
	runtime.KeepAlive(s)
}
