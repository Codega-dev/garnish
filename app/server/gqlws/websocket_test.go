//go:build !js

package gqlws

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWSAcceptKey(t *testing.T) {
	// RFC 6455 §1.3 worked example.
	got := wsAcceptKey("dGhlIHNhbXBsZSBub25jZQ==")
	if got != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Errorf("wsAcceptKey = %q", got)
	}
}

func TestFrameRoundTrip(t *testing.T) {
	cases := []struct {
		name    string
		payload []byte
		mask    bool
	}{
		{"small-masked", []byte("hello"), true},
		{"small-unmasked", []byte("hello"), false},
		{"empty-masked", nil, true},
		{"medium-masked", bytes.Repeat([]byte("x"), 200), true},     // 16-bit length path
		{"large-unmasked", bytes.Repeat([]byte("y"), 70000), false}, // 64-bit length path
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := writeFrame(&buf, opText, c.payload, c.mask); err != nil {
				t.Fatalf("writeFrame: %v", err)
			}
			fin, opcode, got, err := readFrame(bufio.NewReader(&buf))
			if err != nil {
				t.Fatalf("readFrame: %v", err)
			}
			if !fin || opcode != opText {
				t.Errorf("fin=%v opcode=%#x", fin, opcode)
			}
			if !bytes.Equal(got, c.payload) {
				t.Errorf("payload round-trip mismatch: got %d bytes, want %d", len(got), len(c.payload))
			}
		})
	}
}

func TestReadMessageAutoPong(t *testing.T) {
	clientEnd, serverEnd := net.Pipe()
	defer clientEnd.Close()
	ws := &wsConn{conn: clientEnd, r: bufio.NewReader(clientEnd)}

	pongCh := make(chan byte, 1)
	go func() {
		defer serverEnd.Close()
		srvR := bufio.NewReader(serverEnd)
		_ = writeFrame(serverEnd, opPing, []byte("pd"), false)
		_, op, _, _ := readFrame(srvR) // the client's reply to the ping
		pongCh <- op
		_ = writeFrame(serverEnd, opText, []byte("hello"), false)
	}()

	msg, err := ws.readMessage()
	if err != nil {
		t.Fatalf("readMessage: %v", err)
	}
	if string(msg) != "hello" {
		t.Errorf("message = %q, want hello", msg)
	}
	if op := <-pongCh; op != opPong {
		t.Errorf("client replied to ping with opcode %#x, want pong", op)
	}
}

func TestReadMessageServerClose(t *testing.T) {
	clientEnd, serverEnd := net.Pipe()
	defer clientEnd.Close()
	ws := &wsConn{conn: clientEnd, r: bufio.NewReader(clientEnd)}

	go func() {
		_ = writeFrame(serverEnd, opClose, nil, false)
		serverEnd.Close()
	}()
	if _, err := ws.readMessage(); err == nil {
		t.Fatal("expected an error when the server sends a close frame")
	}
}

func TestDialWebSocket(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			t.Errorf("missing Upgrade: websocket header")
		}
		if got := r.Header.Get("Authorization"); got != "Bearer k" {
			t.Errorf("Authorization = %q, want Bearer k", got)
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Errorf("ResponseWriter is not a Hijacker")
			return
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\n" +
			"Upgrade: websocket\r\nConnection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: " + wsAcceptKey(r.Header.Get("Sec-WebSocket-Key")) + "\r\n\r\n"))
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	ws, err := dialTransport(context.Background(), wsURL, "k", wsHandshakeTimeout)
	if err != nil {
		t.Fatalf("dialTransport: %v", err)
	}
	_ = ws.close()
}

func TestDialWebSocketBadAccept(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\n" +
			"Upgrade: websocket\r\nConnection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: wrong-value\r\n\r\n"))
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	if _, err := dialWebSocket(context.Background(), wsURL, nil, wsHandshakeTimeout); err == nil {
		t.Fatal("expected an error for a bad Sec-WebSocket-Accept")
	}
}

func TestEndpoint(t *testing.T) {
	cases := map[string]string{
		// /query is rewritten to /subscriptions on the codegen server.
		"http://host/query":        "ws://host/subscriptions",
		"https://host/query":       "wss://host/subscriptions",
		"http://host:8080/query":   "ws://host:8080/subscriptions",
		"ws://host/subscriptions":  "ws://host/subscriptions",
		"wss://host/subscriptions": "wss://host/subscriptions",
		"http://host/other":        "ws://host/other",
	}
	for in, want := range cases {
		if got := Endpoint(in); got != want {
			t.Errorf("Endpoint(%q) = %q, want %q", in, got, want)
		}
	}
}

