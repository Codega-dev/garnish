package collab

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/ricochet2200/glimmer/editors"
)

const (
	// sendQueueDepth bounds in-flight publishes. The sender drains over
	// HTTP; 256 keystroke-scale ops is headroom, and a full queue blocks
	// the authoring Apply (backpressure) rather than dropping a peer's
	// convergence data. Drops happen only on session teardown.
	sendQueueDepth = 256
	// resolveTimeout bounds peer-ID resolution at Start: a configured but
	// unreachable server must degrade to local-only, not hang the open.
	resolveTimeout = 4 * time.Second
	// publishTimeout bounds one relay publish; the shared client default
	// is 30s, far too long to hold head-of-line behind a wedged server.
	publishTimeout = 15 * time.Second
	// peerTimeout retires presence peers unseen this long (same window
	// mcipresence uses for plugin-heartbeat freshness).
	peerTimeout = 90 * time.Second
	// connectGrace stands a never-connected session down this long after
	// Start; connectStale stands down a disconnected session this long
	// since the subscription dropped without a reconnect. Both feed
	// standDownDue, watched by the session watchdog.
	connectGrace = 30 * time.Second
	connectStale = 120 * time.Second
)

// opKey identifies an op for echo/duplicate suppression: (LTS, Author)
// is unique per author by the HLC clock rule.
type opKey struct {
	author string
	stamp  uint64
}

var (
	// errNoExecutor means no users query is possible (tests pass PeerID
	// instead); errNoHuman means the server shows no HUMAN user to sync as.
	errNoExecutor = errors.New("collab: no executor for identity resolution")
	errNoHuman    = errors.New("collab: no HUMAN user on the server to sync as")
)

// Config builds a Session. DocID keys the channel (`doc.`+DocID — the
// file path in Files); Editor and Log are the bound pair (Log mutates
// Editor.Doc); Relay nil means local-only (merge log still tracks, no
// transport). PeerID skips server identity resolution (tests, or a host
// that already resolved it); Exec serves the users query when PeerID is
// empty. Flavor + ResolveEmbed rebuild inbound node subtrees (nil flavor
// falls back to generic shells; nil resolver keeps placeholder embeds).
type Config struct {
	DocID        string
	Editor       *editors.Editor
	Log          *editors.MergeOpLog
	Relay        Relay
	Exec         Executor
	PeerID       string
	Flavor       editors.Flavor
	ResolveEmbed func(kind string, attrs map[string]any) editors.EmbedRenderer
	// AllowUnstampedPeers accepts relay deliveries with no server-stamped
	// actor. Off by default: production relays always stamp, so only tests
	// and the development relay may enable it.
	AllowUnstampedPeers bool
}

// Session syncs one open document over a Relay. All log/editor mutation
// runs on the UI thread (pump callbacks only decode and PostRemote);
// Start is synchronous, Close idempotent.
//
// **invariant:** every op published was observed through the log's OnRemote
// fan-out exactly once; every received op is opened (epoch, author,
// duplicate) before Receive; seen resets on every epoch change.
type Session struct {
	cfg     Config
	channel string
	ed      *editors.Editor
	log     *editors.MergeOpLog

	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	started bool
	live    bool
	peerID  string
	seen    map[opKey]struct{}
	peers   map[string]time.Time
	sendQ   chan map[string]any
	// startedAt/connected/lastDrop drive the watchdog: a transport that
	// stays dark (dead server) stands down to local-only instead
	// of publishing into the void. A subscribed session never stands down;
	// the window runs from the last reported drop.
	startedAt time.Time
	connected bool
	lastDrop  time.Time

	unstampedLogged sync.Once
}

// New binds (but does not start) a Session. Start hooks the log and, when
// a Relay is configured, resolves identity and opens the transport.
func New(cfg Config) *Session {
	return &Session{
		cfg:     cfg,
		channel: "doc." + cfg.DocID,
		ed:      cfg.Editor,
		log:     cfg.Log,
		seen:    map[opKey]struct{}{},
		peers:   map[string]time.Time{},
		sendQ:   make(chan map[string]any, sendQueueDepth),
	}
}

// DocID reports the bound document id. Channel reports the relay channel.
func (s *Session) DocID() string   { return s.cfg.DocID }
func (s *Session) Channel() string { return s.channel }

// Log exposes the bound merge log (epoch inspection, tests).
func (s *Session) Log() *editors.MergeOpLog { return s.log }

