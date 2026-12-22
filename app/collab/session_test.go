package collab

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/editors"
)

// fakeRelay is a synchronous in-memory Relay: Publish fans out to every
// subscriber inline, stamping a fixed Actor ("" skips author checks, like
// a dev relay). Deterministic: no goroutines of its own.
type fakeRelay struct {
	mu        sync.Mutex
	subs      map[string][]fakeSub
	actor     string
	published int
	// stamping, when set, is a per-publish stamp: Publish takes the
	// verified author of the publisher alongside its payload, the way omni
	// stamps the identity. With it off, every delivery carries the fixed
	// actor ("" stands the receiving side's author check down).
	stamping bool
	stamps   map[string]string
}

type fakeSub struct {
	onEvent      func(Event)
	onConnect    func()
	onDisconnect func()
}

func newFakeRelay(actor string) *fakeRelay {
	return &fakeRelay{subs: map[string][]fakeSub{}, actor: actor}
}

func (f *fakeRelay) Publish(_ context.Context, channel string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return f.deliver(channel, raw)
}

// deliver fans one marshaled message out, stamping the server's actor.
func (f *fakeRelay) deliver(channel string, raw json.RawMessage) error {
	f.mu.Lock()
	f.published++
	handlers := append([]fakeSub(nil), f.subs[channel]...)
	actor := f.actor
	if f.stamping {
		if a, ok := f.stamps[channel]; ok {
			actor = a
		} else {
			actor = ""
		}
	}
	f.mu.Unlock()
	for _, h := range handlers {
		h.onEvent(Event{Channel: channel, Payload: raw, Actor: actor})
	}
	return nil
}

func (f *fakeRelay) Watch(ctx context.Context, channel string, onEvent func(Event), onConnect func(), onDisconnect func()) {
	f.mu.Lock()
	f.subs[channel] = append(f.subs[channel], fakeSub{onEvent: onEvent, onConnect: onConnect, onDisconnect: onDisconnect})
	f.mu.Unlock()
	onConnect()
	<-ctx.Done()
}

// drop reports a transport drop to every subscriber of channel.
func (f *fakeRelay) drop(channel string) {
	f.mu.Lock()
	subs := append([]fakeSub(nil), f.subs[channel]...)
	f.mu.Unlock()
	for _, sub := range subs {
		if sub.onDisconnect != nil {
			sub.onDisconnect()
		}
	}
}

// reconnect reports a (re)subscribe to every subscriber of channel.
func (f *fakeRelay) reconnect(channel string) {
	f.mu.Lock()
	subs := append([]fakeSub(nil), f.subs[channel]...)
	f.mu.Unlock()
	for _, sub := range subs {
		if sub.onConnect != nil {
			sub.onConnect()
		}
	}
}

// stampAs turns on per-publish stamping and pins the verified author of
// every publish on channel: omni stamps the identity of the person
// publishing, so a delivery never travels with an empty actor.
func (f *fakeRelay) stampAs(channel, actor string) {
	f.mu.Lock()
	f.stamping = true
	if f.stamps == nil {
		f.stamps = map[string]string{}
	}
	f.stamps[channel] = actor
	f.mu.Unlock()
}

func (f *fakeRelay) publishedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.published
}

// pair opens two editors over one snapshot (stable shared IDs) with live
// sessions on the relay. Cleanup closes both sessions.
func pair(t *testing.T, relay Relay, src string) (*editors.Editor, *Session, *editors.Editor, *Session) {
	t.Helper()
	edA := editors.NewEditorFromSource("a", src, editors.MarkdownFlavor{})
	edB := editors.NewEditorFromSource("b", src, editors.MarkdownFlavor{})
	edB.Doc = edA.Doc.Clone()
	if l, ok := edB.OpLog.(*editors.LocalOpLog); ok {
		l.SetDoc(edB.Doc)
	}
	first := editors.FirstPosition(edB.Doc)
	edB.Selection = editors.Range{Anchor: first, Focus: first}
	edB.MarkSaved()

	logA := editors.NewMergeOpLog(edA.Doc)
	edA.OpLog = logA
	logB := editors.NewMergeOpLog(edB.Doc)
	edB.OpLog = logB
	fl := editors.MarkdownFlavor{}
	sessA := New(Config{DocID: "n.md", Editor: edA, Log: logA, Relay: relay, PeerID: "uA", Flavor: fl, ResolveEmbed: fl.EmbedFactory, AllowUnstampedPeers: true})
	sessB := New(Config{DocID: "n.md", Editor: edB, Log: logB, Relay: relay, PeerID: "uB", Flavor: fl, ResolveEmbed: fl.EmbedFactory, AllowUnstampedPeers: true})
	ctx := context.Background()
	sessA.Start(ctx)
	sessB.Start(ctx)
	t.Cleanup(func() { sessA.Close(); sessB.Close() })
	if !sessA.Live() || !sessB.Live() {
		t.Fatalf("sessions not live")
	}
	return edA, sessA, edB, sessB
}

