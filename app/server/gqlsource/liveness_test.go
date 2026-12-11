//go:build !js

package gqlsource

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// shrinkClientLiveness runs the ping protocol and the reconnect pause at
// test speed and restores them when the test ends. The pong wait stays 8×
// the ping interval, and wide enough in absolute terms that a pong delayed
// by a saturated scheduler is not read as a dead link: at 80ms the
// quiet-but-live test failed under a loaded machine (a pipe read timed out
// at 0.49s) while passing every time on an idle one.
func shrinkClientLiveness(t *testing.T) {
	t.Helper()
	ping, pong, hs, delay := wsPingInterval, wsPongWait, wsHandshakeTimeout, subReconnectDelay
	wsPingInterval, wsPongWait, wsHandshakeTimeout, subReconnectDelay = 50*time.Millisecond, 400*time.Millisecond, 200*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { wsPingInterval, wsPongWait, wsHandshakeTimeout, subReconnectDelay = ping, pong, hs, delay })
}

// TestPump_DeadServerIsDetected: a server that completes the handshake
// and then goes silent — answering nothing, not even pings — is a dead
// link. The pump must return within the pong wait so Watch re-dials,
// instead of waiting forever for an event that will never come.
func TestPump_DeadServerIsDetected(t *testing.T) {
	shrinkClientLiveness(t)
	clientEnd, serverEnd := net.Pipe()
	defer clientEnd.Close()
	defer serverEnd.Close()
	go func() {
		r := bufio.NewReader(serverEnd)
		readFrame(r) // connection_init
		b, _ := json.Marshal(wsMessage{Type: "connection_ack"})
		_ = writeFrame(serverEnd, opText, b, false)
		readFrame(r) // subscribe — then silence; the pipe is never read again
	}()

	done := make(chan error, 1)
	ws := &wsConn{conn: clientEnd, r: bufio.NewReader(clientEnd)}
	go func() {
		done <- pumpConn(context.Background(), ws, "", "subscription { x }", nil, nil)
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("pump returned nil on a dead link; want an error so Watch re-dials")
		}
	case <-time.After(20 * wsPongWait):
		t.Fatal("pump never noticed the server went silent")
	}
}

