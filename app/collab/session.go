package collab

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"sync"
	"time"

	"example.com/garnish/app/viewer"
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
	// joinWait is how long a newcomer waits for the tree of somebody who is
	// there before it takes part with its own.
	joinWait = 3 * time.Second
	// peerTimeout retires presence peers unseen this long (same window
	// mcipresence uses for plugin-heartbeat freshness).
	peerTimeout = 90 * time.Second
	// connectStale stands down a disconnected session this long
	// since the subscription dropped without a reconnect (standDownDue, watched
	// by the session watchdog).
	connectStale = 120 * time.Second
)

// opKey identifies an op for echo/duplicate suppression: (LTS, Author)
// is unique per author by the HLC clock rule.
type opKey struct {
	author string
	stamp  uint64
}

var (
	// errNoExecutor means no viewer query is possible (tests pass PeerID
	// instead); viewer.ErrNoViewer means the key shows no signed-in
	// viewer to sync as.
	errNoExecutor = errors.New("collab: no executor for identity resolution")
)

// Config builds a Session. DocID names the document (the file path in the
// document page) and, unless Channel says otherwise, keys the channel
// (`doc.`+DocID); Editor and Log are the bound pair (Log mutates
// Editor.Doc); Relay nil means local-only (merge log still tracks, no
// transport). PeerID skips server identity resolution (tests, or a host
// that already resolved it); Exec serves the users query when PeerID is
// empty. Flavor + ResolveEmbed rebuild inbound node subtrees (nil flavor
// falls back to generic shells; nil resolver keeps placeholder embeds).
type Config struct {
	DocID string
	// Channel is the relay channel, without what ChannelName adds; "" means
	// `doc.`+DocID. A host whose paths
	// name more than one document (a draft and the published page) gives each
	// its own channel, and a ReadSaved that reads the same one back.
	Channel      string
	Editor       *editors.Editor
	Log          *editors.MergeOpLog
	Relay        Relay
	Exec         Executor
	PeerID       string
	Flavor       editors.Flavor
	ResolveEmbed func(kind string, attrs map[string]any) editors.EmbedRenderer
	// ReadSaved reads the document's saved bytes; done may run on any
	// goroutine. A hello or epoch announcement is adopted only when its hash
	// matches these bytes. Nil refuses every remote epoch.
	ReadSaved func(done func([]byte, error))
	// OnAdopted hears, on the UI goroutine, that a peer's save was adopted: the
	// bytes ReadSaved read are the ones the peer announced, and this document
	// holds everything in them. May be nil.
	OnAdopted func(saved []byte)
	// SavedBytes is the file that a save of text writes, for a host whose files
	// hold more than the editor's text (a final newline). Every hash is of these
	// bytes. Nil means the text itself.
	SavedBytes func(text string) []byte
	// AllowUnstampedPeers accepts relay deliveries with no server-stamped
	// actor. Off by default: production relays always stamp, so only tests
	// and the development relay may enable it.
	AllowUnstampedPeers bool
	// OnRefused hears, on the UI goroutine, that the server does not allow the
	// channel. The editor is edited alone from then on. May be nil.
	OnRefused func()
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
	live    bool // the server has accepted the subscription
	refused bool // it does not allow the channel, which is final
	peerID  string
	seen    map[opKey]struct{}
	peers   map[string]time.Time
	sendQ   chan outgoing
	// unsent are ops made here that never reached the relay: made while there was
	// no connection, or lost with one.
	unsent map[opKey]struct{}
	// connected/lastDrop drive the watchdog: a transport that
	// stays dark (dead server) stands down to local-only instead
	// of publishing into the void. A subscribed session never stands down;
	// the window runs from the last reported drop.
	connected bool
	lastDrop  time.Time

	closed            bool
	epochHash         string
	epochReadInFlight bool
	pendingEpoch      inbound
	pendingEpochSet   bool
	refusedEpoch      map[epochRef]struct{}

	unstampedLogged sync.Once

	// joining is true from the opening until this peer has another's tree, has
	// edited, or has waited joinWait: its tree is the file's then, and may be
	// replaced. joinedAt is the version vector that came with the tree. Under
	// mu.
	joining  bool
	joinedAt map[string]uint64
}

