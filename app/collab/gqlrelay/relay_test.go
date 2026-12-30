package gqlrelay

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/internal/testwait"

	"example.com/garnish/app/collab"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/internal/wstest"
)

// TestRelay_PublishShape pins the mutation the relay speaks: omni's
// ephemeral publish with type + JSON payload (subscriptions-and-events).
func TestRelay_PublishShape(t *testing.T) {
	var gotQuery string
	var gotVars map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
		}
		gotQuery, gotVars = req.Query, req.Variables
		_, _ = w.Write([]byte(`{"data":{"publish":true}}`))
	}))
	defer srv.Close()

	relay := &Relay{Exec: gql.New(srv.URL, "k"), Endpoint: srv.URL, APIKey: "k"}
	payload := map[string]any{"kind": "presence", "author": "uA"}
	if err := relay.Publish(context.Background(), "doc/n.md", payload); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if !strings.Contains(gotQuery, "publish(") || !strings.Contains(gotQuery, "$type") {
		t.Fatalf("query = %q", gotQuery)
	}
	if gotVars["type"] != "doc/n.md" {
		t.Fatalf("vars = %v", gotVars)
	}
	inner, ok := gotVars["payload"].(map[string]any)
	if !ok || inner["kind"] != "presence" || inner["author"] != "uA" {
		t.Fatalf("payload = %v", gotVars["payload"])
	}
}

// TestDocEventsQuery pins the subscription shape and its quoting: paths
// carry slashes and may carry quotes, and the channel must survive them.
func TestDocEventsQuery(t *testing.T) {
	q := docEventsQuery(`doc/a"b/c.md`)
	if !strings.Contains(q, `events(types: ["doc/a\"b/c.md"])`) {
		t.Fatalf("query = %q", q)
	}
	for _, want := range []string{"eventType", "resourceType", "payload", "actorUserID", "occurredAt"} {
		if !strings.Contains(q, want) {
			t.Fatalf("query misses %q: %q", want, q)
		}
	}
}

// wireServer is a scripted graphql-transport-ws peer over a real socket:
// it runs the HTTP upgrade, answers connection_init, captures the
// subscribe query, and pushes scripted next payloads. It exercises the
// production dial/handshake/framing path (Relay.Watch) with no omni.
type wireServer struct {
	t        *testing.T
	ln       net.Listener
	subQuery chan string
	push     chan json.RawMessage
	done     chan struct{}
}

func newWireServer(t *testing.T) *wireServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := &wireServer{t: t, ln: ln, subQuery: make(chan string, 1), push: make(chan json.RawMessage, 4), done: make(chan struct{})}
	go s.serve()
	t.Cleanup(func() { ln.Close(); <-s.done; close(s.push) })
	return s
}

