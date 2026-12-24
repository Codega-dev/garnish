package pages

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// wsMagic is the RFC 6455 GUID a server hashes the client's key with; this
// test speaks the handshake itself, so it needs the constant (the client's
// own is unexported in gqlsource).
const wsMagic = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// wsOpText is a text frame opcode; wsOpClose closes the connection.
const (
	wsOpText  = 0x1
	wsOpClose = 0x8
)

// TestGeneratedBinding_UnmountCancelsTheWatchContext is the runtime half of
// the contract app/models/datasetio's generator emits, whose text
// TestGeneratedBindingCancelsWatchOnUnmount holds: a generated bindData
// declares `ctx, cancel := context.WithCancel(context.Background())` and
// registers `cancel` on the page with AddUnmountCancel, then hands ctx to
// `go src.Watch(ctx)`. So the context the page's watch runs on ends when
// core.FireUnmount fires — the permanent removal RemoveChild performs, and
// what the shell does on every rebuild. With the old `ctx :=
// context.Background()` the watch could not be ended, so every rebuild left
// another set of watch goroutines and server subscriptions behind.
//
// The page here is a generated binding — Groups, whose bindData is
// generator output — against a fake GraphQL server that also serves the
// subscription endpoint the source's wsURL derives from it. The observation
// is the subscription connection itself, which is what the watch's context
// holds open: it is established once the page is live, and the watch's
// context — the one bindData declared and the cancel it registered on the
// page — must end it. So: build the page, wake its source the way its own
// OnAppear does, wait for the page's watch to open a subscription; unmount
// the page with core.FireUnmount, which runs the generator's cancel; and
// require that this page's connection is closed from within a second. That
// fails for a watch on context.Background(), whose connection stays open
// after the unmount, and it fails for the generator that does not register
// the cancel on the page, since then nothing closes it.
func TestGeneratedBinding_UnmountCancelsTheWatchContext(t *testing.T) {
	// The watch reconnects and liveness are measured in seconds here; the
	// production waits are a minute or more, and the reconnect must not be
	// so quick that a page whose watch has ended keeps dialling.
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	srv := newBindingUnmountServer(t)
	seedTestSettings(t, appsettings.Settings{ServerURL: srv.URL, APIKey: "test-token"})

	page := NewGroups()
	if page == nil {
		t.Fatal("NewGroups built no page")
	}
	tree, _ := core.FindByID(page, "groups-tree").(*inputs.Tree)
	if tree == nil {
		t.Fatal("the generated Groups binding has no groups-tree")
	}
	src, ok := tree.Source().(*gqlsource.Source)
	if !ok || src == nil {
		t.Fatal("the generated Groups binding installed no gqlsource.Source")
	}

	// Wake the source the way the page's own OnAppear does: a dormant source
	// never opens a subscription, so nothing of the page's watch is observable
	// until this runs.
	src.Activate()

	// The page's watch dials the subscription endpoint its source derives from
	// the server URL, and stays subscribed: this is the connection the
	// generated `go src.Watch(ctx)` holds open on the context bindData
	// declared.
	sub, ok := srv.awaitSubscription(3 * time.Second)
	if !ok {
		t.Fatal("the page's watch never opened a subscription: the generated binding started no watch")
	}

	// The watch's context is live while the page is mounted, so the page also
	// pages its one row in: the binding is a binding, not a stub.
	if n := firstBindingRow(t, tree); n == nil {
		t.Fatal("the page paged in no row")
	}

	// Unmount is the permanent removal: FireUnmount runs the cancel the
	// generator registered on the page widget, and the context the page's
	// watch rides on is done from here on — which closes the subscription
	// this page opened. That is the whole claim: the watch's connection ends
	// with the page, instead of surviving it forever.
	core.FireUnmount(page)
	select {
	case <-sub.Closed():
	case <-time.After(2 * time.Second):
		t.Fatal("the page's subscription survived unmount: its watch context is not the one the generator cancels")
	}

	// And the page's watch does not come back: a watch on a live context
	// reconnects (that is what the reconnect loop is for), so another
	// connection from this page after the unmount would mean the cancel
	// never ran. Every connection after the unmount is counted from the
	// moment of the unmount, so the one above — opened while the page was
	// mounted — is not what this reads.
	before := srv.accepted()
	drained := srv.drainDialed()
	select {
	case extra := <-srv.dialed:
		t.Errorf("the page opened another subscription after unmount (%s): the watch is still running", extra)
	case <-time.After(500 * time.Millisecond):
	}
	_ = drained
	if after := srv.accepted(); after > before {
		t.Errorf("the page opened %d more subscriptions after unmount: the watch is still running", after-before)
	}
}