// outgoing is one message on its way; op names the op in it, for one that is.
type outgoing struct {
	payload map[string]any
	op      *opKey
}

// epochRef identifies one refused epoch announcement for log-once tracking.
type epochRef struct {
	epoch  uint64
	sender string
}

// ChannelName is the relay channel that people who co-edit on base meet on: base,
// and the version of glimmer's edits behind it (editors.ErrOtherVersion). Two builds
// that name the parts of a document differently must not hear each other: each would
// miss edits of the other and then save over them. A grant names what a channel
// starts with (`doc.wiki.*`), so it holds for every version.
func ChannelName(base string) string { return base + "#e3" }

// New binds (but does not start) a Session. Start hooks the log and, when
// a Relay is configured, resolves identity and opens the transport.
func New(cfg Config) *Session {
	channel := cfg.Channel
	if channel == "" {
		channel = "doc." + cfg.DocID
	}
	return &Session{
		cfg:          cfg,
		channel:      ChannelName(channel),
		ed:           cfg.Editor,
		log:          cfg.Log,
		seen:         map[opKey]struct{}{},
		unsent:       map[opKey]struct{}{},
		peers:        map[string]time.Time{},
		refusedEpoch: map[epochRef]struct{}{},
		sendQ:        make(chan outgoing, sendQueueDepth),
		joining:      true,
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

// Live reports whether the server has accepted the subscription and the
// connection is up. A local-only session still tracks its merge log exactly.
func (s *Session) Live() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.live
}

// Refused reports whether the server does not allow the channel. That is final
// for the session: it asks and publishes no more.
func (s *Session) Refused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refused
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
// configured, resolves the peer ID and opens sender + subscriber loops. The
// session is live once the server has accepted the subscription.
// Resolution failure degrades to local-only (exact local editing, no
// sync) rather than half-connected publishing the relay can't vouch.
func (s *Session) Start(ctx context.Context) {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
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
	s.mu.Unlock()
	// Author under the vouched ID from here on, so receivers' author
	// checks pass. Pre-resolution local ops keep their earlier author;
	// the backlog publish below carries them regardless.
	s.ed.Author = peerID
	// Backlog: ops authored between open and resolution missed the
	// fan-out window (OnRemote hooked after). They go out once live.
	for _, op := range s.log.History() {
		s.joining = false // it was edited before the session began
		s.unsent[keyOf(op)] = struct{}{}
	}
	go s.sendLoop()
	go func() {
		if err := s.cfg.Relay.Watch(s.ctx, s.channel, s.onEvent, s.onConnect, s.onDisconnect); errors.Is(err, ErrRefused) {
			s.refuse(err)
		}
	}()
	go s.watchdog()
}

func keyOf(op editors.Op) opKey { return opKey{author: op.Author(), stamp: op.LTS()} }

// refuse ends co-editing for good: nothing more is asked or published, and the
// editor goes on alone. It runs on any goroutine.
func (s *Session) refuse(err error) {
	s.mu.Lock()
	first := !s.refused && !s.closed
	s.refused, s.live, s.joining = true, false, false
	s.peers = map[string]time.Time{}
	s.unsent = map[opKey]struct{}{}
	s.cancel()
	s.mu.Unlock()
	if !first {
		return
	}
	log.Printf("collab: %s: editing alone: %v", s.channel, err)
	if s.cfg.OnRefused != nil {
		s.ed.PostRemote(s.cfg.OnRefused)
	}
}

// Close stops the transport loops; the log fan-out hook becomes a no-op.
// Idempotent.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.cancel != nil {
		s.cancel()
	}
}

