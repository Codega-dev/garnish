package gqlsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeTransport is the build-neutral test double behind wsTransport:
// channels in both directions, close idempotent, a blocked read released by
// close.
type fakeTransport struct {
	mu         sync.Mutex
	queue      [][]byte
	signal     chan struct{}
	done       chan struct{}
	once       sync.Once
	out        chan []byte
	closedOnce bool
}

func newFakeTransport() *fakeTransport {
	return &fakeTransport{
		signal: make(chan struct{}, 1),
		done:   make(chan struct{}),
		out:    make(chan []byte, 128),
	}
}

func (f *fakeTransport) writeText(data []byte) error {
	select {
	case <-f.done:
		return fmt.Errorf("fake: closed")
	default:
	}
	cp := append([]byte(nil), data...)
	select {
	case <-f.done:
		return fmt.Errorf("fake: closed")
	case f.out <- cp:
		return nil
	}
}

func (f *fakeTransport) readMessage() ([]byte, error) {
	for {
		f.mu.Lock()
		if len(f.queue) > 0 {
			m := f.queue[0]
			f.queue = f.queue[1:]
			f.mu.Unlock()
			return m, nil
		}
		select {
		case <-f.done:
			f.mu.Unlock()
			return nil, fmt.Errorf("fake: closed")
		default:
		}
		f.mu.Unlock()
		select {
		case <-f.signal:
		case <-f.done:
		}
	}
}

func (f *fakeTransport) close() error {
	f.once.Do(func() { close(f.done) })
	return nil
}

func (f *fakeTransport) isClosed() bool {
	select {
	case <-f.done:
		return true
	default:
		return false
	}
}

func (f *fakeTransport) serverSend(m wsMessage) {
	b, _ := json.Marshal(m)
	f.mu.Lock()
	f.queue = append(f.queue, b)
	f.mu.Unlock()
	select {
	case f.signal <- struct{}{}:
	default:
	}
}

func (f *fakeTransport) recvClient(timeout time.Duration) (wsMessage, bool) {
	select {
	case b := <-f.out:
		var m wsMessage
		if err := json.Unmarshal(b, &m); err != nil {
			return wsMessage{}, false
		}
		return m, true
	case <-time.After(timeout):
		return wsMessage{}, false
	}
}

// shrinkTransportTiming runs the ping protocol and the reconnect pause at
// test speed and restores them when the test ends. It never touches
// wsWriteWait, which lives only in the non-js build.
func shrinkTransportTiming(t *testing.T) {
	t.Helper()
	ping, pong, hs, delay := wsPingInterval, wsPongWait, wsHandshakeTimeout, subReconnectDelay
	wsPingInterval, wsPongWait, wsHandshakeTimeout, subReconnectDelay = 20*time.Millisecond, 200*time.Millisecond, 100*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { wsPingInterval, wsPongWait, wsHandshakeTimeout, subReconnectDelay = ping, pong, hs, delay })
}

func TestPumpConn_InitAndSubscribe(t *testing.T) {
	shrinkTransportTiming(t)
	for _, tc := range []struct {
		name string
		key  string
	}{
		{"with-key", "k"},
		{"empty-key", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := newFakeTransport()
			done := make(chan error, 1)
			go func() {
				done <- pumpConn(context.Background(), fake, tc.key, "subscription { x }", nil, nil)
			}()
			initMsg, ok := fake.recvClient(2 * time.Second)
			if !ok {
				t.Fatal("pump never sent connection_init")
			}
			if initMsg.Type != "connection_init" {
				t.Fatalf("first message = %q, want connection_init", initMsg.Type)
			}
			if tc.key != "" {
				var p map[string]string
				if err := json.Unmarshal(initMsg.Payload, &p); err != nil {
					t.Fatalf("init payload not JSON: %v", err)
				}
				if p["Authorization"] != "Bearer "+tc.key {
					t.Fatalf("init auth = %q, want Bearer %s", p["Authorization"], tc.key)
				}
			} else if len(initMsg.Payload) != 0 {
				t.Fatalf("empty key should send no payload, got %s", initMsg.Payload)
			}
			fake.serverSend(wsMessage{Type: "connection_ack"})
			sub, ok := fake.recvClient(2 * time.Second)
			if !ok {
				t.Fatal("pump never sent subscribe")
			}
			if sub.Type != "subscribe" || sub.ID != "1" {
				t.Fatalf("subscribe = %+v, want id 1 type subscribe", sub)
			}
			var sp map[string]string
			if err := json.Unmarshal(sub.Payload, &sp); err != nil || sp["query"] != "subscription { x }" {
				t.Fatalf("subscribe payload = %s, want the query", sub.Payload)
			}
			fake.serverSend(wsMessage{ID: "1", Type: "complete"})
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("pump should end with complete")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("pump did not end after complete")
			}
		})
	}
}