// PeerID reports the vouched author id, or "" when unresolved or
// local-only. Hosts promote comment authorship to it once live.
func (s *Session) PeerID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.peerID
}

// Live reports whether the transport is up (identity resolved, loops
// running). A local-only session still tracks its merge log exactly.
func (s *Session) Live() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.live
}

// Peers lists authors with recent presence, for future UI.
func (s *Session) Peers() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.peers))
	for p := range s.peers {
		out = append(out, p)
	}
	return out
}

// Start hooks the log's broadcast fan-out and, when a Relay is
// configured, resolves the peer ID and opens sender + subscriber loops.
// Resolution failure degrades to local-only (exact local editing, no
// sync) rather than half-connected publishing the relay can't vouch.
func (s *Session) Start(ctx context.Context) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.startedAt = time.Now()
	s.mu.Unlock()
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.log.OnRemote(func(op editors.Op) { s.onLocalOp(op) })
	if s.cfg.Relay == nil {
		return
	}
	peerID := s.cfg.PeerID
	if peerID == "" {
		id, err := s.resolvePeer()
		if err != nil {
			log.Printf("collab: %s: identity unresolved (%v) — local-only", s.channel, err)
			return
		}
		peerID = id
	}
	s.mu.Lock()
	s.peerID = peerID
	s.live = true
	s.mu.Unlock()
	// Author under the vouched ID from here on, so receivers' author
	// checks pass. Pre-resolution local ops keep their earlier author;
	// the backlog publish below carries them regardless.
	s.ed.Author = peerID
	// Backlog: ops authored between open and resolution missed the
	// fan-out window (OnRemote hooked after); history replays them.
	for _, op := range s.log.History() {
		s.markSeen(op)
		s.enqueueMust(opEnvelopeOf(op))
	}
	go s.sendLoop()
	go s.cfg.Relay.Watch(s.ctx, s.channel, s.onEvent, s.onConnect, s.onDisconnect)
	go s.watchdog()
}

// Close stops the transport loops; the log fan-out hook becomes a no-op.
// Idempotent.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

// OnSaved compacts into a new epoch and announces it, on the UI thread
// (hosts call it from any thread — typically the save-write callback).
// Peers adopt the epoch and drop pre-save causality state.
func (s *Session) OnSaved() {
	s.ed.PostRemote(func() {
		epoch := s.log.BeginNewEpoch()
		s.mu.Lock()
		s.seen = map[opKey]struct{}{}
		live := s.live
		s.mu.Unlock()
		if live {
			s.enqueue(encodeEpoch(epoch))
		}
	})
}

// onLocalOp fans one authoring-replica op toward the relay. Runs on the
// UI thread inside the log's Apply; it only marks and enqueues — the
// sender loop owns the network.
func (s *Session) onLocalOp(op editors.Op) {
	s.mu.Lock()
	live := s.live
	closed := s.ctx == nil || s.ctx.Err() != nil
	s.mu.Unlock()
	if !live || closed {
		return
	}
	data, err := editors.MarshalOp(op)
	if err != nil {
		log.Printf("collab: %s: marshal local op: %v", s.channel, err)
		return
	}
	s.markSeen(op)
	s.enqueue(encodeOp(data))
}

// opEnvelopeOf marshals for backlog replay; failures drop that op from
// the replay (it stays in local history — only peers miss it, and hello
// catch-up replays it on demand... which re-marshals, so a persistently
// unmarshalable op simply never travels).
func opEnvelopeOf(op editors.Op) map[string]any {
	data, err := editors.MarshalOp(op)
	if err != nil {
		log.Printf("collab: marshal backlog op: %v", err)
		return nil
	}
	return encodeOp(data)
}

// markSeen records an op as published-or-received for echo suppression.
func (s *Session) markSeen(op editors.Op) {
	s.mu.Lock()
	s.seen[opKey{author: op.Author(), stamp: op.LTS()}] = struct{}{}
	s.mu.Unlock()
}

// enqueueMust queues a payload, dropping nils (failed marshals) and
// blocking on a full queue (backpressure, never silent loss for peers).
func (s *Session) enqueueMust(payload map[string]any) {
	if payload == nil {
		return
	}
	s.enqueue(payload)
}

// enqueue queues a payload for the sender loop.
func (s *Session) enqueue(payload map[string]any) {
	select {
	case s.sendQ <- payload:
	case <-s.ctx.Done():
	}
}

