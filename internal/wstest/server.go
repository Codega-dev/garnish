package wstest

import (
	"bufio"
	"crypto/sha1" //nolint:gosec // the WebSocket accept key is defined over SHA-1
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// Server accepts graphql-transport-ws subscriptions. Mount it as an
// http.Handler at the path the client dials (/subscriptions). The zero value is
// ready.
type Server struct {
	mu     sync.Mutex
	conns  []*conn
	opened int
	refuse bool
	denied string
}

type conn struct {
	net   net.Conn
	wmu   sync.Mutex
	query string
}

type message struct {
	ID      string          `json:"id,omitempty"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// ServeHTTP runs one connection until either side ends it.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	refuse := s.refuse
	s.mu.Unlock()
	hj, ok := w.(http.Hijacker)
	if refuse || !ok {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	raw, _, err := hj.Hijack()
	if err != nil {
		return
	}
	defer raw.Close()
	sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")) //nolint:gosec // as above
	_, _ = io.WriteString(raw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Accept: "+base64.StdEncoding.EncodeToString(sum[:])+"\r\n\r\n")
	c := &conn{net: raw}
	defer s.remove(c)
	br := bufio.NewReader(raw)
	for {
		op, payload, err := readFrame(br)
		if err != nil || op == 0x8 {
			return
		}
		if op == 0x9 {
			c.write(0xA, payload)
			continue
		}
		var m message
		if json.Unmarshal(payload, &m) != nil {
			continue
		}
		switch m.Type {
		case "connection_init":
			c.send(message{Type: "connection_ack"})
		case "ping":
			c.send(message{Type: "pong"})
		case "subscribe":
			var p struct {
				Query string `json:"query"`
			}
			_ = json.Unmarshal(m.Payload, &p)
			c.query = p.Query
			s.mu.Lock()
			s.opened++
			denied := s.denied
			if denied == "" {
				s.conns = append(s.conns, c)
			}
			s.mu.Unlock()
			if denied != "" {
				// omni keeps the socket open after a refusal.
				body, _ := json.Marshal([]map[string]string{{"message": denied}})
				c.send(message{ID: m.ID, Type: "error", Payload: body})
			}
		}
	}
}

func (s *Server) remove(c *conn) {
	s.mu.Lock()
	s.conns = slices.DeleteFunc(s.conns, func(o *conn) bool { return o == c })
	s.mu.Unlock()
}

// Open is how many subscriptions are open now.
func (s *Server) Open() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns)
}

// Deny answers every subscription from now on with the error message, as omni does
// for a channel the caller has no grant for; "" allows them again.
func (s *Server) Deny(message string) {
	s.mu.Lock()
	s.denied = message
	s.mu.Unlock()
}

// Opened is how many subscriptions were ever opened.
func (s *Server) Opened() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opened
}

// Queries are the texts of the open subscriptions.
func (s *Server) Queries() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, c := range s.conns {
		out = append(out, c.query)
	}
	return out
}

// Event sends an ephemeral event of the given type to every open subscription
// whose query names that type.
func (s *Server) Event(eventType string, payload any) {
	body, _ := json.Marshal(map[string]any{"data": map[string]any{"events": map[string]any{
		"eventType": eventType, "resourceType": eventType, "payload": payload, "occurredAt": "2026-01-01T00:00:00Z"}}})
	s.mu.Lock()
	conns := slices.Clone(s.conns)
	s.mu.Unlock()
	for _, c := range conns {
		if strings.Contains(c.query, eventType) {
			c.send(message{ID: "1", Type: "next", Payload: body})
		}
	}
}

// Drop closes every open connection. While refuse is true new ones are turned
// away too.
func (s *Server) Drop(refuse bool) {
	s.mu.Lock()
	s.refuse = refuse
	conns := slices.Clone(s.conns)
	s.mu.Unlock()
	for _, c := range conns {
		_ = c.net.Close()
	}
}

func (c *conn) send(m message) {
	b, _ := json.Marshal(m)
	c.write(0x1, b)
}

// write sends one unmasked frame, as a server must.
func (c *conn) write(op byte, payload []byte) {
	head := []byte{0x80 | op}
	switch n := len(payload); {
	case n <= 125:
		head = append(head, byte(n))
	case n <= 0xFFFF:
		head = binary.BigEndian.AppendUint16(append(head, 126), uint16(n))
	default:
		head = binary.BigEndian.AppendUint64(append(head, 127), uint64(n))
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, _ = c.net.Write(append(head, payload...))
}

// readFrame reads one client frame, which is always masked and never
// fragmented here.
func readFrame(r *bufio.Reader) (op byte, payload []byte, err error) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	n := uint64(h[1] & 0x7F)
	switch n {
	case 126:
		var b [2]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, nil, err
		}
		n = binary.BigEndian.Uint64(b[:])
	}
	var mask [4]byte
	if _, err := io.ReadFull(r, mask[:]); err != nil {
		return 0, nil, err
	}
	payload = make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	for i := range payload {
		payload[i] ^= mask[i%4]
	}
	return h[0] & 0x0F, payload, nil
}
