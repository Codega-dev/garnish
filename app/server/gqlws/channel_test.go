package gqlws

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"
	"example.com/garnish/internal/wstest"
)

// watched runs WatchChannel against srv and counts its callbacks.
type watched struct {
	accepts, drops, events atomic.Int32
	err                    chan error
}

func watchChannel(t *testing.T, srv *wstest.Server) *watched {
	t.Helper()
	was, wasMax := subReconnectDelay, subReconnectMax
	subReconnectDelay, subReconnectMax = 10*time.Millisecond, 20*time.Millisecond
	h := httptest.NewServer(srv)
	ctx, stop := context.WithCancel(context.Background())
	w := &watched{err: make(chan error, 1)}
	go func() {
		w.err <- WatchChannel(ctx, Endpoint(h.URL), "", `subscription { events(types: ["x.y"]) { payload } }`,
			func(json.RawMessage) { w.events.Add(1) }, func() { w.accepts.Add(1) }, func() { w.drops.Add(1) })
	}()
	t.Cleanup(func() {
		stop()
		srv.Drop(true)
		h.Close()
		subReconnectDelay, subReconnectMax = was, wasMax
	})
	return w
}

// The server says nothing when it accepts; the subscription counts as accepted
// after an answered ping with no error, each time it connects.
func TestWatchChannel_AcceptDropReconnect(t *testing.T) {
	srv := &wstest.Server{}
	w := watchChannel(t, srv)
	testwait.Until(t, 5*time.Second, "the acceptance", func() bool { return w.accepts.Load() == 1 })
	srv.Event("x.y", map[string]any{})
	testwait.Until(t, 5*time.Second, "the event", func() bool { return w.events.Load() == 1 })
	srv.Drop(false)
	testwait.Until(t, 5*time.Second, "the reconnect", func() bool { return w.accepts.Load() == 2 && w.drops.Load() == 1 })
}

// An event settles it sooner.
func TestWatchChannel_AnEventIsAcceptance(t *testing.T) {
	srv := &wstest.Server{}
	was := acceptSettle
	acceptSettle = time.Hour
	defer func() { acceptSettle = was }()
	w := watchChannel(t, srv)
	testwait.Until(t, 5*time.Second, "the subscription", func() bool { return srv.Open() == 1 })
	srv.Event("x.y", map[string]any{})
	testwait.Until(t, 5*time.Second, "the acceptance", func() bool { return w.accepts.Load() == 1 && w.events.Load() == 1 })
}

// A refusal comes as an error on an open socket. It is final: no acceptance, no
// drop, and nobody asks again.
func TestWatchChannel_RefusalIsFinal(t *testing.T) {
	srv := &wstest.Server{}
	srv.Deny("not authorized to subscribe channel:doc.wiki.*")
	w := watchChannel(t, srv)
	var err error
	select {
	case err = <-w.err:
	case <-time.After(5 * time.Second):
		t.Fatal("it is still asking")
	}
	if msg, no := Refusal(err); !no || !NotAuthorized(msg) {
		t.Errorf("err = %v", err)
	}
	if w.accepts.Load() != 0 || w.drops.Load() != 0 || srv.Opened() != 1 {
		t.Errorf("%d acceptances, %d drops, asked %d times", w.accepts.Load(), w.drops.Load(), srv.Opened())
	}
}

// A grant that is taken away between two connections ends it as well.
func TestWatchChannel_RefusedOnReconnect(t *testing.T) {
	srv := &wstest.Server{}
	w := watchChannel(t, srv)
	testwait.Until(t, 5*time.Second, "the acceptance", func() bool { return w.accepts.Load() == 1 })
	srv.Deny("not authorized to subscribe channel:x")
	srv.Drop(false)
	select {
	case err := <-w.err:
		if _, no := Refusal(err); !no {
			t.Errorf("err = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it is still asking")
	}
	if w.drops.Load() != 1 {
		t.Errorf("%d drops", w.drops.Load())
	}
}