// sendLoop publishes queued payloads until the session closes. Publish
// failures log and drop (fire-and-forget relay contract); gaps heal via
// hello catch-up, which replays from log history.
func (s *Session) sendLoop() {
	for {
		select {
		case <-s.ctx.Done():
			return
		case msg := <-s.sendQ:
			ctx, cancel := context.WithTimeout(s.ctx, publishTimeout)
			err := s.cfg.Relay.Publish(ctx, s.channel, msg)
			cancel()
			if err != nil {
				log.Printf("collab: %s: publish: %v", s.channel, err)
			}
		}
	}
}

// onConnect fires after every (re)subscribe, on the pump goroutine: only
// enqueue — the hello needs log state owned by the UI thread. It also
// marks the transport alive (and recovers a stood-down session: the
// standing Watch keeps retrying underneath, so no reopen is needed).
func (s *Session) onConnect() {
	s.mu.Lock()
	s.connected = true
	s.live = true
	s.mu.Unlock()
	s.ed.PostRemote(func() { s.sendHello() })
}

// onDisconnect fires after each connection that fired onConnect ends, on
// the pump goroutine. It stamps the drop time; the grace window decides
// when the session stands down.
func (s *Session) onDisconnect() {
	s.mu.Lock()
	s.connected = false
	s.lastDrop = time.Now()
	s.mu.Unlock()
}

// standDownDue reports whether a live session's transport has stayed dark
// long enough to stand down to local-only: never connected past the grace
// window (unreachable server), or dropped past it (the subscription ended
// and no reconnect repaired it in time). A connected session never stands
// down, no matter how long the subscription has been up.
// Pure function of its inputs for testability; the watchdog calls it
// under the mutex.
func standDownDue(live, connected bool, startedAt, lastDrop, now time.Time) bool {
	if !live {
		return false
	}
	if connected {
		return false
	}
	if lastDrop.IsZero() {
		return now.Sub(startedAt) > connectGrace
	}
	return now.Sub(lastDrop) > connectStale
}

// standDownCheck evaluates the watchdog once at now: a due session goes
// local-only. Extracted so tests can drive it without the 10 s ticker.
func (s *Session) standDownCheck(now time.Time) {
	s.mu.Lock()
	due := standDownDue(s.live, s.connected, s.startedAt, s.lastDrop, now)
	if due {
		s.live = false
	}
	s.mu.Unlock()
	if due {
		log.Printf("collab: %s: transport dark — standing down to local-only", s.channel)
	}
}

// watchdog stands a dark transport down to local-only. Publishing stops
// (onLocalOp gates on live) while the standing Watch keeps retrying, so a
// recovered server flips live back on through onConnect.
func (s *Session) watchdog() {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-t.C:
			s.standDownCheck(now)
		}
	}
}

// onEvent decodes one delivery on the pump goroutine and hands it to the
// UI thread. Decode failures drop (a corrupt frame must not wedge the
// session, and the sender's next hello heals real gaps).
func (s *Session) onEvent(ev Event) {
	in, err := decodeInbound(ev.Payload, ev.Actor)
	if err != nil {
		log.Printf("collab: %s: drop malformed event: %v", s.channel, err)
		return
	}
	s.ed.PostRemote(func() { s.handle(in) })
}

// handle dispatches one inbound message. Runs on the UI thread.
func (s *Session) handle(in inbound) {
	switch in.kind {
	case kindOp:
		s.handleOp(in)
	case kindHello:
		s.handleHello(in)
	case kindEpoch:
		s.handleEpoch(in)
	case kindPresence:
		s.notePeer(in.peer)
	}
}

// acceptActor reports whether in carries a server-stamped actor or the
// session opts into unstamped deliveries. The first unstamped drop logs
// once per session, not once per message.
func (s *Session) acceptActor(in inbound) bool {
	if in.actor != "" || s.cfg.AllowUnstampedPeers {
		return true
	}
	s.unstampedLogged.Do(func() {
		log.Printf("collab: %s: drop unstamped message (AllowUnstampedPeers off)", s.channel)
	})
	return false
}