func TestPumpConn_NextAndComplete(t *testing.T) {
	shrinkTransportTiming(t)
	fake := newFakeTransport()
	var mu sync.Mutex
	var got []string
	done := make(chan error, 1)
	go func() {
		done <- pumpConn(context.Background(), fake, "", "subscription { x }",
			func(p json.RawMessage) {
				mu.Lock()
				got = append(got, string(p))
				mu.Unlock()
			}, nil)
	}()
	if m, ok := fake.recvClient(2 * time.Second); !ok || m.Type != "connection_init" {
		t.Fatalf("want connection_init, got %+v ok=%v", m, ok)
	}
	fake.serverSend(wsMessage{Type: "connection_ack"})
	if m, ok := fake.recvClient(2 * time.Second); !ok || m.Type != "subscribe" {
		t.Fatalf("want subscribe, got %+v ok=%v", m, ok)
	}
	fake.serverSend(wsMessage{ID: "1", Type: "next", Payload: json.RawMessage(`{"a":1}`)})
	fake.serverSend(wsMessage{ID: "1", Type: "next", Payload: json.RawMessage(`{"b":2}`)})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n == 2 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[0] != `{"a":1}` || got[1] != `{"b":2}` {
		t.Fatalf("onNext got %v, want payloads in order", got)
	}
	fake.serverSend(wsMessage{ID: "1", Type: "complete"})
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("complete should end the pump with an error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pump did not end after complete")
	}
}

func TestPumpConn_AnswersPing(t *testing.T) {
	shrinkTransportTiming(t)
	fake := newFakeTransport()
	done := make(chan error, 1)
	go func() { done <- pumpConn(context.Background(), fake, "", "subscription { x }", nil, nil) }()
	if m, ok := fake.recvClient(2 * time.Second); !ok || m.Type != "connection_init" {
		t.Fatalf("want init, got %+v", m)
	}
	fake.serverSend(wsMessage{Type: "connection_ack"})
	if m, ok := fake.recvClient(2 * time.Second); !ok || m.Type != "subscribe" {
		t.Fatalf("want subscribe, got %+v", m)
	}
	fake.serverSend(wsMessage{Type: "ping"})
	m, ok := fake.recvClient(2 * time.Second)
	if !ok {
		t.Fatal("pump never answered the server ping")
	}
	if m.Type != "pong" {
		t.Fatalf("answer = %q, want pong", m.Type)
	}
	fake.serverSend(wsMessage{ID: "1", Type: "complete"})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("pump did not end")
	}
}

func TestPumpConn_RefusedError(t *testing.T) {
	shrinkTransportTiming(t)
	fake := newFakeTransport()
	done := make(chan error, 1)
	go func() { done <- pumpConn(context.Background(), fake, "", "subscription { x }", nil, nil) }()
	if _, ok := fake.recvClient(2 * time.Second); !ok {
		t.Fatal("no init")
	}
	fake.serverSend(wsMessage{Type: "connection_ack"})
	if _, ok := fake.recvClient(2 * time.Second); !ok {
		t.Fatal("no subscribe")
	}
	fake.serverSend(wsMessage{ID: "1", Type: "error", Payload: json.RawMessage(`[{"message":"boom-refused"}]`)})
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("error message should end the pump")
		}
		var refused subscriptionRefusedError
		if !errors.As(err, &refused) {
			t.Fatalf("err = %T %v, want subscriptionRefusedError", err, err)
		}
		if !strings.Contains(err.Error(), "boom-refused") {
			t.Fatalf("refusal should carry the server message, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pump did not end on error message")
	}
}

