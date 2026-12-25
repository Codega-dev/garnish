//go:build !js

package gqlws

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// WebSocket opcodes (RFC 6455 §5.2).
const (
	opContinuation = 0x0
	opText         = 0x1
	opBinary       = 0x2
	opClose        = 0x8
	opPing         = 0x9
	opPong         = 0xA
)

// wsMagic is the RFC 6455 GUID a server concatenates with the client key to
// form the Sec-WebSocket-Accept value.
const wsMagic = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// maxResponse bounds one frame read into memory; a larger one is refused.
const maxResponse = 8 << 20 // 8 MiB

// wsCloseTimeout bounds the courtesy close-frame write during teardown so
// close never blocks when the peer has stopped reading.
const wsCloseTimeout = 500 * time.Millisecond

// wsWriteWait bounds one frame write so a peer that stopped reading fails
// the write instead of blocking the pump forever. Only the non-js build
// uses a write deadline; the browser build relies on the pump's watchdog
// instead. Var so tests can shrink it.
var wsWriteWait = 10 * time.Second

// wsConn is the native transport behind wsTransport: a minimal RFC 6455
// WebSocket *client* connection over a raw net.Conn. It speaks just enough
// of the protocol for graphql-transport-ws: masked client frames out,
// server frames in, ping answered with pong, close on demand. The browser's
// transport is jsConn in websocket_js.go.
//
// **invariant:** every client-sent frame is masked (RFC 6455 §5.3 requires
// it); concurrent writes are serialised so a frame is never interleaved.
type wsConn struct {
	conn      net.Conn
	r         *bufio.Reader
	wmu       sync.Mutex // serialises frame writes (pump replies vs. keepalive pings)
	closeOnce sync.Once  // makes close idempotent without deadlocking a blocked writer
}

// dialTransport opens the native transport: it builds the Authorization
// header when the key is set, exactly as the pump sends it in
// connection_init, and dials the raw socket. The handshake must finish
// within handshake.
func dialTransport(ctx context.Context, wsURL, apiKey string, handshake time.Duration) (wsTransport, error) {
	header := http.Header{}
	if apiKey != "" {
		header.Set("Authorization", "Bearer "+apiKey)
	}
	return dialWebSocket(ctx, wsURL, header, handshake)
}

// dialWebSocket opens a WebSocket connection to rawURL (ws:// or wss://),
// performing the HTTP/1.1 upgrade handshake. extra headers (e.g.
// Authorization) are added to the upgrade request.
func dialWebSocket(ctx context.Context, rawURL string, extra http.Header, handshake time.Duration) (*wsConn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("gqlws: bad websocket URL %q: %w", rawURL, err)
	}
	useTLS := u.Scheme == "wss"
	host := u.Host
	if u.Port() == "" {
		if useTLS {
			host += ":443"
		} else {
			host += ":80"
		}
	}

	var conn net.Conn
	if useTLS {
		conn, err = (&tls.Dialer{Config: &tls.Config{ServerName: u.Hostname()}}).DialContext(ctx, "tcp", host)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", host)
	}
	if err != nil {
		return nil, fmt.Errorf("gqlws: dialing %s: %w", rawURL, err)
	}
	_ = conn.SetDeadline(time.Now().Add(handshake))

	var keyBytes [16]byte
	if _, err := rand.Read(keyBytes[:]); err != nil {
		conn.Close()
		return nil, err
	}
	key := base64.StdEncoding.EncodeToString(keyBytes[:])

	if err := writeUpgradeRequest(conn, u, key, extra); err != nil {
		conn.Close()
		return nil, fmt.Errorf("gqlws: websocket handshake: %w", err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("gqlws: reading handshake response: %w", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		conn.Close()
		return nil, fmt.Errorf("gqlws: websocket upgrade refused: HTTP %d", resp.StatusCode)
	}
	if resp.Header.Get("Sec-WebSocket-Accept") != wsAcceptKey(key) {
		conn.Close()
		return nil, fmt.Errorf("gqlws: websocket handshake: bad Sec-WebSocket-Accept")
	}
	_ = conn.SetDeadline(time.Time{}) // handshake done — clear the deadline
	return &wsConn{conn: conn, r: br}, nil
}

// writeUpgradeRequest sends the HTTP/1.1 GET that requests the WebSocket
// upgrade, offering the graphql-transport-ws subprotocol.
func writeUpgradeRequest(w io.Writer, u *url.URL, key string, extra http.Header) error {
	var b strings.Builder
	fmt.Fprintf(&b, "GET %s HTTP/1.1\r\n", u.RequestURI())
	fmt.Fprintf(&b, "Host: %s\r\n", u.Host)
	b.WriteString("Upgrade: websocket\r\n")
	b.WriteString("Connection: Upgrade\r\n")
	fmt.Fprintf(&b, "Sec-WebSocket-Key: %s\r\n", key)
	b.WriteString("Sec-WebSocket-Version: 13\r\n")
	b.WriteString("Sec-WebSocket-Protocol: graphql-transport-ws\r\n")
	for name, values := range extra {
		for _, v := range values {
			fmt.Fprintf(&b, "%s: %s\r\n", name, v)
		}
	}
	b.WriteString("\r\n")
	_, err := io.WriteString(w, b.String())
	return err
}

// wsAcceptKey computes the Sec-WebSocket-Accept value a server must return
// for clientKey (RFC 6455 §4.2.2).
func wsAcceptKey(clientKey string) string {
	h := sha1.New()
	h.Write([]byte(clientKey + wsMagic))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// writeText sends data as a single masked text frame.
func (c *wsConn) writeText(data []byte) error { return c.send(opText, data) }

// send writes one masked frame, serialised against other writers and
// bounded by wsWriteWait so a peer that stopped reading fails the write
// instead of blocking the pump forever.
func (c *wsConn) send(opcode byte, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
	return writeFrame(c.conn, opcode, payload, true)
}

// readMessage returns the next application (text/binary) message. Control
// frames are handled inline: a ping is answered with a pong, a pong is
// dropped, a close ends the stream with an error. Fragmented messages are
// reassembled across continuation frames.
func (c *wsConn) readMessage() ([]byte, error) {
	var msg []byte
	for {
		fin, opcode, payload, err := readFrame(c.r)
		if err != nil {
			return nil, err
		}
		switch opcode {
		case opPing:
			if err := c.send(opPong, payload); err != nil {
				return nil, err
			}
		case opPong:
			// keepalive acknowledgement — nothing to do
		case opClose:
			return nil, fmt.Errorf("gqlws: websocket closed by server")
		case opText, opBinary, opContinuation:
			msg = append(msg, payload...)
			if fin {
				return msg, nil
			}
		default:
			return nil, fmt.Errorf("gqlws: unexpected websocket opcode %#x", opcode)
		}
	}
}

// close sends a best-effort close frame and drops the connection. The
// close-frame write is deadline-bounded so teardown never hangs on a peer
// that has stopped reading. It never blocks on the write mutex: when a
// ping or reply holds it (a write blocked on a dead link), close skips the
// frame and closes the connection, which unblocks the writer and any
// blocked read. Idempotent via closeOnce.
//
// **invariant:** close never waits for a concurrent writeText.
func (c *wsConn) close() error {
	c.closeOnce.Do(func() {
		if c.wmu.TryLock() {
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsCloseTimeout))
			_ = writeFrame(c.conn, opClose, nil, true)
			c.wmu.Unlock()
		}
		_ = c.conn.Close()
	})
	return nil
}