// firstBindingRow waits for the tree to page the fake server's row in and
// returns it: the page's own list request rides on the source the binding
// installed, so a row here means the binding really is wired.
func firstBindingRow(t *testing.T, tree *inputs.Tree) *inputs.TreeNode {
	t.Helper()
	var found *inputs.TreeNode
	testwait.UntilDo(t, 3*time.Second, "the page to page the server's row in", tree.Update, func() bool {
		for _, n := range tree.VisibleNodes() {
			if n.Record != nil {
				found = n
				return true
			}
		}
		return false
	})
	return found
}

// bindingSub is one subscription connection this page's watch opened, and
// the channel that reports the moment it closed — the observable state of
// the watch context the generated bindData declared.
type bindingSub struct {
	query  string
	closed chan struct{}
}

// bindingUnmountServer is the fake GraphQL server a generated page talks to:
// one row for the list query, and the WebSocket side of the graphql-transport-ws
// protocol the source's Watch dials (the source derives its subscription URL
// from this one). Every subscription it accepts is recorded, so the test can
// tell the page's own watch from traffic of some other page.
type bindingUnmountServer struct {
	URL string

	mu     sync.Mutex
	conns  []*bindingSub
	taken  int
	dialed chan string
}

// drainDialed empties the dial log, so what the test reads next is a
// connection opened after the unmount and nothing opened before it.
func (s *bindingUnmountServer) drainDialed() int {
	n := 0
	for {
		select {
		case <-s.dialed:
			n++
		default:
			return n
		}
	}
}

// accepted reports how many subscription connections the server has taken,
// the count that tells a watch that ended from one that reconnected.
func (s *bindingUnmountServer) accepted() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.taken
}

// awaitSubscription waits for a subscription connection and reports it.
func (b *bindingSub) Closed() <-chan struct{} { return b.closed }

func (s *bindingUnmountServer) awaitSubscription(d time.Duration) (*bindingSub, bool) {
	deadline := time.After(d)
	for {
		s.mu.Lock()
		n := len(s.conns)
		var last *bindingSub
		if n > 0 {
			last = s.conns[n-1]
		}
		s.mu.Unlock()
		if n > 0 {
			return last, true
		}
		select {
		case <-deadline:
			return nil, false
		case <-time.After(2 * time.Millisecond):
		}
	}
}

