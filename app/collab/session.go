package collab

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/viewer"
	"github.com/ricochet2200/glimmer/editors"
)

const (
	// resolveTimeout bounds peer-ID resolution at Start: a configured but
	// unreachable server must degrade to local-only, not hang the open.
	resolveTimeout = 4 * time.Second
	// peerTimeout retires presence peers unseen this long (same window
	// mcipresence uses for plugin-heartbeat freshness).
	peerTimeout = 90 * time.Second
	// connectStale stands down a disconnected session this long
	// since the subscription dropped without a reconnect (standDownDue, watched
	// by the session watchdog).
	connectStale = 120 * time.Second
	// heartbeat is how often a session that is not alone says hello: whoever has
	// missed something is given it then.
	heartbeat = 30 * time.Second
)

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
	// Channel is what the relay channel is named after (see ChannelName); "" means
	// `doc.`+DocID. A host whose paths name more than one document (a draft and the
	// published page) gives each its own, and a ReadSaved that reads the same one
	// back.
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
	// OnRefused hears, on the UI goroutine, that this document is edited alone from
	// now on: the server does not allow the channel, or what was written here does
	// not go together with what the others have. May be nil.
	OnRefused func()
	// OnUndoRefused hears, on the UI goroutine, that Undo or Redo skipped a step:
	// taking it back would have lost what somebody else has written there since. The
	// person sees nothing happen and is to be told. May be nil.
	OnUndoRefused func()
}

// Session syncs one open document over a Relay. All log/editor mutation
// runs on the UI thread (pump callbacks only decode and PostRemote);
// Start is synchronous, Close idempotent.
//
// Nobody is in charge. Each session says what it has (a hello: when it connects, when
// what it has saved changes, and every now and then), and who has more than that sends
// it. The merge log puts ops in their place whatever order they come in and knows those
// it has, so sending one twice does no harm and losing one is made good by the next
// hello.
//
// **invariant:** the author of every op written here is id, which no other session has,
// with the number of documents taken over so far behind it: ops of one author are
// one unbroken row, and what was written in a document that this session has left is not
// in the next. The editor's own Author stays the person, whose name suggestions and
// undo steps carry.
//
// **invariant:** a save is adopted only when the saved file proves it and the log holds
// every op the save covers, so what OnAdopted calls saved is in this document.
type Session struct {
	cfg     Config
	channel string
	ed      *editors.Editor
	log     *editors.MergeOpLog
	id      string // the session: the person, and a part of its own behind a "~"

	ctx     context.Context
	cancel  context.CancelFunc
	unwatch context.CancelFunc
	wake    chan struct{} // there may be something to publish
	up      chan struct{} // the connection is there again

	mu      sync.Mutex
	started bool
	live    bool // the server has accepted the subscription
	refused bool // it does not allow the channel, which is final
	closed  bool
	peerID  string
	out     outbox
	inbox   []inbound // what has come in since the UI thread last looked
	told    int       // saves OnSaved was told of; the UI thread counts them in saves
	// connected/lastDrop drive the watchdog: a transport that
	// stays dark (dead server) stands down to local-only instead
	// of publishing into the void. A subscribed session never stands down;
	// the window runs from the last reported drop.
	connected bool
	lastDrop  time.Time

	unstampedLogged sync.Once

	// What follows is the UI thread's alone (sync.go).
	syncState
	unhook func() // has the editor, which may outlive the session, forget it

	// now and after are the clock; a test puts its own in.
	now   func() time.Time
	after func(d time.Duration, fn func())
}

// New binds (but does not start) a Session. Start hooks the log and, when
// a Relay is configured, resolves identity and opens the transport.
func New(cfg Config) *Session {
	base := cfg.Channel
	if base == "" {
		base = "doc." + cfg.DocID
	}
	s := &Session{
		cfg:     cfg,
		channel: ChannelName(base),
		ed:      cfg.Editor,
		log:     cfg.Log,
		wake:    make(chan struct{}, 1),
		up:      make(chan struct{}, 1),
		now:     time.Now,
		after:   func(d time.Duration, fn func()) { time.AfterFunc(d, fn) },
	}
	s.syncState = newSyncState(s.now())
	return s
}

// DocID reports the bound document id. Channel reports the relay channel.
func (s *Session) DocID() string   { return s.cfg.DocID }
func (s *Session) Channel() string { return s.channel }

// Log exposes the bound merge log (epoch inspection, tests).
func (s *Session) Log() *editors.MergeOpLog { return s.log }

// PeerID reports the vouched id of the person, or "" when unresolved or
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

// Peers lists the people who have the document open, however many windows each has
// it open in, without this session's own person. Called on the UI thread.
func (s *Session) Peers() []string {
	var out []string
	me := s.PeerID()
	for _, p := range s.peers {
		if p.person != me && !slices.Contains(out, p.person) {
			out = append(out, p.person)
		}
	}
	slices.Sort(out)
	return out
}

