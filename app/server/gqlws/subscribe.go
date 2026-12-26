package gqlws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// subReconnectDelay is how long Watch waits before re-dialing after a
// healthy subscription connection drops. A var so tests can shrink it.
var subReconnectDelay = 3 * time.Second

// subReconnectMax caps the backoff after failed attempts: the wait doubles
// from subReconnectDelay up to this cap. A var so tests can shrink it.
var subReconnectMax = 1 * time.Minute

// Liveness. Once subscribed, the client sends graphql-transport-ws ping
// messages every wsPingInterval and expects some message — a pong, an
// event, any protocol message — within wsPongWait; a link silent for longer
// is dead (the laptop changed networks, a NAT forgot the mapping) and the
// pump returns so Watch re-dials. The handshake is bounded the same way:
// connection_ack must arrive within wsHandshakeTimeout. omni's server runs
// the mirror protocol (internal/engine/websocket.go, the msgPing case of
// serve answers ping with pong), so a connection that is up is never silent
// for long on either side, and either side alone detects a dead one. Vars
// so tests can shrink them. wsWriteWait stays in websocket.go for the
// non-js build: the browser build has no write deadline and relies on this
// watchdog instead.
var (
	wsPingInterval     = 30 * time.Second
	wsPongWait         = 60 * time.Second
	wsHandshakeTimeout = 10 * time.Second
)

// subTiming is one connection's copy of the waits above.
//
// **invariant:** a running connection reads only its copy. The vars are
// rewritten by tests while a connection of an earlier test may still be
// winding down, and goroutines reading them directly raced with that.
type subTiming struct {
	reconnect, reconnectMax, ping, pong, handshake, settle time.Duration
}

func currentTiming() subTiming {
	return subTiming{reconnect: subReconnectDelay, reconnectMax: subReconnectMax,
		ping: wsPingInterval, pong: wsPongWait, handshake: wsHandshakeTimeout, settle: acceptSettle}
}

// subscriptionID is the graphql-transport-ws operation id; the source
// runs exactly one subscription per connection.
const subscriptionID = "1"

// wsTransport is the build-neutral WebSocket: send a text message, read the
// next text message, close. The native raw-socket client (wsConn in
// websocket.go) and the browser's WebSocket (jsConn in websocket_js.go)
// both implement it; the protocol layer above never touches a net.Conn.
//
// **invariant:** writeText is safe to call from two goroutines at once (the
// pump's replies and the keepalive); close is idempotent and makes a
// readMessage blocked in another goroutine return an error; readMessage
// returns only whole text messages.
type wsTransport interface {
	writeText(data []byte) error
	readMessage() ([]byte, error)
	close() error
}