func newBindingUnmountServer(t *testing.T) *bindingUnmountServer {
	t.Helper()
	srv := &bindingUnmountServer{dialed: make(chan string, 8)}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isWebSocketUpgrade(r) {
			srv.serveSubscription(w, r)
			return
		}
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"groups":[{"id":"g-1","name":"core","path":"core","handle":"core"}]}}`))
	}))
	t.Cleanup(ts.Close)
	// The server closes with the test, so a connection this page's watch left
	// open cannot hang the run.
	srv.URL = ts.URL
	return srv
}

// isWebSocketUpgrade reports whether the request is the graphql-transport-ws
// upgrade the source's Watch performs against its subscription URL.
func isWebSocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket") &&
		strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade")
}

// serveSubscription answers the upgrade handshake and then plays the server
// side of the subscription: ack the connection_init, accept the subscribe,
// and hold the connection open until the client ends it. The client ending it
// is the observation — the watch's context is what ends it.
func (s *bindingUnmountServer) serveSubscription(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(w, "no websocket key", http.StatusBadRequest)
		return
	}
	sum := sha1.Sum([]byte(key + wsMagic))
	h := w.Header()
	h.Set("Upgrade", "websocket")
	h.Set("Connection", "Upgrade")
	h.Set("Sec-WebSocket-Accept", base64.StdEncoding.EncodeToString(sum[:]))
	w.WriteHeader(http.StatusSwitchingProtocols)

	hj, ok := w.(http.Hijacker)
	if !ok {
		return
	}
	conn, _, err := hj.Hijack()
	if err != nil {
		return
	}
	go s.playSubscription(conn, r)
}

// playSubscription speaks the protocol over the hijacked connection and
// records the connection this page's watch opened.
func (s *bindingUnmountServer) playSubscription(conn net.Conn, r *http.Request) {
	defer conn.Close()
	br := bufio.NewReader(conn)
	send := func(payload string) {
		_ = writeBindingFrame(conn, wsOpText, []byte(payload))
	}
	recv := func() (string, bool) {
		_, op, payload, err := readBindingFrame(br)
		if err != nil || op == wsOpClose {
			return "", false
		}
		return string(payload), true
	}

	init, ok := recv()
	if !ok || !strings.Contains(init, "connection_init") {
		return
	}
	send(`{"type":"connection_ack"}`)
	sub, ok := recv()
	if !ok || !strings.Contains(sub, "subscribe") {
		return
	}

	var msg struct {
		Type    string `json:"type"`
		ID      string `json:"id"`
		Payload struct {
			Query string `json:"query"`
		} `json:"payload"`
	}
	_ = json.Unmarshal([]byte(sub), &msg)

	rec := &bindingSub{query: msg.Payload.Query, closed: make(chan struct{})}
	var once sync.Once
	closeOnce := func() { once.Do(func() { close(rec.closed) }) }
	s.mu.Lock()
	s.conns = append(s.conns, rec)
	s.taken++
	s.mu.Unlock()
	select {
	case s.dialed <- rec.query:
	default:
	}

	// Answer the client's keepalive pings so the link stays healthy, and end
	// the moment the connection ends — which is what the watch's context
	// cancelling does.
	for {
		_, op, payload, err := readBindingFrame(br)
		if err != nil {
			closeOnce()
			return
		}
		if op == wsOpClose {
			closeOnce()
			return
		}
		var m struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(payload, &m); err == nil && m.Type == "ping" {
			send(`{"type":"pong"}`)
		}
	}
}

// writeBindingFrame writes one unmasked server frame of the RFC 6455 kind the
// client reads (a server never masks).
func writeBindingFrame(w net.Conn, opcode byte, payload []byte) error {
	header := []byte{0x80 | opcode}
	n := len(payload)
	switch {
	case n <= 125:
		header = append(header, byte(n))
	case n <= 0xFFFF:
		header = append(header, 126, byte(n>>8), byte(n))
	default:
		header = append(header, 127, 0, 0, 0, 0, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
	}
	if _, err := w.Write(header); err != nil {
		return err
	}
	if n > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

// readBindingFrame reads one RFC 6455 frame from the client, unmasking it.
func readBindingFrame(r *bufio.Reader) (byte, byte, []byte, error) {
	b0, err := r.ReadByte()
	if err != nil {
		return 0, 0, nil, err
	}
	b1, err := r.ReadByte()
	if err != nil {
		return 0, 0, nil, err
	}
	opcode := b0 & 0x0F
	length := int64(b1 & 0x7F)
	switch length {
	case 126:
		var ext [2]byte
		if _, err = readFull(r, ext[:]); err != nil {
			return 0, 0, nil, err
		}
		length = int64(ext[0])<<8 | int64(ext[1])
	case 127:
		var ext [8]byte
		if _, err = readFull(r, ext[:]); err != nil {
			return 0, 0, nil, err
		}
		length = 0
		for _, b := range ext {
			length = length<<8 | int64(b)
		}
	}
	if length < 0 {
		return 0, 0, nil, fmt.Errorf("binding test: websocket frame too large (%d bytes)", length)
	}
	var mask [4]byte
	if b1&0x80 != 0 {
		if _, err = readFull(r, mask[:]); err != nil {
			return 0, 0, nil, err
		}
	}
	payload := make([]byte, length)
	if _, err = readFull(r, payload); err != nil {
		return 0, 0, nil, err
	}
	for i := range payload {
		payload[i] ^= mask[i%4]
	}
	return 0x80, opcode, payload, nil
}

// readFull reads exactly len(buf) bytes, the length the frame header
// promised.
func readFull(r *bufio.Reader, buf []byte) (int, error) { return io.ReadFull(r, buf) }