func TestPumpConn_SendsProtocolPing(t *testing.T) {
	shrinkTransportTiming(t)
	fake := newFakeTransport()
	done := make(chan error, 1)
	go func() { done <- pumpConn(context.Background(), fake, "", "subscription { x }", nil, nil) }()
	if _, ok := fake.recvClient(2 * time.Second); !ok {
		t.Fatal("no init")
	}
	fake.serverSend(wsMessage{Type: "connection_ack"})
	if _, ok := fake.recvClient(2 * time.Second); !ok {
		t.Fatal("no subscribe")
	}
	// Answer pings with pongs so the watchdog stays fed; look for a ping.
	timeout := time.After(3 * time.Second)
	sawPing := false
	for !sawPing {
		select {
		case b := <-fake.out:
			var m wsMessage
			_ = json.Unmarshal(b, &m)
			if m.Type == "ping" {
				sawPing = true
				fake.serverSend(wsMessage{Type: "complete"})
			}
		case <-timeout:
			t.Fatal("client never sent a protocol ping")
		}
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("pump did not end")
	}
}

func TestPumpConn_HandshakeTimeout(t *testing.T) {
	shrinkTransportTiming(t)
	fake := newFakeTransport()
	done := make(chan error, 1)
	go func() { done <- pumpConn(context.Background(), fake, "", "subscription { x }", nil, nil) }()
	// Never send connection_ack.
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("want a timeout error, got nil")
		}
		if !strings.Contains(err.Error(), "no message within") {
			t.Fatalf("timeout err = %v, want 'no message within'", err)
		}
	case <-time.After(5 * time.Duration(wsHandshakeTimeout)):
		t.Fatal("pump never timed out waiting for connection_ack")
	}
	if !fake.isClosed() {
		t.Fatal("pump did not close the transport on handshake timeout")
	}
}

func TestPumpConn_SilentLinkTimesOut(t *testing.T) {
	shrinkTransportTiming(t)
	fake := newFakeTransport()
	done := make(chan error, 1)
	go func() { done <- pumpConn(context.Background(), fake, "", "subscription { x }", nil, nil) }()
	if _, ok := fake.recvClient(2 * time.Second); !ok {
		t.Fatal("no init")
	}
	fake.serverSend(wsMessage{Type: "connection_ack"})
	if _, ok := fake.recvClient(2 * time.Second); !ok {
		t.Fatal("no subscribe")
	}
	// Then silence: no pongs, no events.
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("silent link should end with an error")
		}
	case <-time.After(5 * time.Duration(wsPongWait)):
		t.Fatal("pump never noticed the silent server")
	}
}