// wsMessage is one graphql-transport-ws protocol message.
type wsMessage struct {
	ID      string          `json:"id,omitempty"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// subscriptionRefusedError reports a graphql-transport-ws "error" message:
// the server refused the subscription. It carries the server's first error
// message, truncated to 200 bytes, so the reconnect loop can tell a refusal
// from a drop and log what the server said.
type subscriptionRefusedError struct {
	msg string
}

func (e subscriptionRefusedError) Error() string {
	return "gqlws: subscription refused: " + e.msg
}

// Refusal is the server's message in err when err is a refused subscription.
func Refusal(err error) (string, bool) {
	var r subscriptionRefusedError
	ok := errors.As(err, &r)
	return r.msg, ok
}

// NotAuthorized reports whether a message of the server's says that the caller
// has no grant for what was asked ("not authorized to subscribe channel:…").
func NotAuthorized(msg string) bool { return strings.Contains(msg, "not authorized") }

// newRefusedError builds the refusal error from an "error" message payload.
func newRefusedError(payload json.RawMessage) error {
	msg := ""
	if len(payload) > 0 {
		var arr []struct {
			Message string `json:"message"`
		}
		if err := json.Unmarshal(payload, &arr); err == nil && len(arr) > 0 && arr[0].Message != "" {
			msg = arr[0].Message
		} else {
			msg = string(payload)
		}
	}
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return subscriptionRefusedError{msg: msg}
}

// Watch is the reconnect loop behind every gqlsource source: it dials, pumps
// events through onNext until the connection drops, then pauses and re-dials,
// until ctx is cancelled. The type of "change" a
// source broadcasts (inputs.Change vs. a scalar reload) lives entirely in
// the onNext closure, so paging and aggregate sources share one transport.
//
// **invariant:** every subscribe after the first dial attempt is followed
// by one onNext. Events are not queued anywhere while the link is down —
// the server restarted, the network blinked, the hub dropped this
// subscriber for falling behind — so the only way to be current again is
// to refetch, and the reconnect is the moment to do it. The very first
// attempt skips it: the widget's initial page is already in flight.
func Watch(ctx context.Context, wsURL, apiKey, subQuery string, onNext func()) {
	r := newSubscriptionRunner()
	origDial := r.dial
	var dialCount int
	r.dial = func(ctx context.Context, wsURL, apiKey string) (wsTransport, error) {
		dialCount++
		return origDial(ctx, wsURL, apiKey)
	}
	_ = r.run(ctx, wsURL, apiKey, subQuery, // nil: only a WatchChannel is refused for good
		func(json.RawMessage) { onNext() },
		func() {
			if dialCount > 1 {
				onNext()
			}
		})
}

// subscriptionRunner holds the funcs of the reconnect loop, built by
// newSubscriptionRunner with production values and overridden in tests with
// scripted ones.
type subscriptionRunner struct {
	// dial opens one transport; default dialTransport.
	dial func(ctx context.Context, wsURL, apiKey string) (wsTransport, error)
	// wait sleeps d unless ctx ends; reports false when ctx ended.
	wait func(ctx context.Context, d time.Duration) bool
	// logf reports one line per failure streak; default log.Printf.
	logf func(format string, args ...any)
	// onDrop fires once after each subscribed connection ends; nil allowed.
	// Set by WatchPayload, never by Watch.
	onDrop func()
	// onAccept, when set, fires once the server has let the subscription stand
	// (see acceptance), and onDrop then follows only connections it fired for.
	// Set by WatchChannel.
	onAccept func()
	// timing is fixed when the runner is built; run fills in a zero one.
	timing subTiming
}

// acceptSettle is how long after the first answered ping a subscription still
// counts as undecided. A var so tests can shrink it.
var acceptSettle = 250 * time.Millisecond

// acceptance decides that the server has accepted a subscription. The protocol
// has no message for it: omni answers a subscribe it refuses with "error" and one
// it accepts with nothing until the first event. So a ping goes out right behind
// the subscribe, and the subscription counts as accepted when the pong is back and
// no error has come by acceptSettle later (the server writes the error from another
// goroutine, so the pong can overtake it), or when an event arrives.
//
// **invariant:** fn runs at most once, and never after end.
type acceptance struct {
	mu    sync.Mutex
	fn    func()
	done  bool // fn has run
	ended bool
	timer *time.Timer
}

func (a *acceptance) accept() {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.done && !a.ended {
		a.done = true
		a.fn()
	}
}

func (a *acceptance) pong(settle time.Duration) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.done && !a.ended && a.timer == nil {
		a.timer = time.AfterFunc(settle, a.accept)
	}
}

// end stops waiting and reports whether the subscription had been accepted.
func (a *acceptance) end() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ended = true
	if a.timer != nil {
		a.timer.Stop()
	}
	return a.done
}

// newSubscriptionRunner builds the runner with production values.
func newSubscriptionRunner() subscriptionRunner {
	timing := currentTiming()
	return subscriptionRunner{
		dial: func(ctx context.Context, wsURL, apiKey string) (wsTransport, error) {
			return dialTransport(ctx, wsURL, apiKey, timing.handshake)
		},
		wait: func(ctx context.Context, d time.Duration) bool {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return false
			case <-t.C:
				return true
			}
		},
		logf:   log.Printf,
		timing: timing,
	}
}

// run is the one reconnect loop behind Watch and WatchPayload.
// It dials, pumps until the connection ends, then waits and re-dials until
// ctx is cancelled. onNext receives each "next" payload; onSubscribed fires
// once per subscribe (nil allowed).
//
// **invariant:** a failed attempt (a dial error, a missing ack, a refusal,
// or a silence before subscribe) waits subReconnectDelay doubling to
// subReconnectMax and logs one line on the first failure of each streak; a
// healthy attempt (subscribed, not refused) resets the streak and waits
// subReconnectDelay. Ending because ctx was cancelled is never logged.
// **invariant:** with onAccept set a refusal is final: run returns it. A server
// error that comes after acceptance and is no missing grant is a drop.
func (r subscriptionRunner) run(ctx context.Context, wsURL, apiKey, subQuery string, onNext func(json.RawMessage), onSubscribed func()) error {
	if r.timing == (subTiming{}) {
		r.timing = currentTiming()
	}
	failures := 0
	for ctx.Err() == nil {
		t, err := r.dial(ctx, wsURL, apiKey)
		var pumpErr error
		var accepted *acceptance
		subscribed := false
		if r.onAccept != nil {
			accepted = &acceptance{fn: r.onAccept}
		}
		if err == nil {
			pumpErr = pumpAccepted(ctx, t, r.timing, apiKey, subQuery, onNext, func() {
				subscribed = true
				if onSubscribed != nil {
					onSubscribed()
				}
			}, accepted)
		} else {
			pumpErr = err
		}
		if accepted != nil {
			subscribed = accepted.end()
			if msg, no := Refusal(pumpErr); no && ctx.Err() == nil && (!subscribed || NotAuthorized(msg)) {
				if subscribed && r.onDrop != nil {
					r.onDrop()
				}
				return pumpErr
			}
		}
		if subscribed && r.onDrop != nil {
			r.onDrop()
		}
		if ctx.Err() != nil {
			return nil
		}
		var refused subscriptionRefusedError
		isRefused := errors.As(pumpErr, &refused)
		healthy := subscribed && !isRefused
		if healthy {
			failures = 0
			if !r.wait(ctx, r.timing.reconnect) {
				return nil
			}
			continue
		}
		if failures == 0 {
			r.logf("gqlws: live updates from %s unavailable: %v; retrying with backoff up to %s", wsURL, pumpErr, r.timing.reconnectMax)
		}
		d := r.timing.reconnect << failures
		if d <= 0 || d > r.timing.reconnectMax {
			d = r.timing.reconnectMax
		}
		failures++
		if !r.wait(ctx, d) {
			return nil
		}
	}
	return nil
}

// pumpConn runs the graphql-transport-ws exchange over an open transport:
// connection_init/ack, subscribe, then the next/ping/pong/complete/error
// loop. onNext is invoked for each "next" message's payload (nil allowed);
// onSubscribed (nil allowed) once the subscribe message is sent. It returns
// when the connection ends, the link goes silent past wsPongWait
// (wsHandshakeTimeout before connection_ack), or ctx is cancelled.
//
// Change events are sparse, so the event loop is bounded by liveness, not
// by events: our protocol pings go out every wsPingInterval and any message
// back within wsPongWait keeps the link alive. omni answers them
// (internal/engine/websocket.go, the msgPing case of serve).
func pumpConn(ctx context.Context, t wsTransport, apiKey, subQuery string, onNext func(json.RawMessage), onSubscribed func()) error {
	return pumpTimed(ctx, t, currentTiming(), apiKey, subQuery, onNext, onSubscribed)
}

// pumpTimed is pumpConn with the waits given.
func pumpTimed(ctx context.Context, t wsTransport, timing subTiming, apiKey, subQuery string, onNext func(json.RawMessage), onSubscribed func()) error {
	return pumpAccepted(ctx, t, timing, apiKey, subQuery, onNext, onSubscribed, nil)
}

// pumpAccepted is pumpTimed that finds out whether the subscription is accepted,
// when accepted is not nil.
func pumpAccepted(ctx context.Context, t wsTransport, timing subTiming, apiKey, subQuery string, onNext func(json.RawMessage), onSubscribed func(), accepted *acceptance) error {
	// Closing the transport unblocks the read loop when ctx is cancelled.
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			_ = t.close()
		case <-stop:
		}
	}()

	// Watchdog: closes the transport when no message arrives within the
	// wait — the handshake wait before the ack, the pong wait after.
	var timedOut atomic.Bool
	var lastWait atomic.Int64
	var timerMu sync.Mutex
	var timer *time.Timer
	arm := func(d time.Duration) {
		timerMu.Lock()
		defer timerMu.Unlock()
		if timer != nil {
			timer.Stop()
		}
		lastWait.Store(int64(d))
		timer = time.AfterFunc(d, func() {
			timedOut.Store(true)
			_ = t.close()
		})
	}
	defer func() {
		timerMu.Lock()
		if timer != nil {
			timer.Stop()
		}
		timerMu.Unlock()
	}()
	timeoutErr := func() error {
		return fmt.Errorf("gqlws: no message within %s", time.Duration(lastWait.Load()))
	}

	arm(timing.handshake)
	// Ensure the transport closes on return so a drop does not leak it.
	defer t.close()

	var initPayload json.RawMessage
	if apiKey != "" {
		initPayload, _ = json.Marshal(map[string]string{"Authorization": "Bearer " + apiKey})
	}
	if err := protoSend(t, wsMessage{Type: "connection_init", Payload: initPayload}); err != nil {
		if timedOut.Load() {
			return timeoutErr()
		}
		return err
	}
	ack, err := protoRecv(t)
	if err != nil {
		if timedOut.Load() {
			return timeoutErr()
		}
		return err
	}
	if ack.Type != "connection_ack" {
		if timedOut.Load() {
			return timeoutErr()
		}
		// A refusal that arrives instead of the ack still counts as one.
		if ack.Type == "error" {
			return newRefusedError(ack.Payload)
		}
		return fmt.Errorf("gqlws: expected connection_ack, got %q", ack.Type)
	}

	subPayload, _ := json.Marshal(map[string]string{"query": subQuery})
	if err := protoSend(t, wsMessage{ID: subscriptionID, Type: "subscribe", Payload: subPayload}); err != nil {
		if timedOut.Load() {
			return timeoutErr()
		}
		return err
	}
	if onSubscribed != nil {
		onSubscribed()
	}

	if accepted != nil {
		if err := protoSend(t, wsMessage{Type: "ping"}); err != nil {
			if timedOut.Load() {
				return timeoutErr()
			}
			return err
		}
	}

	arm(timing.pong)
	// Protocol keepalive: pings out, any message back keeps the link alive.
	// A failed write closes the transport, which ends the read loop.
	go func() {
		tick := time.NewTicker(timing.ping)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				if err := protoSend(t, wsMessage{Type: "ping"}); err != nil {
					_ = t.close()
					return
				}
			}
		}
	}()
	for {
		msg, err := protoRecv(t)
		if err != nil {
			if timedOut.Load() {
				return timeoutErr()
			}
			return err
		}
		arm(timing.pong)
		switch msg.Type {
		case "next":
			accepted.accept()
			if onNext != nil {
				onNext(msg.Payload)
			}
		case "ping":
			if err := protoSend(t, wsMessage{Type: "pong"}); err != nil {
				if timedOut.Load() {
					return timeoutErr()
				}
				return err
			}
		case "pong":
			accepted.pong(timing.settle) // re-armed above
		case "complete":
			return fmt.Errorf("gqlws: subscription %s", msg.Type)
		case "error":
			return newRefusedError(msg.Payload)
		}
	}
}

// protoSend writes one graphql-transport-ws message as a text message.
func protoSend(t wsTransport, m wsMessage) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return t.writeText(b)
}

// protoRecv reads and decodes the next graphql-transport-ws message.
func protoRecv(t wsTransport) (wsMessage, error) {
	raw, err := t.readMessage()
	if err != nil {
		return wsMessage{}, err
	}
	var m wsMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return wsMessage{}, fmt.Errorf("gqlws: malformed subscription message: %w", err)
	}
	return m, nil
}

// Endpoint converts the GraphQL HTTP endpoint into its WebSocket URL.
// The codegen server serves queries at /query and subscriptions at
// /subscriptions, so the path is rewritten when it matches /query;
// otherwise only the scheme changes. A URL already using a ws scheme is
// returned unchanged.
func Endpoint(httpURL string) string {
	u, err := url.Parse(httpURL)
	if err != nil {
		return httpURL
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	}
	if u.Path == "/query" {
		u.Path = "/subscriptions"
	}
	return u.String()
}

// WatchPayload keeps a GraphQL subscription open and delivers each "next"
// frame's payload to onNext, reconnecting after any drop until ctx is
// cancelled. onConnect fires after every (re)subscribe so callers can
// re-announce (collab hellos). Unlike Watch, events arrive WITH their
// payloads — the caller decodes them. Both callbacks run on the pump
// goroutine: they must not touch UI-thread state directly (enqueue and
// return). Nil callbacks are allowed.
//
// **invariant:** every onConnect is followed by exactly one onDrop when
// that connection ends, for any reason: peer hang-up, silence past
// wsPongWait, complete/error, or ctx cancel; an attempt that never reached
// subscribe (refused dial, failed handshake) fires neither; onDrop runs on
// the pump goroutine under the same rules as the other callbacks. A nil
// onDrop is tolerated.
func WatchPayload(ctx context.Context, wsURL, apiKey, subQuery string, onNext func(json.RawMessage), onConnect func(), onDrop func()) {
	r := newSubscriptionRunner()
	r.onDrop = onDrop
	_ = r.run(ctx, wsURL, apiKey, subQuery, onNext, onConnect) // nil, as in Watch
}

// WatchChannel is WatchPayload for a channel the caller may have no grant for.
// onAccept fires when the server has let the subscription stand, after every
// (re)connect, and not merely when it was asked (see acceptance); onDrop follows
// each connection it fired for. A refusal is final: WatchChannel returns it, for
// Refusal to read, and does not ask again. It returns nil when ctx ends.
//
// The callbacks run one at a time, off the UI goroutine.
func WatchChannel(ctx context.Context, wsURL, apiKey, subQuery string, onNext func(json.RawMessage), onAccept, onDrop func()) error {
	r := newSubscriptionRunner()
	r.onAccept, r.onDrop = onAccept, onDrop
	return r.run(ctx, wsURL, apiKey, subQuery, onNext, nil)
}