// TestPump_QuietLiveServerIsKept: a server that answers pings but sends
// no events keeps the subscription open well past the pong wait — quiet
// is not dead.
func TestPump_QuietLiveServerIsKept(t *testing.T) {
	shrinkClientLiveness(t)
	clientEnd, serverEnd := net.Pipe()
	defer clientEnd.Close()
	stop := make(chan struct{})
	go func() {
		defer serverEnd.Close()
		r := bufio.NewReader(serverEnd)
		readFrame(r)
		b, _ := json.Marshal(wsMessage{Type: "connection_ack"})
		_ = writeFrame(serverEnd, opText, b, false)
		readFrame(r)
		for {
			select {
			case <-stop:
				return
			default:
			}
			_, op, payload, err := readFrame(r)
			if err != nil {
				return
			}
			if op == opPing {
				_ = writeFrame(serverEnd, opPong, payload, false)
				continue
			}
			if op == opText {
				var m wsMessage
				if err := json.Unmarshal(payload, &m); err == nil && m.Type == "ping" {
					b, _ := json.Marshal(wsMessage{Type: "pong"})
					_ = writeFrame(serverEnd, opText, b, false)
				}
			}
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	ws := &wsConn{conn: clientEnd, r: bufio.NewReader(clientEnd)}
	go func() { done <- pumpConn(ctx, ws, "", "subscription { x }", nil, nil) }()
	select {
	case err := <-done:
		t.Fatalf("a quiet but live link was dropped: %v", err)
	case <-time.After(6 * wsPongWait):
	}
	close(stop)
	cancel()
	<-done
}

// TestWatch_ReloadsAfterEveryReconnect: events published while the link
// is down are gone, so every re-subscribe must be followed by a reload.
// The server here accepts the subscription and hangs up, over and over;
// the first connection must not reload (the initial page is already in
// flight) and every later one must.
func TestWatch_ReloadsAfterEveryReconnect(t *testing.T) {
	shrinkClientLiveness(t)
	var connections atomic.Int32
	var reloads atomic.Int32
	var reloadsDuringFirst atomic.Int32
	reloadsDuringFirst.Store(-1)
	var mu sync.Mutex

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: " + wsAcceptKey(r.Header.Get("Sec-WebSocket-Key")) + "\r\n\r\n"))
		br := bufio.NewReader(conn)
		readFrame(br)
		b, _ := json.Marshal(wsMessage{Type: "connection_ack"})
		_ = writeFrame(conn, opText, b, false)
		readFrame(br)
		n := connections.Add(1)
		if n == 1 {
			time.Sleep(50 * time.Millisecond)
			mu.Lock()
			reloadsDuringFirst.Store(reloads.Load())
			mu.Unlock()
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go watchSubscription(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), "", "subscription { x }", func() { reloads.Add(1) })

	deadline := time.Now().Add(5 * time.Second)
	for connections.Load() < 4 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if connections.Load() < 4 {
		t.Fatalf("only %d connections; Watch did not keep re-dialing", connections.Load())
	}
	if got := reloadsDuringFirst.Load(); got != 0 {
		t.Errorf("the first connection reloaded %d times; want 0 (the initial fetch covers it)", got)
	}
	if got := reloads.Load(); got < 2 {
		t.Errorf("%d reloads after %d connections; want one per reconnect", got, connections.Load())
	}
}

// TestWatchPayload_ReportsEveryDrop: the server accepts the subscription
// and hangs up, over and over. Every subscribe must be followed by exactly
// one drop, so the callback sequence strictly alternates connect, drop,
// connect, drop; cancelling the watch drops the final connection too.
func TestWatchPayload_ReportsEveryDrop(t *testing.T) {
	shrinkClientLiveness(t)
	var mu sync.Mutex
	var seq []string
	var connects atomic.Int32
	var drops atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: " + wsAcceptKey(r.Header.Get("Sec-WebSocket-Key")) + "\r\n\r\n"))
		br := bufio.NewReader(conn)
		readFrame(br)
		b, _ := json.Marshal(wsMessage{Type: "connection_ack"})
		_ = writeFrame(conn, opText, b, false)
		readFrame(br)
		// Hang up: returning closes conn, ending a subscribed connection.
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		WatchPayload(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), "", "subscription { x }", nil,
			func() {
				connects.Add(1)
				mu.Lock()
				seq = append(seq, "connect")
				mu.Unlock()
			}, func() {
				drops.Add(1)
				mu.Lock()
				seq = append(seq, "drop")
				mu.Unlock()
			})
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(seq)
		mu.Unlock()
		if n >= 6 {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			wg.Wait()
			t.Fatalf("only %d callbacks; WatchPayload did not keep re-dialing", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	snapshot := append([]string(nil), seq...)
	mu.Unlock()
	for i, s := range snapshot {
		want := "connect"
		if i%2 == 1 {
			want = "drop"
		}
		if s != want {
			t.Fatalf("callback sequence = %v; want strict connect/drop alternation", snapshot)
		}
	}
	cancel()
	wg.Wait()
	if got, want := drops.Load(), connects.Load(); got != want {
		t.Fatalf("after cancel: %d drops vs %d connects; every connect needs its drop", got, want)
	}
	if connects.Load() < 3 {
		t.Fatalf("only %d connections; want at least 3", connects.Load())
	}
}

// TestWatchPayload_NoDropWithoutSubscribe: the server closes the socket
// before connection_ack, so no attempt reaches subscribe. Neither onConnect
// nor onDrop may fire, no matter how many times the watch re-dials.
func TestWatchPayload_NoDropWithoutSubscribe(t *testing.T) {
	shrinkClientLiveness(t)
	var dials atomic.Int32
	var connects atomic.Int32
	var drops atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dials.Add(1)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		// Close before connection_ack: the handshake never completes.
		conn.Close()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go WatchPayload(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), "", "subscription { x }", nil,
		func() { connects.Add(1) }, func() { drops.Add(1) })

	deadline := time.Now().Add(5 * time.Second)
	for dials.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if dials.Load() < 3 {
		t.Fatalf("only %d dials; WatchPayload did not keep re-dialing", dials.Load())
	}
	// Settle: a late ack cannot arrive (the server never sends one), but
	// give the pump a moment in case a callback is in flight.
	time.Sleep(200 * time.Millisecond)
	if got := connects.Load(); got != 0 {
		t.Fatalf("onConnect fired %d times without a subscribe", got)
	}
	if got := drops.Load(); got != 0 {
		t.Fatalf("onDrop fired %d times without a subscribe", got)
	}
}
