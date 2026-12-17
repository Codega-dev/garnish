package gqlsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/ricochet2200/glimmer/inputs"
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
	reconnect, reconnectMax, ping, pong, handshake time.Duration
}

func currentTiming() subTiming {
	return subTiming{reconnect: subReconnectDelay, reconnectMax: subReconnectMax,
		ping: wsPingInterval, pong: wsPongWait, handshake: wsHandshakeTimeout}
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
	return "gqlsource: subscription refused: " + e.msg
}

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
	watchSubscription(ctx, wsURL, apiKey, subQuery, func() {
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

// pumpSubscription runs the graphql-transport-ws exchange over an open
// transport and publishes a ChangeReload per backend event. Retained as a
// method so tests can drive it directly; delegates to pumpConn.
func (s *Source) pumpSubscription(ctx context.Context, t wsTransport) error {
	return pumpConn(ctx, t, s.apiKey, s.subQuery, func(json.RawMessage) { s.publishReload() }, nil)
}

// watchSubscription is the shared reconnect loop behind every source's
// Watch: it dials, pumps events through onNext until the connection drops,
// then pauses and re-dials, until ctx is cancelled. The type of "change" a
// source broadcasts (inputs.Change vs. a scalar reload) lives entirely in
// the onNext closure, so paging and aggregate sources share one transport.
//
// **invariant:** every subscribe after the first dial attempt is followed
// by one onNext. Events are not queued anywhere while the link is down —
// the server restarted, the network blinked, the hub dropped this
// subscriber for falling behind — so the only way to be current again is
// to refetch, and the reconnect is the moment to do it. The very first
// attempt skips it: the widget's initial page is already in flight.
func watchSubscription(ctx context.Context, wsURL, apiKey, subQuery string, onNext func()) {
	r := newSubscriptionRunner()
	origDial := r.dial
	var dialCount int
	r.dial = func(ctx context.Context, wsURL, apiKey string) (wsTransport, error) {
		dialCount++
		return origDial(ctx, wsURL, apiKey)
	}
	r.run(ctx, wsURL, apiKey, subQuery,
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
	// Set by WatchPayload, never by watchSubscription.
	onDrop func()
	// timing is fixed when the runner is built; run fills in a zero one.
	timing subTiming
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

// run is the one reconnect loop behind watchSubscription and WatchPayload.
// It dials, pumps until the connection ends, then waits and re-dials until
// ctx is cancelled. onNext receives each "next" payload; onSubscribed fires
// once per subscribe (nil allowed).
//
// **invariant:** a failed attempt (a dial error, a missing ack, a refusal,
// or a silence before subscribe) waits subReconnectDelay doubling to
// subReconnectMax and logs one line on the first failure of each streak; a
// healthy attempt (subscribed, not refused) resets the streak and waits
// subReconnectDelay. Ending because ctx was cancelled is never logged.
func (r subscriptionRunner) run(ctx context.Context, wsURL, apiKey, subQuery string, onNext func(json.RawMessage), onSubscribed func()) {
	if r.timing == (subTiming{}) {
		r.timing = currentTiming()
	}
	failures := 0
	for ctx.Err() == nil {
		t, err := r.dial(ctx, wsURL, apiKey)
		var pumpErr error
		subscribed := false
		if err == nil {
			pumpErr = pumpTimed(ctx, t, r.timing, apiKey, subQuery, onNext, func() {
				subscribed = true
				if onSubscribed != nil {
					onSubscribed()
				}
			})
		} else {
			pumpErr = err
		}
		if subscribed && r.onDrop != nil {
			r.onDrop()
		}
		if ctx.Err() != nil {
			return
		}
		var refused subscriptionRefusedError
		isRefused := errors.As(pumpErr, &refused)
		healthy := subscribed && !isRefused
		if healthy {
			failures = 0
			if !r.wait(ctx, r.timing.reconnect) {
				return
			}
			continue
		}
		if failures == 0 {
			r.logf("gqlsource: live updates from %s unavailable: %v; retrying with backoff up to %s", wsURL, pumpErr, r.timing.reconnectMax)
		}
		d := r.timing.reconnect << failures
		if d <= 0 || d > r.timing.reconnectMax {
			d = r.timing.reconnectMax
		}
		failures++
		if !r.wait(ctx, d) {
			return
		}
	}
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
		return fmt.Errorf("gqlsource: no message within %s", time.Duration(lastWait.Load()))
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
		return fmt.Errorf("gqlsource: expected connection_ack, got %q", ack.Type)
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
			// Re-armed above; nothing else to do.
		case "complete":
			return fmt.Errorf("gqlsource: subscription %s", msg.Type)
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
		return wsMessage{}, fmt.Errorf("gqlsource: malformed subscription message: %w", err)
	}
	return m, nil
}

// wsEndpoint converts the GraphQL HTTP endpoint into its WebSocket URL.
// The codegen server serves queries at /query and subscriptions at
// /subscriptions, so the path is rewritten when it matches /query;
// otherwise only the scheme changes. A URL already using a ws scheme is
// returned unchanged.
func wsEndpoint(httpURL string) string {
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

// WsEndpoint converts the GraphQL HTTP endpoint into its WebSocket URL.
// Exported for hosts (collab sessions) that run their own subscription
// query over the shared transport; same rewrite as wsEndpoint.
func WsEndpoint(httpURL string) string { return wsEndpoint(httpURL) }

// ChatStreamQuery builds the session stream subscription for one chat
// session: the ephemeral channel chat.<sessionID> the plugin's worker
// publishes its chunk envelopes on. It rides alongside the
// ChatMessages row-events subscription — the channel is live progress,
// the row is the transcript truth — so a watcher opens both and
// reconciles the stream against a row refetch on its terminal envelope.
func ChatStreamQuery(sessionID string) string {
	return `subscription { events(types: [` + strconv.Quote("chat."+sessionID) + `]) { eventType resourceType payload actorUserID occurredAt } }`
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
	r.run(ctx, wsURL, apiKey, subQuery, onNext, onConnect)
}