// OnSaved compacts into a new epoch and announces it, on the UI thread
// (hosts call it from any thread — typically the save-write callback), with
// the hash of the bytes that were saved. Peers adopt the epoch only when the
// saved file proves the hash, and drop pre-save causality state.
func (s *Session) OnSaved(saved []byte) {
	hash := savedHash(saved)
	s.ed.PostRemote(func() {
		epoch := s.log.BeginNewEpoch()
		s.mu.Lock()
		s.seen = map[opKey]struct{}{}
		s.unsent = map[opKey]struct{}{} // they are in the saved text
		s.joinedAt = nil
		s.epochHash = hash
		s.joining = false
		live := s.live
		s.mu.Unlock()
		if live {
			s.enqueue(encodeEpoch(epoch, hash))
		}
	})
}

// baselineHash is the savedHash of the file this editor's text was last saved
// in or read from.
func (s *Session) baselineHash() string {
	text := s.ed.SavedSource()
	if s.cfg.SavedBytes != nil {
		return savedHash(s.cfg.SavedBytes(text))
	}
	return savedHash([]byte(text))
}

// savedHash is the hex-coded SHA-256 of the saved bytes, the proof carried in
// hello and epoch messages.
func savedHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// onLocalOp fans one authoring-replica op toward the relay. Runs on the
// UI thread inside the log's Apply; it only marks and enqueues — the
// sender loop owns the network.
func (s *Session) onLocalOp(op editors.Op) {
	s.mu.Lock()
	live := s.live
	closed := s.ctx == nil || s.ctx.Err() != nil
	s.mu.Unlock()
	if closed {
		return
	}
	s.markSeen(op)
	if !live {
		// It goes out when the connection is there. Until then this peer has a
		// tree of its own, which nobody's may replace.
		s.mu.Lock()
		s.unsent[keyOf(op)], s.joining = struct{}{}, false
		s.mu.Unlock()
		return
	}
	s.enqueueOp(op)
	s.stopJoining()
}

// stopJoining makes this peer take part with the tree it has, and asks the
// others for what it has missed.
func (s *Session) stopJoining() {
	s.mu.Lock()
	was := s.joining && !s.closed
	s.joining = false
	s.mu.Unlock()
	if was {
		s.sendHello()
	}
}

