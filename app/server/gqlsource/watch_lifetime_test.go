//go:build !js

package gqlsource

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/inputs"
)

// quietSubServer accepts subscriptions and keeps each one open, answering
// pings and sending no events, until the client hangs up. It reports how many
// subscriptions are open now and how many were ever opened.
func quietSubServer(t *testing.T) (wsURL string, open, opened *atomic.Int32) {
	t.Helper()
	open, opened = &atomic.Int32{}, &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: " + wsAcceptKey(r.Header.Get("Sec-WebSocket-Key")) + "\r\n\r\n"))
		br := bufio.NewReader(conn)
		readFrame(br) // connection_init
		b, _ := json.Marshal(wsMessage{Type: "connection_ack"})
		_ = writeFrame(conn, opText, b, false)
		readFrame(br) // subscribe
		opened.Add(1)
		open.Add(1)
		defer open.Add(-1)
		for {
			_, op, payload, err := readFrame(br)
			if err != nil {
				return
			}
			if op == opPing {
				_ = writeFrame(conn, opPong, payload, false)
				continue
			}
			if op == opText {
				var m wsMessage
				if err := json.Unmarshal(payload, &m); err == nil && m.Type == "ping" {
					b, _ := json.Marshal(wsMessage{Type: "pong"})
					_ = writeFrame(conn, opText, b, false)
				}
			}
		}
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http"), open, opened
}

// waitFor polls cond, collecting between polls, for up to five seconds.
func waitFor(cond func() bool) bool {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
	}
	return cond()
}

// startDroppedWatch builds a source, starts Watch on it the way every caller
// does, optionally activates it and waits for the subscription to open, and
// returns with no reference to the source left anywhere but the Watch. The
// returned channel closes when Watch returns. Not inlined, so the source
// cannot linger in the caller's frame.
//
//go:noinline
func startDroppedWatch(t *testing.T, wsURL string, activate bool, open *atomic.Int32) <-chan struct{} {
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
		if !waitFor(func() bool { return open.Load() == 1 }) {
			t.Fatal("the activated source never opened its subscription — the test would prove nothing")
		}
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
	shrinkClientLiveness(t)
	wsURL, open, _ := quietSubServer(t)

	for _, tc := range []struct {
		name     string
		activate bool
	}{
		{"dormant", false},
		{"active", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			done := startDroppedWatch(t, wsURL, tc.activate, open)
			ended := waitFor(func() bool {
				select {
				case <-done:
					return true
				default:
					return false
				}
			})
			if !ended {
				t.Fatal("Watch is still running five seconds after the last reference to its source was dropped")
			}
			if !waitFor(func() bool { return open.Load() == 0 }) {
				t.Errorf("%d subscription(s) still open after the watch ended", open.Load())
			}
		})
	}
}

// TestWatch_KeepsWatchingASourceInUse is the other half: collection must not
// end the watch of a source something still holds, and events must still
// reach it.
func TestWatch_KeepsWatchingASourceInUse(t *testing.T) {
	shrinkClientLiveness(t)
	wsURL, open, _ := quietSubServer(t)

	s := &Source{dormant: true, dormantCh: make(chan struct{}), wsURL: wsURL, subQuery: "subscription { x }"}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Watch(ctx)
	}()

	// Dormant, across collections.
	for i := 0; i < 5; i++ {
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-done:
		t.Fatal("Watch ended while its dormant source was still in use")
	default:
	}

	// Active, across collections.
	s.Activate()
	if !waitFor(func() bool { return open.Load() == 1 }) {
		t.Fatal("the subscription never opened")
	}
	for i := 0; i < 5; i++ {
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-done:
		t.Fatal("Watch ended while its active source was still in use")
	default:
	}
	if open.Load() != 1 {
		t.Fatalf("open subscriptions = %d, want 1", open.Load())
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