func TestPumpConn_QuietLiveLinkStaysUp(t *testing.T) {
	shrinkTransportTiming(t)
	fake := newFakeTransport()
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { done <- pumpConn(ctx, fake, "", "subscription { x }", nil, nil) }()
	if _, ok := fake.recvClient(2 * time.Second); !ok {
		t.Fatal("no init")
	}
	fake.serverSend(wsMessage{Type: "connection_ack"})
	if _, ok := fake.recvClient(2 * time.Second); !ok {
		t.Fatal("no subscribe")
	}
	// Answer each ping with a pong and send nothing else.
	go func() {
		for {
			select {
			case b := <-fake.out:
				var m wsMessage
				_ = json.Unmarshal(b, &m)
				if m.Type == "ping" {
					fake.serverSend(wsMessage{Type: "pong"})
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	select {
	case err := <-done:
		t.Fatalf("a quiet but live link was dropped: %v", err)
	case <-time.After(6 * time.Duration(wsPongWait)):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("pump did not return after cancel")
	}
}

func TestPumpConn_ContextCancel(t *testing.T) {
	shrinkTransportTiming(t)
	fake := newFakeTransport()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- pumpConn(ctx, fake, "", "subscription { x }", nil, nil) }()
	if _, ok := fake.recvClient(2 * time.Second); !ok {
		t.Fatal("no init")
	}
	fake.serverSend(wsMessage{Type: "connection_ack"})
	if _, ok := fake.recvClient(2 * time.Second); !ok {
		t.Fatal("no subscribe")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("pump did not return after context cancellation")
	}
	if !fake.isClosed() {
		t.Fatal("cancel did not close the fake")
	}
}

func healthyServer(fake *fakeTransport) {
	go func() {
		for {
			select {
			case b := <-fake.out:
				var m wsMessage
				_ = json.Unmarshal(b, &m)
				switch m.Type {
				case "connection_init":
					fake.serverSend(wsMessage{Type: "connection_ack"})
				case "subscribe":
					fake.serverSend(wsMessage{ID: "1", Type: "complete"})
					return
				}
			case <-time.After(2 * time.Second):
				return
			}
		}
	}()
}

func TestRunner_BackoffAndLogging(t *testing.T) {
	savedBase, savedMax := subReconnectDelay, subReconnectMax
	subReconnectDelay, subReconnectMax = 3*time.Second, time.Minute
	defer func() { subReconnectDelay, subReconnectMax = savedBase, savedMax }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	var waits []time.Duration
	var lines []string
	dials := 0
	r := subscriptionRunner{
		dial: func(ctx context.Context, wsURL, apiKey string) (wsTransport, error) {
			dials++
			if dials > 8 {
				cancel()
				return nil, ctx.Err()
			}
			if dials == 6 {
				fake := newFakeTransport()
				healthyServer(fake)
				return fake, nil
			}
			return nil, fmt.Errorf("dial boom %d", dials)
		},
		wait: func(ctx context.Context, d time.Duration) bool {
			mu.Lock()
			waits = append(waits, d)
			mu.Unlock()
			return true
		},
		logf: func(format string, args ...any) {
			mu.Lock()
			lines = append(lines, fmt.Sprintf(format, args...))
			mu.Unlock()
		},
	}
	r.run(ctx, "wss://example/subscriptions", "secret-key", "subscription { x }", nil, nil)
	mu.Lock()
	defer mu.Unlock()
	want := []time.Duration{3 * time.Second, 6 * time.Second, 12 * time.Second, 24 * time.Second, 48 * time.Second, 3 * time.Second, 3 * time.Second, 6 * time.Second}
	if len(waits) != len(want) {
		t.Fatalf("waits = %v, want %v", waits, want)
	}
	for i := range want {
		if waits[i] != want[i] {
			t.Fatalf("waits = %v, want %v", waits, want)
		}
	}
	if len(lines) != 2 {
		t.Fatalf("log lines = %d, want exactly 2 (one per streak): %v", len(lines), lines)
	}
	for _, l := range lines {
		if strings.Contains(l, "secret-key") {
			t.Fatalf("log line contains the API key: %q", l)
		}
		if !strings.Contains(l, "wss://example/subscriptions") {
			t.Fatalf("log line should name the URL: %q", l)
		}
	}
}

func TestRunner_CapNeverExceeded(t *testing.T) {
	savedBase, savedMax := subReconnectDelay, subReconnectMax
	subReconnectDelay, subReconnectMax = 3*time.Second, time.Minute
	defer func() { subReconnectDelay, subReconnectMax = savedBase, savedMax }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var waits []time.Duration
	dials := 0
	r := subscriptionRunner{
		dial: func(ctx context.Context, wsURL, apiKey string) (wsTransport, error) {
			dials++
			if dials > 12 {
				cancel()
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("down")
		},
		wait: func(ctx context.Context, d time.Duration) bool {
			waits = append(waits, d)
			return true
		},
		logf: func(string, ...any) {},
	}
	r.run(ctx, "wss://example/subscriptions", "", "subscription { x }", nil, nil)
	if len(waits) != 12 {
		t.Fatalf("waits = %d, want 12", len(waits))
	}
	for _, d := range waits {
		if d > time.Minute {
			t.Fatalf("wait %s exceeds cap %s", d, time.Minute)
		}
	}
}

func TestRunner_RefusalLogsServerMessage(t *testing.T) {
	savedBase, savedMax := subReconnectDelay, subReconnectMax
	subReconnectDelay, subReconnectMax = 3*time.Second, time.Minute
	defer func() { subReconnectDelay, subReconnectMax = savedBase, savedMax }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var lines []string
	dials := 0
	r := subscriptionRunner{
		dial: func(ctx context.Context, wsURL, apiKey string) (wsTransport, error) {
			dials++
			if dials > 1 {
				cancel()
				return nil, ctx.Err()
			}
			fake := newFakeTransport()
			go func() {
				for {
					select {
					case b := <-fake.out:
						var m wsMessage
						_ = json.Unmarshal(b, &m)
						switch m.Type {
						case "connection_init":
							fake.serverSend(wsMessage{Type: "connection_ack"})
						case "subscribe":
							fake.serverSend(wsMessage{ID: "1", Type: "error", Payload: json.RawMessage(`[{"message":"no-such-table"}]`)})
							return
						}
					case <-time.After(2 * time.Second):
						return
					}
				}
			}()
			return fake, nil
		},
		wait: func(ctx context.Context, d time.Duration) bool { return true },
		logf: func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) },
	}
	r.run(ctx, "wss://example/subscriptions", "k", "subscription { x }", nil, nil)
	if len(lines) != 1 {
		t.Fatalf("want 1 log line for the refusal, got %d: %v", len(lines), lines)
	}
	if !strings.Contains(lines[0], "no-such-table") {
		t.Fatalf("log should carry the server message, got %q", lines[0])
	}
}

func TestRunner_ResyncRule(t *testing.T) {
	savedBase, savedMax := subReconnectDelay, subReconnectMax
	subReconnectDelay, subReconnectMax = 3*time.Second, time.Minute
	defer func() { subReconnectDelay, subReconnectMax = savedBase, savedMax }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dials := 0
	subscribes := 0
	reloads := 0
	r := subscriptionRunner{
		dial: func(ctx context.Context, wsURL, apiKey string) (wsTransport, error) {
			dials++
			if dials > 3 {
				cancel()
				return nil, ctx.Err()
			}
			fake := newFakeTransport()
			go func() {
				for {
					select {
					case b := <-fake.out:
						var m wsMessage
						_ = json.Unmarshal(b, &m)
						switch m.Type {
						case "connection_init":
							fake.serverSend(wsMessage{Type: "connection_ack"})
						case "subscribe":
							fake.serverSend(wsMessage{ID: "1", Type: "complete"})
							return
						}
					case <-time.After(2 * time.Second):
						return
					}
				}
			}()
			return fake, nil
		},
		wait: func(ctx context.Context, d time.Duration) bool { return true },
		logf: func(string, ...any) {},
	}
	// Mirror watchSubscription's resync: reload after every subscribe past
	// the first dial attempt.
	origDial := r.dial
	var dialCount int
	r.dial = func(ctx context.Context, wsURL, apiKey string) (wsTransport, error) {
		dialCount++
		return origDial(ctx, wsURL, apiKey)
	}
	r.run(ctx, "wss://example/subscriptions", "", "subscription { x }",
		func(json.RawMessage) {},
		func() {
			subscribes++
			if dialCount > 1 {
				reloads++
			}
		})
	if subscribes != 3 {
		t.Fatalf("subscribes = %d, want 3", subscribes)
	}
	if reloads != 2 {
		t.Fatalf("reloads = %d, want 2 (every subscribe after the first)", reloads)
	}
}