// handleOp opens, verifies, dedupes, and applies one remote op.
func (s *Session) handleOp(in inbound) {
	if !s.acceptActor(in) {
		return
	}
	op, err := editors.UnmarshalOp([]byte(in.op), s.cfg.Flavor, s.cfg.ResolveEmbed)
	if err != nil {
		log.Printf("collab: %s: drop undecodable op: %v", s.channel, err)
		return
	}
	// Author check first, before recording: a spoofed (author, stamp)
	// must not poison the seen set and block the real op.
	if in.actor != "" && op.Author() != in.actor {
		log.Printf("collab: %s: drop op with author %q != actor %q", s.channel, op.Author(), in.actor)
		return
	}
	key := opKey{author: op.Author(), stamp: op.LTS()}
	s.mu.Lock()
	_, dup := s.seen[key]
	if !dup {
		s.seen[key] = struct{}{}
	}
	s.mu.Unlock()
	if dup {
		return // echo of our own publish, or redelivery
	}
	s.notePeer(op.Author())
	// Epoch refusal is enforced by Receive (foreign epochs drop); the
	// belt check here keeps the log untouched diagnostics-clean.
	s.log.Receive(op)
}

// handleHello syncs with a peer: adopt newer epochs, resend what their
// vector misses, and answer when sync state changed (quiet otherwise, so
// hellos converge instead of ping-ponging).
func (s *Session) handleHello(in inbound) {
	if !s.acceptActor(in) {
		return
	}
	if in.actor != "" {
		s.notePeer(in.actor)
	}
	if in.epoch > s.log.Epoch() {
		s.log.AdoptEpoch(in.epoch)
		s.mu.Lock()
		s.seen = map[opKey]struct{}{}
		s.mu.Unlock()
		// Fresh (empty) vector: advertise it so peers resend what we
		// missed across the epoch jump.
		s.sendHello()
		return
	}
	// Same-epoch history is the resend pool (epoch changes wipe it).
	// Only locally-authored ops resend: a received op's stored coordinates
	// are already shifted past this log's history, but the v2 wire carries
	// no base vector, so a peer shifts it AGAIN past its own history —
	// overshooting into a dangling offset it buffers forever (the late
	// joiner hangs on hello catch-up). The author still holds the pristine
	// original and resends that, which shifts exactly once. A peer whose
	// author is offline therefore misses that author's ops until a
	// snapshot/epoch sync lands them — a gap the epoch path, not this
	// loop, must close.
	s.mu.Lock()
	mine := s.peerID
	s.mu.Unlock()
	var resent bool
	for _, op := range s.log.History() {
		if mine == "" || op.Author() != mine {
			continue
		}
		if in.vv != nil {
			if seen, ok := in.vv[op.Author()]; ok && op.LTS() <= seen {
				continue
			}
		}
		s.markSeen(op)
		s.enqueueMust(opEnvelopeOf(op))
		resent = true
	}
	if resent {
		s.sendHello()
	}
}

// handleEpoch adopts a save announcement newer than ours.
func (s *Session) handleEpoch(in inbound) {
	if in.epoch > s.log.Epoch() {
		s.log.AdoptEpoch(in.epoch)
		s.mu.Lock()
		s.seen = map[opKey]struct{}{}
		s.mu.Unlock()
		s.sendHello()
	}
}

// sendHello advertises liveness plus (epoch, vector). Runs on the UI
// thread (reads log state).
func (s *Session) sendHello() {
	s.mu.Lock()
	live := s.live
	s.mu.Unlock()
	if !live {
		return
	}
	s.enqueue(encodeHello(s.log.Epoch(), s.log.VersionVector()))
}

// notePeer records liveness, pruning stale peers.
func (s *Session) notePeer(author string) {
	if author == "" {
		return
	}
	now := time.Now()
	s.mu.Lock()
	s.peers[author] = now
	for p, last := range s.peers {
		if now.Sub(last) > peerTimeout {
			delete(s.peers, p)
		}
	}
	s.mu.Unlock()
}

// resolvePeer returns the server user id ops publish under: the first
// HUMAN user visible to the key (same rule intake uses for attribution).
// Bounded: an unreachable server degrades the session to local-only.
func (s *Session) resolvePeer() (string, error) {
	if s.cfg.Exec == nil {
		return "", errNoExecutor
	}
	ctx, cancel := context.WithTimeout(s.ctx, resolveTimeout)
	defer cancel()
	raw, err := s.cfg.Exec.Execute(ctx, `{ users { id kind } }`, nil)
	if err != nil {
		return "", err
	}
	var resp struct {
		Users []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		} `json:"users"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", err
	}
	for _, u := range resp.Users {
		if strings.EqualFold(u.Kind, "human") && u.ID != "" {
			return u.ID, nil
		}
	}
	return "", errNoHuman
}