// enqueueOp queues an op for the relay.
func (s *Session) enqueueOp(op editors.Op) {
	if payload := opEnvelopeOf(op); payload != nil {
		key := keyOf(op)
		s.queue(outgoing{payload, &key})
	}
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

// enqueue queues a payload for the sender loop.
func (s *Session) enqueue(payload map[string]any) { s.queue(outgoing{payload: payload}) }

// queue blocks while the queue is full: backpressure, never silent loss for
// peers.
func (s *Session) queue(m outgoing) {
	select {
	case s.sendQ <- m:
	case <-s.ctx.Done():
	}
}

// sendLoop publishes queued payloads until the session closes. Publish
// failures log and drop (fire-and-forget relay contract); an op among them goes
// out again after the next connect. A refusal ends the session's co-editing.
func (s *Session) sendLoop() {
	for {
		select {
		case <-s.ctx.Done():
			return
		case msg := <-s.sendQ:
			ctx, cancel := context.WithTimeout(s.ctx, publishTimeout)
			err := s.cfg.Relay.Publish(ctx, s.channel, msg.payload)
			cancel()
			if errors.Is(err, ErrRefused) {
				s.refuse(err)
				return
			}
			if err != nil {
				if msg.op != nil {
					s.mu.Lock()
					s.unsent[*msg.op] = struct{}{}
					s.mu.Unlock()
				}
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
	first := !s.live && s.lastDrop.IsZero()
	s.connected = true
	s.live = true
	joining := s.joining
	s.mu.Unlock()
	if joining && first {
		time.AfterFunc(joinWait, func() { s.ed.PostRemote(s.stopJoining) })
	}
	s.ed.PostRemote(func() {
		s.sendUnsent()
		s.sendHello()
	})
}

// sendUnsent publishes the ops made here that no peer can have. Runs on the UI
// thread (reads log state).
func (s *Session) sendUnsent() {
	s.mu.Lock()
	waiting := s.unsent
	s.unsent = map[opKey]struct{}{}
	s.mu.Unlock()
	if len(waiting) == 0 {
		return
	}
	for _, op := range s.log.History() {
		if _, ok := waiting[keyOf(op)]; ok {
			s.markSeen(op)
			s.enqueueOp(op)
		}
	}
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
// long enough to stand down to local-only: dropped past the window, when no
// reconnect repaired it in time. A connected session never stands
// down, no matter how long the subscription has been up, and one the server has
// not accepted yet is not live.
// Pure function of its inputs for testability; the watchdog calls it
// under the mutex.
func standDownDue(live, connected bool, lastDrop, now time.Time) bool {
	return live && !connected && now.Sub(lastDrop) > connectStale
}

// standDownCheck evaluates the watchdog once at now: a due session goes
// local-only. Extracted so tests can drive it without the 10 s ticker.
func (s *Session) standDownCheck(now time.Time) {
	s.mu.Lock()
	due := standDownDue(s.live, s.connected, s.lastDrop, now)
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
	case kindTree:
		s.handleTree(in)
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
	dup = dup || op.LTS() <= s.joinedAt[op.Author()] // it is in the tree already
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
	if in.join {
		s.welcome(in.peer)
		return
	}
	if in.epoch != s.log.Epoch() {
		if in.epoch > s.log.Epoch() {
			s.considerEpoch(in)
		} else {
			// We are ahead: advertise our epoch (and its saved-file hash)
			// so the lagging peer can verify it and catch up.
			s.sendHello()
		}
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
		s.enqueueOp(op)
		resent = true
	}
	if resent {
		s.sendHello()
	}
}

// welcome gives a newcomer this peer's tree. Of two newcomers the one with the
// lower id does, so that one tree is taken and not two exchanged.
func (s *Session) welcome(newcomer string) {
	s.mu.Lock()
	me, joining := s.peerID, s.joining
	s.mu.Unlock()
	if newcomer == me || joining && newcomer < me {
		return
	}
	tree, err := s.ed.DocSnapshot()
	if err != nil {
		log.Printf("collab: %s: snapshot: %v", s.channel, err)
		return
	}
	s.enqueue(encodeTree(newcomer, s.baselineHash(), tree))
}

// handleTree takes the tree of somebody who was there first, if this peer still
// waits for one and both opened the same saved text.
func (s *Session) handleTree(in inbound) {
	s.mu.Lock()
	mine := s.joining && in.to == s.peerID
	s.mu.Unlock()
	if !mine || !s.acceptActor(in) {
		return
	}
	if in.hash != s.baselineHash() {
		s.stopJoining()
		return
	}
	if err := s.ed.AdoptSnapshot([]byte(in.tree), s.cfg.ResolveEmbed); err != nil {
		log.Printf("collab: %s: the tree of %q was not taken: %v", s.channel, in.actor, err)
		s.stopJoining()
		return
	}
	s.mu.Lock()
	s.joining = false
	s.joinedAt = s.log.VersionVector()
	if s.log.Epoch() > 0 {
		s.epochHash = in.hash
	}
	s.mu.Unlock()
	s.notePeer(in.actor)
	s.sendHello()
}

// handleEpoch adopts a save announcement newer than ours once the saved
// file proves its hash. Unstamped messages drop before any read.
func (s *Session) handleEpoch(in inbound) {
	if !s.acceptActor(in) {
		return
	}
	s.considerEpoch(in)
}

// considerEpoch starts the saved-file proof for a message that names an
// epoch newer than ours (or queues it behind the one read already running).
// A refusal leaves the merge log's epoch and history untouched.
func (s *Session) considerEpoch(in inbound) {
	if !s.acceptActor(in) {
		return
	}
	if in.epoch <= s.log.Epoch() {
		return
	}
	if s.cfg.ReadSaved == nil {
		s.refuseEpoch(in, "no saved-file reader")
		return
	}
	if in.hash == "" {
		s.refuseEpoch(in, "no saved-file hash")
		return
	}
	s.mu.Lock()
	if s.epochReadInFlight {
		if !s.pendingEpochSet || in.epoch > s.pendingEpoch.epoch {
			s.pendingEpoch = in
			s.pendingEpochSet = true
		}
		s.mu.Unlock()
		return
	}
	s.epochReadInFlight = true
	s.mu.Unlock()
	s.beginEpochRead(in)
}

// beginEpochRead reads the saved file for in; completion returns to the UI
// thread where finishEpochRead compares the hash and adopts.
func (s *Session) beginEpochRead(in inbound) {
	s.cfg.ReadSaved(func(data []byte, err error) {
		s.ed.PostRemote(func() { s.finishEpochRead(in, data, err) })
	})
}

// finishEpochRead checks a completed read: epochs are compared again because
// a local save may have moved ours while the read was in flight, the session
// may have closed, and the saved bytes must hash to the announced hash.
// Then the highest epoch heard meanwhile is checked.
func (s *Session) finishEpochRead(in inbound, data []byte, err error) {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return
	}
	if in.epoch > s.log.Epoch() {
		switch {
		case err != nil:
			s.refuseEpoch(in, "read saved file: "+err.Error())
		case savedHash(data) != in.hash:
			s.refuseEpoch(in, "saved-file hash mismatch")
		default:
			if s.log.AdoptEpoch(in.epoch) {
				s.mu.Lock()
				s.seen = map[opKey]struct{}{}
				s.joinedAt = nil
				s.epochHash = in.hash
				s.mu.Unlock()
				if s.cfg.OnAdopted != nil {
					s.cfg.OnAdopted(data)
				}
				s.sendHello()
			}
		}
	}
	s.mu.Lock()
	s.epochReadInFlight = false
	next := s.pendingEpoch
	hasNext := s.pendingEpochSet
	s.pendingEpoch = inbound{}
	s.pendingEpochSet = false
	s.mu.Unlock()
	if hasNext && next.epoch > s.log.Epoch() {
		s.considerEpoch(next)
	}
}

// refuseEpoch logs a refused epoch once per epoch number and sender.
func (s *Session) refuseEpoch(in inbound, reason string) {
	key := epochRef{epoch: in.epoch, sender: in.actor}
	s.mu.Lock()
	if _, ok := s.refusedEpoch[key]; ok {
		s.mu.Unlock()
		return
	}
	s.refusedEpoch[key] = struct{}{}
	s.mu.Unlock()
	log.Printf("collab: %s: refuse epoch %d from %q: %s", s.channel, in.epoch, in.actor, reason)
}

// sendHello advertises liveness plus (epoch, vector). Runs on the UI
// thread (reads log state).
func (s *Session) sendHello() {
	s.mu.Lock()
	live := s.live
	hash := s.epochHash
	joining, me := s.joining, s.peerID
	s.mu.Unlock()
	if !live {
		return
	}
	if joining {
		s.enqueue(encodeJoin(me, s.log.Epoch(), hash, s.log.VersionVector()))
		return
	}
	s.enqueue(encodeHello(s.log.Epoch(), hash, s.log.VersionVector()))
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

// resolvePeer returns the server user id ops publish under: the signed-in
// viewer's id (app/viewer's one `{ viewer { id } }` lookup — every client
// publishes under its own author, never one shared id). Bounded: an
// unreachable server degrades the session to local-only.
func (s *Session) resolvePeer() (string, error) {
	if s.cfg.Exec == nil {
		return "", errNoExecutor
	}
	ctx, cancel := context.WithTimeout(s.ctx, resolveTimeout)
	defer cancel()
	return viewer.ID(ctx, s.cfg.Exec)
}