// fakeSubServer plays the server side of graphql-transport-ws over conn:
// accept connection_init, send connection_ack, accept subscribe, then send
// nextCount "next" messages followed by "complete".
func fakeSubServer(t *testing.T, conn net.Conn, nextCount int) {
	t.Helper()
	defer conn.Close()
	r := bufio.NewReader(conn)
	send := func(m wsMessage) {
		b, _ := json.Marshal(m)
		_ = writeFrame(conn, opText, b, false)
	}
	recv := func() (wsMessage, bool) {
		_, _, payload, err := readFrame(r)
		if err != nil {
			return wsMessage{}, false
		}
		var m wsMessage
		_ = json.Unmarshal(payload, &m)
		return m, true
	}
	if m, ok := recv(); !ok || m.Type != "connection_init" {
		t.Errorf("server: expected connection_init, got %q (ok=%v)", m.Type, ok)
		return
	}
	send(wsMessage{Type: "connection_ack"})
	if m, ok := recv(); !ok || m.Type != "subscribe" {
		t.Errorf("server: expected subscribe, got %q (ok=%v)", m.Type, ok)
		return
	}
	for i := 0; i < nextCount; i++ {
		send(wsMessage{ID: subscriptionID, Type: "next",
			Payload: json.RawMessage(`{"data":{"usersEvents":{"eventType":"users.created"}}}`)})
	}
	send(wsMessage{ID: subscriptionID, Type: "complete"})
}

func TestPumpConn_Raw(t *testing.T) {
	clientEnd, serverEnd := net.Pipe()
	defer clientEnd.Close()

	got := 0

	go fakeSubServer(t, serverEnd, 2)

	ws := &wsConn{conn: clientEnd, r: bufio.NewReader(clientEnd)}
	err := pumpConn(context.Background(), ws, "", "subscription { x }", func(json.RawMessage) { got++ }, nil)
	if err == nil {
		t.Fatal("expected the pump to end with the complete message")
	}
	if got != 2 {
		t.Errorf("onNext ran %d times, want 2", got)
	}
}

func TestPumpConn_RawRespondsToProtocolPing(t *testing.T) {
	clientEnd, serverEnd := net.Pipe()
	defer clientEnd.Close()

	pongType := make(chan string, 1)
	go func() {
		defer serverEnd.Close()
		r := bufio.NewReader(serverEnd)
		send := func(m wsMessage) {
			b, _ := json.Marshal(m)
			_ = writeFrame(serverEnd, opText, b, false)
		}
		recv := func() wsMessage {
			_, _, p, _ := readFrame(r)
			var m wsMessage
			_ = json.Unmarshal(p, &m)
			return m
		}
		recv() // connection_init
		send(wsMessage{Type: "connection_ack"})
		recv() // subscribe
		send(wsMessage{Type: "ping"})
		pongType <- recv().Type // the client's reply
		send(wsMessage{Type: "complete"})
	}()

	ws := &wsConn{conn: clientEnd, r: bufio.NewReader(clientEnd)}
	_ = pumpConn(context.Background(), ws, "", "subscription { x }", nil, nil)

	select {
	case typ := <-pongType:
		if typ != "pong" {
			t.Errorf("client replied to a protocol ping with %q, want pong", typ)
		}
	case <-time.After(2 * time.Second):
		t.Error("server never received a reply to its ping")
	}
}

func TestPumpConn_RawContextCancel(t *testing.T) {
	clientEnd, serverEnd := net.Pipe()
	defer clientEnd.Close()
	defer serverEnd.Close()

	ctx, cancel := context.WithCancel(context.Background())
	// A server that completes the handshake then goes silent.
	subscribed := make(chan struct{})
	go func() {
		r := bufio.NewReader(serverEnd)
		readFrame(r) // connection_init
		b, _ := json.Marshal(wsMessage{Type: "connection_ack"})
		_ = writeFrame(serverEnd, opText, b, false)
		readFrame(r) // subscribe
		close(subscribed)
		<-ctx.Done()
	}()

	done := make(chan error, 1)
	ws := &wsConn{conn: clientEnd, r: bufio.NewReader(clientEnd)}
	go func() { done <- pumpConn(ctx, ws, "", "subscription { x }", nil, nil) }()

	select {
	case <-subscribed:
	case <-time.After(2 * time.Second):
		t.Fatal("the pump never subscribed")
	}
	cancel()
	select {
	case <-done:
		// the pump returned after the context was cancelled — good.
	case <-time.After(2 * time.Second):
		t.Fatal("the pump did not return after context cancellation")
	}
}