// Others is how many other sessions have the document open, this person's own other
// windows among them. Called on the UI thread.
func (s *Session) Others() int { return len(s.peers) }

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
	s.join(peerID, strconv.FormatUint(rand.Uint64(), 36))
	watch, unwatch := context.WithCancel(s.ctx)
	s.mu.Lock()
	s.unwatch = unwatch
	s.mu.Unlock()
	go s.sendLoop()
	go func() {
		if err := s.cfg.Relay.Watch(watch, s.channel, s.onEvent, s.onConnect, s.onDisconnect); errors.Is(err, ErrRefused) {
			s.refuse(err)
		}
	}()
	go s.watchdog(watch)
}

// join has the editor write as person, in the window that own names, from here on, so
// receivers' author checks pass. Ops from before the session, which carry another
// author, reach others as whatever else they have missed does.
func (s *Session) join(person, own string) {
	s.id = person + "~" + own
	s.mu.Lock()
	s.peerID = person
	s.mu.Unlock()
	s.ed.Author = person
	s.log.SetReplica(s.id)
	s.log.OnRemote(s.onLocalOp)
	s.unhook = s.ed.SubscribeUndoRefused(func() {
		if s.cfg.OnUndoRefused != nil {
			s.cfg.OnUndoRefused()
		}
	})
}

// writtenBy reports whether author, of an op or a message, is one of person's.
func writtenBy(author, person string) bool {
	return author == person || strings.HasPrefix(author, person+"~")
}

// refuse ends co-editing for good: nothing more is asked or published, and the
// editor goes on alone. It runs on any goroutine.
func (s *Session) refuse(err error) {
	s.mu.Lock()
	first := !s.refused && !s.closed
	s.refused, s.live = true, false
	s.out, s.inbox = outbox{}, nil
	s.cancel()
	s.mu.Unlock()
	if !first {
		return
	}
	log.Printf("collab: %s: editing alone: %v", s.channel, err)
	s.ed.PostRemote(func() {
		s.peers = map[string]*peer{}
		if s.cfg.OnRefused != nil {
			s.cfg.OnRefused()
		}
	})
}

// Close ends the session. What was written before goes out still, for closeWait at
// the most; nothing is heard any more. Idempotent. Called on the UI thread.
func (s *Session) Close() {
	if s.unhook != nil {
		s.unhook()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed, s.inbox = true, nil
	if s.cancel == nil {
		return
	}
	if s.unwatch == nil || !s.live {
		s.cancel()
		return
	}
	s.unwatch()
	s.out.rest = append(s.out.rest, message{Kind: kindBye, From: s.id})
	time.AfterFunc(closeWait, s.cancel)
	s.nudge(s.wake)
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
// UI thread inside the log's Apply; it only enqueues — the sender loop owns the
// network. Without a connection the op waits for the next one.
func (s *Session) onLocalOp(op editors.Op) {
	s.mu.Lock()
	over := s.closed || s.refused
	s.mu.Unlock()
	if !over {
		s.sendOp(op)
	}
}

// onConnect fires after every (re)subscribe, on the pump goroutine: only
// enqueue — the hello needs log state owned by the UI thread. It also
// marks the transport alive (and recovers a stood-down session: the
// standing Watch keeps retrying underneath, so no reopen is needed).
func (s *Session) onConnect() {
	s.mu.Lock()
	s.connected = true
	s.live = !s.refused
	s.mu.Unlock()
	s.nudge(s.up)
	s.nudge(s.wake)
	s.ed.PostRemote(s.sendHello)
}

// onDisconnect fires after each connection that fired onConnect ends, on
// the pump goroutine. It stamps the drop time; the grace window decides
// when the session stands down.
func (s *Session) onDisconnect() {
	s.mu.Lock()
	s.connected = false
	s.lastDrop = s.now()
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

// watchdog stands a dark transport down to local-only, and has the session say hello
// now and then. Publishing stops (next gates on live) while the standing Watch keeps
// retrying, so a recovered server flips live back on through onConnect.
func (s *Session) watchdog(ctx context.Context) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	last := s.now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.standDownCheck(now)
			if now.Sub(last) >= heartbeat {
				last = now
				s.ed.PostRemote(s.beat)
			}
		}
	}
}

// onEvent decodes one delivery on the pump goroutine and leaves it for the
// UI thread, which takes all there is at once: a backlog of ops is then one step for
// the merge log. Decode failures drop (a corrupt frame must not wedge the
// session, and the sender's next hello heals real gaps).
func (s *Session) onEvent(ev Event) {
	in, err := decodeInbound(ev.Payload, ev.Actor)
	if err != nil {
		log.Printf("collab: %s: drop malformed event: %v", s.channel, err)
		return
	}
	s.mu.Lock()
	first := len(s.inbox) == 0
	if !s.closed && !s.refused {
		s.inbox = append(s.inbox, in)
	}
	s.mu.Unlock()
	if first {
		s.ed.PostRemote(s.receive)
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

// later runs fn on the UI thread after d, unless the session has ended.
func (s *Session) later(d time.Duration, fn func()) {
	s.after(d, func() {
		s.ed.PostRemote(func() {
			s.mu.Lock()
			over := s.closed || s.refused
			s.mu.Unlock()
			if !over {
				fn()
			}
		})
	})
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