func insertAt(t *testing.T, ed *editors.Editor, off int, text string) {
	t.Helper()
	leaf := editors.LeavesInOrder(ed.Doc)[0]
	ed.InsertText(editors.Position{NodeID: leaf.NodeID(), Offset: off}, text)
}

func serialize(ed *editors.Editor) string {
	return editors.MarkdownFlavor{}.Serialize(ed.Doc)
}

// settle Updates editors until their trees match or the deadline hits.
// Transport is async; convergence is eventual, so the test polls
// liveness instead of assuming timing.
func settle(t *testing.T, eds ...*editors.Editor) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		for _, ed := range eds {
			ed.Update()
		}
		first := serialize(eds[0])
		match := true
		for _, ed := range eds[1:] {
			if serialize(ed) != first {
				match = false
				break
			}
		}
		if match {
			return first
		}
		if time.Now().After(deadline) {
			t.Fatalf("no convergence: %q vs %q", first, serialize(eds[1]))
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestSession_LoopbackConverges(t *testing.T) {
	relay := newFakeRelay("")
	edA, _, edB, _ := pair(t, relay, "hello")
	insertAt(t, edA, 5, "!")
	insertAt(t, edB, 0, "?")
	a := settle(t, edA, edB)
	// Exact match (not just equal): echo would double-apply our own op.
	if a != "?hello!" {
		t.Fatalf("tree = %q, want %q", a, "?hello!")
	}
}

func TestSession_AuthorVerification(t *testing.T) {
	relay := newFakeRelay("uA")
	edA, _, edB, _ := pair(t, relay, "hello")
	// Legit op (author == stamped actor) applies.
	insertAt(t, edA, 5, "!")
	settle(t, edA, edB)
	if got := serialize(edB); got != "hello!" {
		t.Fatalf("legit op missing: %q", got)
	}
	// Forged op (author != actor) drops, tree untouched.
	leaf := editors.LeavesInOrder(edB.Doc)[0]
	forged := &editors.OpInsertText{NodeID: leaf.NodeID(), Offset: 0, Text: "X", AuthorID: "uB", Stamp: 900}
	data, err := editors.MarshalOp(forged)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := relay.Publish(context.Background(), "doc/n.md",
		map[string]any{"kind": "op", "op": string(data)}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	edB.Update()
	if got := serialize(edB); got != "hello!" {
		t.Fatalf("forged op applied: %q", got)
	}
}

func TestOpWithoutActorIsDropped(t *testing.T) {
	newSession := func(t *testing.T, allow bool) (*editors.Editor, *Session, []byte) {
		t.Helper()
		ed := editors.NewEditorFromSource("b", "hello", editors.MarkdownFlavor{})
		mlog := editors.NewMergeOpLog(ed.Doc)
		ed.OpLog = mlog
		sess := New(Config{DocID: "n.md", Editor: ed, Log: mlog, AllowUnstampedPeers: allow})
		leaf := editors.LeavesInOrder(ed.Doc)[0]
		op := &editors.OpInsertText{NodeID: leaf.NodeID(), Offset: 0, Text: "X", AuthorID: "uA", Stamp: 42}
		data, err := editors.MarshalOp(op)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		return ed, sess, data
	}
	deliver := func(t *testing.T, ed *editors.Editor, sess *Session, payload map[string]any) {
		t.Helper()
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		sess.onEvent(Event{Channel: sess.Channel(), Payload: raw})
		ed.Update()
	}

	// Default: unstamped op and hello are dropped without touching log state.
	ed, sess, opData := newSession(t, false)
	deliver(t, ed, sess, encodeOp(opData))
	if got := serialize(ed); got != "hello" {
		t.Fatalf("unstamped op applied by default: %q", got)
	}
	sess.mu.Lock()
	_, seen := sess.seen[opKey{author: "uA", stamp: 42}]
	sess.mu.Unlock()
	if seen {
		t.Fatalf("unstamped op recorded as seen by default")
	}
	if got := len(sess.log.History()); got != 0 {
		t.Fatalf("unstamped op touched log history: %d entries", got)
	}
	deliver(t, ed, sess, encodeHello(5, map[string]uint64{"uA": 1}))
	if got := sess.log.Epoch(); got != 0 {
		t.Fatalf("unstamped hello adopted epoch %d by default", got)
	}

	// AllowUnstampedPeers restores the accepting test/dev behaviour.
	ed, sess, opData = newSession(t, true)
	deliver(t, ed, sess, encodeOp(opData))
	if got := serialize(ed); got != "Xhello" {
		t.Fatalf("unstamped op with option on = %q, want %q", got, "Xhello")
	}
	deliver(t, ed, sess, encodeHello(5, nil))
	if got := sess.log.Epoch(); got != 5 {
		t.Fatalf("unstamped hello with option on epoch = %d, want 5", got)
	}
}

func TestSession_EpochSaveAndAdopt(t *testing.T) {
	relay := newFakeRelay("")
	edA, sessA, edB, sessB := pair(t, relay, "hello")
	insertAt(t, edA, 5, "!")
	settle(t, edA, edB)

	sessA.OnSaved()
	// Epoch announcement is async (sender loop + subscription); poll
	// until B adopts, like settle.
	deadline := time.Now().Add(10 * time.Second)
	for {
		edA.Update()
		edB.Update()
		if sessA.log.Epoch() == 1 && sessB.log.Epoch() == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("epochs = %d/%d, want 1/1", sessA.log.Epoch(), sessB.log.Epoch())
		}
		time.Sleep(2 * time.Millisecond)
	}
	if len(sessA.log.History()) != 0 || len(sessB.log.History()) != 0 {
		t.Fatalf("histories not cleared on epoch change")
	}
	// Post-save ops (new epoch) still converge.
	insertAt(t, edA, 0, "?")
	a := settle(t, edA, edB)
	if a != "?hello!" {
		t.Fatalf("post-save tree = %q", a)
	}
	// A stale pre-save op (old epoch) refuses.
	leaf := editors.LeavesInOrder(edB.Doc)[0]
	stale := &editors.OpInsertText{NodeID: leaf.NodeID(), Offset: 0, Text: "X", AuthorID: "uA", Stamp: 901}
	stale.SetEpoch(0)
	data, err := editors.MarshalOp(stale)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := relay.Publish(context.Background(), "doc/n.md",
		map[string]any{"kind": "op", "op": string(data)}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	edB.Update()
	if got := serialize(edB); got != "?hello!" {
		t.Fatalf("stale-epoch op applied: %q", got)
	}
}

func TestSession_HelloCatchUp(t *testing.T) {
	relay := newFakeRelay("")
	edA, _, edB, _ := pair(t, relay, "hello")
	insertAt(t, edA, 5, "!")
	insertAt(t, edB, 0, "?")
	settle(t, edA, edB)

	// C joins late parsing the same file: deterministic parse IDs mean
	// its pristine tree already shares the snapshot, so the hello
	// exchange replays A/B history straight into it (duplicates from
	// both peers dedupe).
	edC := editors.NewEditorFromSource("c", "hello", editors.MarkdownFlavor{})
	logC := editors.NewMergeOpLog(edC.Doc)
	edC.OpLog = logC
	fl := editors.MarkdownFlavor{}
	sessC := New(Config{DocID: "n.md", Editor: edC, Log: logC, Relay: relay, PeerID: "uC", Flavor: fl, ResolveEmbed: fl.EmbedFactory, AllowUnstampedPeers: true})
	sessC.Start(context.Background())
	t.Cleanup(sessC.Close)
	if got := settle(t, edA, edB, edC); got != "?hello!" {
		t.Fatalf("late joiner converged to %q", got)
	}
}

func TestSession_LocalOnly(t *testing.T) {
	// No relay: exact local editing, Live false, no transport.
	ed := editors.NewEditorFromSource("e", "hello", editors.MarkdownFlavor{})
	log := editors.NewMergeOpLog(ed.Doc)
	ed.OpLog = log
	sess := New(Config{DocID: "n.md", Editor: ed, Log: log})
	sess.Start(context.Background())
	t.Cleanup(sess.Close)
	if sess.Live() {
		t.Fatalf("relay-less session reports live")
	}
	insertAt(t, ed, 5, "!")
	ed.Update()
	if got := serialize(ed); got != "hello!" {
		t.Fatalf("local edit failed: %q", got)
	}
}

func TestSession_StandDownLogic(t *testing.T) {
	now := time.Now()
	// Never connected past grace: stand down (wasm, dead server).
	if !standDownDue(true, false, now.Add(-time.Hour), time.Time{}, now) {
		t.Errorf("never-connected past grace should stand down")
	}
	// Never connected within grace: stay live (slow handshake).
	if standDownDue(true, false, now.Add(-time.Second), time.Time{}, now) {
		t.Errorf("fresh session should stay live")
	}
	// Dropped an hour ago without a reconnect: stand down (mid-session death).
	if !standDownDue(true, false, now.Add(-time.Hour), now.Add(-time.Hour), now) {
		t.Errorf("stale drop should stand down")
	}
	// Dropped a second ago: stay live (inside the window).
	if standDownDue(true, false, now.Add(-time.Hour), now.Add(-time.Second), now) {
		t.Errorf("fresh drop should stay live")
	}
	// Already local: stay quiet (no flapping).
	if standDownDue(false, false, now.Add(-time.Hour), time.Time{}, now) {
		t.Errorf("local-only session must not stand down")
	}
	// Connected an hour ago with no drop since: stay live (the regression —
	// a healthy subscription must never stand down on connect age).
	if standDownDue(true, true, now.Add(-time.Hour), time.Time{}, now) {
		t.Errorf("connected session should stay live no matter when it connected")
	}
	// Reconnected since an old drop: stay live (the window runs from the
	// latest drop, and a reconnect clears it).
	if standDownDue(true, true, now.Add(-time.Hour), now.Add(-time.Hour), now) {
		t.Errorf("reconnected session should stay live despite an old drop")
	}
}

func TestSession_HealthyConnectionStaysLive(t *testing.T) {
	relay := newFakeRelay("")
	ed := editors.NewEditorFromSource("a", "hello", editors.MarkdownFlavor{})
	mlog := editors.NewMergeOpLog(ed.Doc)
	ed.OpLog = mlog
	fl := editors.MarkdownFlavor{}
	sess := New(Config{DocID: "n.md", Editor: ed, Log: mlog, Relay: relay, PeerID: "uA", Flavor: fl, ResolveEmbed: fl.EmbedFactory, AllowUnstampedPeers: true})
	ctx := context.Background()
	sess.Start(ctx)
	t.Cleanup(sess.Close)
	if !sess.Live() {
		t.Fatalf("session not live")
	}
	// Wait for the fake's subscriber: onConnect has fired.
	deadline := time.Now().Add(10 * time.Second)
	for {
		relay.mu.Lock()
		n := len(relay.subs[sess.Channel()])
		relay.mu.Unlock()
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("relay never saw the subscription")
		}
		time.Sleep(2 * time.Millisecond)
	}

	// A healthy connection stays live, no matter how far the clock moves.
	sess.standDownCheck(time.Now().Add(time.Hour))
	if !sess.Live() {
		t.Fatalf("healthy session stood down on connect age")
	}
	// ... and it still publishes a local op.
	base := relay.publishedCount()
	insertAt(t, ed, 5, "!")
	deadline = time.Now().Add(10 * time.Second)
	for relay.publishedCount() <= base && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	if relay.publishedCount() <= base {
		t.Fatalf("local op never published while connected")
	}

	// A drop starts the window but does not stand down inside it.
	relay.drop(sess.Channel())
	sess.standDownCheck(time.Now().Add(time.Second))
	if !sess.Live() {
		t.Fatalf("session stood down inside the drop window")
	}

	// Past the window with no reconnect, the session goes local-only.
	sess.standDownCheck(time.Now().Add(time.Hour))
	if sess.Live() {
		t.Fatalf("session stayed live past the drop window")
	}

	// A reconnect recovers, and the healthy connection stays live again.
	relay.reconnect(sess.Channel())
	if !sess.Live() {
		t.Fatalf("session did not recover on reconnect")
	}
	ed.Update()
	sess.standDownCheck(time.Now().Add(time.Hour))
	if !sess.Live() {
		t.Fatalf("reconnected session stood down on connect age")
	}
}