func (s *wireServer) serve() {
	defer close(s.done)
	conn, err := s.ln.Accept()
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(conn)
	// HTTP upgrade: read headers, answer 101 with the accept key.
	var key string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			s.t.Errorf("upgrade read: %v", err)
			return
		}
		if strings.HasPrefix(line, "Sec-WebSocket-Key:") {
			key = strings.TrimSpace(strings.TrimPrefix(line, "Sec-WebSocket-Key:"))
		}
		if line == "\r\n" {
			break
		}
	}
	accept := wsAccept(s.t, key)
	if _, err := io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\n"+
		"Upgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Accept: "+accept+"\r\n"+
		"Sec-WebSocket-Protocol: graphql-transport-ws\r\n\r\n"); err != nil {
		s.t.Errorf("upgrade write: %v", err)
		return
	}
	_ = conn.SetDeadline(time.Time{}) // sparse events from here
	writeFrame := func(payload []byte) {
		s.t.Helper()
		hdr := []byte{0x81}
		if len(payload) <= 125 {
			hdr = append(hdr, byte(len(payload)))
		} else {
			hdr = append(hdr, 126, byte(len(payload)>>8), byte(len(payload)))
		}
		if _, err := conn.Write(append(hdr, payload...)); err != nil {
			s.t.Errorf("frame write: %v", err)
		}
	}
	send := func(v any) {
		raw, err := json.Marshal(v)
		if err != nil {
			s.t.Fatalf("marshal: %v", err)
		}
		writeFrame(raw)
	}
	// Pump client frames until the test ends; pushed payloads go out as
	// next frames addressed to subscription id "1".
	go func() {
		for p := range s.push {
			send(map[string]any{"id": "1", "type": "next", "payload": p})
		}
	}()
	for {
		msg, err := readClientFrame(r)
		if err != nil || len(msg) == 0 {
			return // client went away (including its close frame); test over
		}
		var m struct {
			ID      string          `json:"id"`
			Type    string          `json:"type"`
			Payload json.RawMessage `json:"payload"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			s.t.Errorf("client frame: %v", err)
			return
		}
		switch m.Type {
		case "connection_init":
			send(map[string]any{"type": "connection_ack"})
		case "ping":
			send(map[string]any{"type": "pong"})
		case "subscribe":
			var sub struct {
				Query string `json:"query"`
			}
			if err := json.Unmarshal(m.Payload, &sub); err != nil {
				s.t.Errorf("subscribe payload: %v", err)
				return
			}
			select {
			case s.subQuery <- sub.Query:
			default:
			}
		case "pong":
			// keepalive answer; nothing to do
		case "complete":
			return
		}
	}
}

// wsAccept computes the RFC 6455 accept value (mirrors the client's
// check; implemented here so the test doesn't reach into gqlsource).
func wsAccept(t *testing.T, key string) string {
	t.Helper()
	if key == "" {
		t.Fatalf("no Sec-WebSocket-Key offered")
	}
	h := sha1.New()
	h.Write([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// readClientFrame reads one masked client text frame.
func readClientFrame(r *bufio.Reader) ([]byte, error) {
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return nil, err
	}
	n := int(hdr[1] & 0x7F)
	switch n {
	case 126:
		ext := make([]byte, 2)
		if _, err := io.ReadFull(r, ext); err != nil {
			return nil, err
		}
		n = int(ext[0])<<8 | int(ext[1])
	case 127:
		ext := make([]byte, 8)
		if _, err := io.ReadFull(r, ext); err != nil {
			return nil, err
		}
		n = 0
		for _, b := range ext {
			n = n<<8 | int(b)
		}
	}
	var mask [4]byte
	if hdr[1]&0x80 != 0 {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return nil, err
		}
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	for i := range payload {
		payload[i] ^= mask[i%4]
	}
	return payload, nil
}

// TestRelay_WatchLiveWire drives the production subscription path
// (dial, handshake, framing, event decode, connect callback) against a
// scripted socket peer: the subscribe query carries the channel, and a
// pushed event arrives decoded with its actor.
func TestRelay_WatchLiveWire(t *testing.T) {
	srv := newWireServer(t)
	relay := &Relay{Endpoint: "http://" + srv.ln.Addr().String() + "/query", APIKey: "k"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	var events []collab.Event
	connected := make(chan struct{}, 4)
	disconnected := make(chan struct{}, 4)
	go relay.Watch(ctx, "doc/n.md", func(ev collab.Event) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	}, func() { connected <- struct{}{} }, func() { disconnected <- struct{}{} })

	select {
	case q := <-srv.subQuery:
		if !strings.Contains(q, `"doc/n.md"`) {
			t.Fatalf("subscribe query = %q", q)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("no subscribe arrived")
	}
	select {
	case <-connected:
	case <-time.After(10 * time.Second):
		t.Fatalf("onConnect never fired")
	}

	srv.push <- json.RawMessage(`{"data":{"events":{"eventType":"doc/n.md",` +
		`"resourceType":"doc/n.md","payload":{"kind":"presence","author":"uB"},` +
		`"actorUserID":"u9"}}}`)
	testwait.Until(t, 10*time.Second, "pushed event to be delivered", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(events) > 0
	})
	mu.Lock()
	if events[0].Actor != "u9" || !strings.Contains(string(events[0].Payload), "presence") {
		t.Fatalf("event = %+v", events[0])
	}
	mu.Unlock()

	cancel()
	select {
	case <-disconnected:
	case <-time.After(10 * time.Second):
		t.Fatalf("onDisconnect never fired after cancel")
	}
}

// A missing grant is a refusal, for listening and for publishing; any other
// failure is not.
func TestRelay_Refusals(t *testing.T) {
	answer := `{"errors":[{"message":"not authorized to write channel:doc.*"}]}`
	subs := &wstest.Server{}
	subs.Deny("not authorized to subscribe channel:doc.*")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/subscriptions" {
			subs.ServeHTTP(w, r)
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	defer subs.Drop(true)
	relay := &Relay{Exec: gql.New(srv.URL+"/query", "k"), Endpoint: srv.URL + "/query", APIKey: "k"}
	if err := relay.Publish(context.Background(), "doc.n.md", nil); !errors.Is(err, collab.ErrRefused) {
		t.Errorf("publish = %v", err)
	}
	fired := false
	if err := relay.Watch(context.Background(), "doc.n.md", nil, func() { fired = true }, nil); !errors.Is(err, collab.ErrRefused) || fired {
		t.Errorf("watch = %v, connected %v", err, fired)
	}
	answer = `{"errors":[{"message":"database is busy"}]}`
	if err := relay.Publish(context.Background(), "doc.n.md", nil); err == nil || errors.Is(err, collab.ErrRefused) {
		t.Errorf("a busy server is taken for a refusal: %v", err)
	}
}

func TestWire_DecodeEvent(t *testing.T) {
	frame := `{"data":{"events":{"eventType":"doc/n.md","resourceType":"doc/n.md",` +
		`"payload":{"kind":"presence","author":"uB"},"actorUserID":"u9","occurredAt":"2026-01-01T00:00:00Z"}}}`
	ev, ok := decodeEvent(json.RawMessage(frame), "doc/n.md", "")
	if !ok {
		t.Fatalf("good frame dropped")
	}
	if ev.Actor != "u9" || !strings.Contains(string(ev.Payload), "presence") {
		t.Fatalf("decoded: %+v", ev)
	}
	// Misrouted frames never leak across channels.
	for _, bad := range []string{
		`{"data":{"events":{"eventType":"doc/other","resourceType":"doc/other","payload":{"kind":"op"}}}}`,
		`{"data":{"events":{"eventType":"doc/n.md","resourceType":"doc/n.md"}}}`,
		`{"data":{"nope":{}}}`,
		`{}`,
	} {
		if _, ok := decodeEvent(json.RawMessage(bad), "doc/n.md", ""); ok {
			t.Errorf("accepted %s", bad)
		}
	}
}

// A relay for a group publishes for it, and takes nothing that was published on the
// same channel for another.
func TestRelay_ForGroup(t *testing.T) {
	var vars map[string]any
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string
			Variables map[string]any
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		query, vars = req.Query, req.Variables
		_, _ = w.Write([]byte(`{"data":{"publish":true}}`))
	}))
	defer srv.Close()
	everywhere := &Relay{Exec: gql.New(srv.URL, "k"), Endpoint: srv.URL, APIKey: "k"}
	relay := everywhere.ForGroup("g1").(*Relay)
	if err := relay.Publish(context.Background(), "doc.x", nil); err != nil {
		t.Fatal(err)
	}
	if vars["group"] != "g1" || !strings.Contains(query, "groupID: $group") {
		t.Errorf("published %q with %v", query, vars)
	}
	if everywhere.GroupID != "" {
		t.Error("the relay it came from changed")
	}
	if !strings.Contains(docEventsQuery("doc.x"), "groupID") {
		t.Error("the subscription does not ask for the group")
	}
	for group, want := range map[string]bool{"g1": true, "g2": false, "": false} {
		frame := `{"data":{"events":{"eventType":"doc.x","resourceType":"doc.x","groupID":"` + group + `","payload":{"kind":"op"}}}}`
		if _, ok := decodeEvent(json.RawMessage(frame), "doc.x", relay.GroupID); ok != want {
			t.Errorf("an event for the group %q is taken: %v", group, ok)
		}
	}
}