// writeFrame writes one RFC 6455 frame. When mask is true (every client
// frame) the payload is masked with a fresh random key.
func writeFrame(w io.Writer, opcode byte, payload []byte, mask bool) error {
	n := len(payload)
	header := make([]byte, 0, 14)
	header = append(header, 0x80|opcode) // FIN set — this implementation never fragments

	var lenByte byte
	switch {
	case n <= 125:
		lenByte = byte(n)
	case n <= 0xFFFF:
		lenByte = 126
	default:
		lenByte = 127
	}
	if mask {
		lenByte |= 0x80
	}
	header = append(header, lenByte)
	switch {
	case n > 0xFFFF:
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		header = append(header, ext[:]...)
	case n > 125:
		var ext [2]byte
		binary.BigEndian.PutUint16(ext[:], uint16(n))
		header = append(header, ext[:]...)
	}

	body := payload
	if mask {
		var key [4]byte
		if _, err := rand.Read(key[:]); err != nil {
			return err
		}
		header = append(header, key[:]...)
		body = make([]byte, n)
		for i := 0; i < n; i++ {
			body[i] = payload[i] ^ key[i%4]
		}
	}
	if _, err := w.Write(header); err != nil {
		return err
	}
	if len(body) > 0 {
		if _, err := w.Write(body); err != nil {
			return err
		}
	}
	return nil
}

// readFrame reads one RFC 6455 frame. A masked frame (which a well-behaved
// server never sends, but a peer in tests may) is unmasked before return.
func readFrame(r *bufio.Reader) (fin bool, opcode byte, payload []byte, err error) {
	b0, err := r.ReadByte()
	if err != nil {
		return false, 0, nil, err
	}
	b1, err := r.ReadByte()
	if err != nil {
		return false, 0, nil, err
	}
	fin = b0&0x80 != 0
	opcode = b0 & 0x0F
	masked := b1&0x80 != 0

	length := int64(b1 & 0x7F)
	switch length {
	case 126:
		var ext [2]byte
		if _, err = io.ReadFull(r, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = int64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err = io.ReadFull(r, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = int64(binary.BigEndian.Uint64(ext[:]))
	}
	if length < 0 || length > maxResponse {
		return false, 0, nil, fmt.Errorf("gqlws: websocket frame too large (%d bytes)", length)
	}

	var mask [4]byte
	if masked {
		if _, err = io.ReadFull(r, mask[:]); err != nil {
			return false, 0, nil, err
		}
	}
	payload = make([]byte, length)
	if _, err = io.ReadFull(r, payload); err != nil {
		return false, 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return fin, opcode, payload, nil
}
