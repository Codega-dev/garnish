package collab

import (
	"context"
	"encoding/json"
	"errors"
	"example.com/garnish/internal/testwait"
	"slices"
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
	// refuse, when set, is what every Watch ends with, and watched counts them;
	// refusePublish is what every Publish answers.
	refuse, refusePublish error
	watched               int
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
	f.mu.Lock()
	no := f.refusePublish
	f.mu.Unlock()
	if no != nil {
		return no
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

func (f *fakeRelay) Watch(ctx context.Context, channel string, onEvent func(Event), onConnect func(), onDisconnect func()) error {
	f.mu.Lock()
	if refuse := f.refuse; refuse != nil {
		f.watched++
		f.mu.Unlock()
		return refuse
	}
	f.subs[channel] = append(f.subs[channel], fakeSub{onEvent: onEvent, onConnect: onConnect, onDisconnect: onDisconnect})
	f.mu.Unlock()
	onConnect()
	<-ctx.Done()
	return nil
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

// savedFile is an in-memory stand-in for the document an FS backs: saves
// update it and ReadSaved reads it back on any goroutine.
type savedFile struct {
	mu   sync.Mutex
	data []byte
}

func (f *savedFile) set(b []byte) {
	f.mu.Lock()
	f.data = append([]byte(nil), b...)
	f.mu.Unlock()
}

func (f *savedFile) read(done func([]byte, error)) {
	f.mu.Lock()
	b := append([]byte(nil), f.data...)
	f.mu.Unlock()
	done(b, nil)
}

// pair opens two editors over one snapshot (stable shared IDs) with live
// sessions on the relay. Cleanup closes both sessions.
func pair(t *testing.T, relay Relay, src string) (*editors.Editor, *Session, *editors.Editor, *Session) {
	t.Helper()
	saved := &savedFile{}
	saved.set([]byte(src))
	return pairOn(t, relay, src, saved)
}

// pairOn is pair with a caller-owned saved file backing both sessions'
// ReadSaved.
func pairOn(t *testing.T, relay Relay, src string, saved *savedFile) (*editors.Editor, *Session, *editors.Editor, *Session) {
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
	sessA := New(Config{DocID: "n.md", Editor: edA, Log: logA, Relay: relay, PeerID: "uA", Flavor: fl, ResolveEmbed: fl.EmbedFactory, AllowUnstampedPeers: true, ReadSaved: saved.read})
	sessB := New(Config{DocID: "n.md", Editor: edB, Log: logB, Relay: relay, PeerID: "uB", Flavor: fl, ResolveEmbed: fl.EmbedFactory, AllowUnstampedPeers: true, ReadSaved: saved.read})
	ctx := context.Background()
	sessA.Start(ctx)
	sessB.Start(ctx)
	t.Cleanup(func() { sessA.Close(); sessB.Close() })
	testwait.Until(t, 10*time.Second, "both sessions to be live", func() bool { return sessA.Live() && sessB.Live() })
	return edA, sessA, edB, sessB
}

// told is a message about the document s has, from one of person's windows.
func told(s *Session, kind, person string, epoch uint64, hash string, vv map[string]uint64) map[string]any {
	return message{Kind: kind, From: person + "~1", Origin: originName(s.log.Origin()), Epoch: epoch, Hash: hash, VV: vv}.payload()
}

// edits is a message of ops that person's window has made.
func edits(person string, ops ...[]byte) map[string]any {
	m := message{Kind: kindOps, From: person + "~1"}
	for _, op := range ops {
		m.Ops = append(m.Ops, string(op))
	}
	return m.payload()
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
	var first string
	testwait.UntilDo(t, 10*time.Second, "editors to converge", func() {
		for _, ed := range eds {
			ed.Update()
		}
	}, func() bool {
		first = serialize(eds[0])
		for _, ed := range eds[1:] {
			if serialize(ed) != first {
				return false
			}
		}
		return true
	})
	return first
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

// skipAnUndo has b take part of what a wrote out for good, and a undo it.
func skipAnUndo(t *testing.T, a, b *editors.Editor) {
	t.Helper()
	leaf := editors.LeavesInOrder(a.Doc)[0]
	insertAt(t, a, 3, " two")
	a.SplitNode(editors.Position{NodeID: leaf.NodeID(), Offset: 3})
	settle(t, a, b)
	b.SplitNode(editors.Position{NodeID: editors.LeavesInOrder(b.Doc)[1].NodeID(), Offset: 1})
	b.Undo()
	b.OpLog.Apply(&editors.OpRemoveNode{NodeID: b.Doc.Children()[1].NodeID(), AuthorID: "uB"})
	before := settle(t, a, b)
	a.Undo()
	if got := settle(t, a, b); got != before {
		t.Errorf("%q is now %q", before, got)
	}
}

// An undo that would take somebody else's writing away is skipped, and the host hears
// of it, so that it can tell the person.
func TestSession_SkippedUndoIsTold(t *testing.T) {
	edA, sessA, edB, _ := pair(t, newFakeRelay(""), "one")
	skipped := 0
	sessA.cfg.OnUndoRefused = func() { skipped++ }
	skipAnUndo(t, edA, edB)
	if skipped != 1 {
		t.Errorf("told %d times, want once", skipped)
	}
}

// A page that is read anew goes on in its editor with a new session. The closed one
// tells of no skipped undo any more, or the person would be told twice.
func TestSession_ClosedOneTellsOfNoSkippedUndo(t *testing.T) {
	edA, old, edB, _ := pair(t, newFakeRelay(""), "one")
	var told []string
	old.cfg.OnUndoRefused = func() { told = append(told, "old") }
	old.Close()
	cfg := old.cfg
	cfg.OnUndoRefused = func() { told = append(told, "new") }
	sess := New(cfg)
	sess.Start(context.Background())
	t.Cleanup(sess.Close)
	testwait.Until(t, 10*time.Second, "the new session to be live", sess.Live)
	skipAnUndo(t, edA, edB)
	if !slices.Equal(told, []string{"new"}) {
		t.Errorf("told by %q, want by the new session alone", told)
	}
}

func TestSession_AuthorVerification(t *testing.T) {
	relay := newFakeRelay("uA")
	edA, _, edB, sB := pair(t, relay, "hello")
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
	if err := relay.Publish(context.Background(), sB.Channel(), edits("uA", data)); err != nil {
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
		sess := New(Config{DocID: "n.md", Editor: ed, Log: mlog, AllowUnstampedPeers: allow,
			ReadSaved: func(done func([]byte, error)) { done([]byte("saved"), nil) }})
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
		ed.Update() // the saved-file read completes on a later remote drain
	}

	// Default: unstamped op and hello are dropped without touching log state.
	ed, sess, opData := newSession(t, false)
	deliver(t, ed, sess, edits("uA", opData))
	if got := serialize(ed); got != "hello" {
		t.Fatalf("unstamped op applied by default: %q", got)
	}
	if got := len(sess.log.History()); got != 0 {
		t.Fatalf("unstamped op touched log history: %d entries", got)
	}
	deliver(t, ed, sess, told(sess, kindHello, "uA", 5, savedHash([]byte("saved")), map[string]uint64{"uA": 1}))
	if got := sess.log.Epoch(); got != 0 {
		t.Fatalf("unstamped hello adopted epoch %d by default", got)
	}
	deliver(t, ed, sess, told(sess, kindEpoch, "uA", 6, savedHash([]byte("saved")), nil))
	if got := sess.log.Epoch(); got != 0 {
		t.Fatalf("unstamped epoch adopted epoch %d by default", got)
	}

	// AllowUnstampedPeers restores the accepting test/dev behaviour.
	ed, sess, opData = newSession(t, true)
	deliver(t, ed, sess, edits("uA", opData))
	if got := serialize(ed); got != "Xhello" {
		t.Fatalf("unstamped op with option on = %q, want %q", got, "Xhello")
	}
	deliver(t, ed, sess, told(sess, kindHello, "uA", 5, savedHash([]byte("saved")), nil))
	if got := sess.log.Epoch(); got != 5 {
		t.Fatalf("unstamped hello with option on epoch = %d, want 5", got)
	}
	deliver(t, ed, sess, told(sess, kindEpoch, "uA", 6, savedHash([]byte("saved")), nil))
	if got := sess.log.Epoch(); got != 6 {
		t.Fatalf("unstamped epoch with option on epoch = %d, want 6", got)
	}
}

func TestSession_EpochSaveAndAdopt(t *testing.T) {
	relay := newFakeRelay("")
	saved := &savedFile{}
	saved.set([]byte("hello"))
	edA, sessA, edB, sessB := pairOn(t, relay, "hello", saved)
	insertAt(t, edA, 5, "!")
	settle(t, edA, edB)

	saved.set([]byte("hello!"))
	sessA.OnSaved([]byte("hello!"))
	// Epoch announcement is async (sender loop + subscription); poll
	// until B adopts, like settle.
	testwait.UntilDo(t, 10*time.Second, "both sessions to adopt epoch 1", func() {
		edA.Update()
		edB.Update()
	}, func() bool {
		return sessA.log.Epoch() == 1 && sessB.log.Epoch() == 1
	})
	// Post-save ops (new epoch) still converge.
	insertAt(t, edA, 0, "?")
	a := settle(t, edA, edB)
	if a != "?hello!" {
		t.Fatalf("post-save tree = %q", a)
	}
	// An op for another document than the one they opened does nothing.
	leaf := editors.LeavesInOrder(edB.Doc)[0]
	stale := &editors.OpInsertText{NodeID: leaf.NodeID(), Offset: 0, Text: "X", AuthorID: "uA", Stamp: 901}
	stale.SetOrigin(sessA.log.Origin() + 1)
	data, err := editors.MarshalOp(stale)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := relay.Publish(context.Background(), sessA.Channel(), edits("uA", data)); err != nil {
		t.Fatalf("publish: %v", err)
	}
	edB.Update()
	if got := serialize(edB); got != "?hello!" {
		t.Fatalf("another document's op applied: %q", got)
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
	saved := &savedFile{}
	saved.set([]byte("?hello!"))
	sessC := New(Config{DocID: "n.md", Editor: edC, Log: logC, Relay: relay, PeerID: "uC", Flavor: fl, ResolveEmbed: fl.EmbedFactory, AllowUnstampedPeers: true, ReadSaved: saved.read})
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
	for _, c := range []struct {
		what            string
		live, connected bool
		lastDrop        time.Time
		want            bool
	}{
		{"dropped an hour ago without a reconnect", true, false, now.Add(-time.Hour), true},
		{"dropped a second ago", true, false, now.Add(-time.Second), false},
		{"local already", false, false, time.Time{}, false},
		{"connected, never dropped", true, true, time.Time{}, false},
		{"reconnected since an old drop", true, true, now.Add(-time.Hour), false},
	} {
		if got := standDownDue(c.live, c.connected, c.lastDrop, now); got != c.want {
			t.Errorf("%s: stands down %v, want %v", c.what, got, c.want)
		}
	}
}

func TestSession_HealthyConnectionStaysLive(t *testing.T) {
	relay := newFakeRelay("")
	ed := editors.NewEditorFromSource("a", "hello", editors.MarkdownFlavor{})
	mlog := editors.NewMergeOpLog(ed.Doc)
	ed.OpLog = mlog
	fl := editors.MarkdownFlavor{}
	sess := New(Config{DocID: "n.md", Editor: ed, Log: mlog, Relay: relay, PeerID: "uA", Flavor: fl, ResolveEmbed: fl.EmbedFactory, AllowUnstampedPeers: true,
		ReadSaved: func(done func([]byte, error)) { done([]byte("hello"), nil) }})
	ctx := context.Background()
	sess.Start(ctx)
	t.Cleanup(sess.Close)
	testwait.Until(t, 10*time.Second, "the session to be live", sess.Live)

	// A healthy connection stays live, no matter how far the clock moves.
	sess.standDownCheck(time.Now().Add(time.Hour))
	if !sess.Live() {
		t.Fatalf("healthy session stood down on connect age")
	}
	// ... and it still publishes a local op.
	base := relay.publishedCount()
	insertAt(t, ed, 5, "!")
	testwait.Until(t, 10*time.Second, "a local op to be published while connected", func() bool {
		return relay.publishedCount() > base
	})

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

func TestSession_UnprovenEpochLeavesHistory(t *testing.T) {
	ed := editors.NewEditorFromSource("b", "hello", editors.MarkdownFlavor{})
	mlog := editors.NewMergeOpLog(ed.Doc)
	ed.OpLog = mlog
	saved := []byte("saved-bytes")
	var readErr error
	sess := New(Config{
		DocID: "n.md", Editor: ed, Log: mlog, AllowUnstampedPeers: true,
		ReadSaved: func(done func([]byte, error)) {
			if readErr != nil {
				done(nil, readErr)
				return
			}
			done(saved, nil)
		},
	})
	insertAt(t, ed, 5, "!")
	ed.Update()
	hist := len(mlog.History())
	if hist == 0 {
		t.Fatalf("setup: no local history")
	}
	deliver := func(payload map[string]any) {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		sess.onEvent(Event{Channel: sess.Channel(), Payload: raw})
		ed.Update()
		ed.Update() // the saved-file read completes on a later remote drain
	}
	wrong := savedHash([]byte("other"))
	deliver(told(sess, kindHello, "uA", 1, wrong, nil))
	deliver(told(sess, kindEpoch, "uA", 1, wrong, nil))
	deliver(told(sess, kindEpoch, "uA", 1<<60, wrong, nil))
	deliver(told(sess, kindEpoch, "uA", 2, "", nil))
	deliver(told(sess, kindHello, "uA", 2, "", nil))
	if got := mlog.Epoch(); got != 0 {
		t.Fatalf("unproven message adopted epoch %d", got)
	}
	if got := len(mlog.History()); got != hist {
		t.Fatalf("unproven message changed history: %d -> %d", hist, got)
	}
	readErr = errors.New("unreadable")
	deliver(told(sess, kindEpoch, "uA", 3, savedHash(saved), nil))
	if got := mlog.Epoch(); got != 0 {
		t.Fatalf("failed read adopted epoch %d", got)
	}
	if got := len(mlog.History()); got != hist {
		t.Fatalf("failed read changed history: %d -> %d", hist, got)
	}
	// The next announcement with a matching hash tries again and succeeds.
	readErr = nil
	deliver(told(sess, kindEpoch, "uA", 3, savedHash(saved), nil))
	if got := mlog.Epoch(); got != 3 {
		t.Fatalf("proven epoch not adopted: got %d, want 3", got)
	}
}

func TestSession_NoReaderRefusesEpoch(t *testing.T) {
	ed := editors.NewEditorFromSource("b", "hello", editors.MarkdownFlavor{})
	mlog := editors.NewMergeOpLog(ed.Doc)
	ed.OpLog = mlog
	sess := New(Config{DocID: "n.md", Editor: ed, Log: mlog, AllowUnstampedPeers: true})
	raw, err := json.Marshal(told(sess, kindEpoch, "uA", 1, savedHash([]byte("hello!")), nil))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	sess.onEvent(Event{Channel: sess.Channel(), Payload: raw})
	ed.Update()
	if got := mlog.Epoch(); got != 0 {
		t.Fatalf("epoch adopted with no saved-file reader: %d", got)
	}
}

func TestSession_SaveDuringEpochRead(t *testing.T) {
	ed := editors.NewEditorFromSource("b", "hello", editors.MarkdownFlavor{})
	mlog := editors.NewMergeOpLog(ed.Doc)
	ed.OpLog = mlog
	var readDone func([]byte, error)
	sess := New(Config{
		DocID: "n.md", Editor: ed, Log: mlog, AllowUnstampedPeers: true,
		ReadSaved: func(done func([]byte, error)) { readDone = done },
	})
	deliver := func(payload map[string]any) {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		sess.onEvent(Event{Channel: sess.Channel(), Payload: raw})
		ed.Update()
		ed.Update() // the saved-file read completes on a later remote drain
	}
	// Establish epoch 1 with a known hash first.
	deliver(told(sess, kindEpoch, "uA", 1, savedHash([]byte("one")), nil))
	if readDone == nil {
		t.Fatalf("no saved-file read started")
	}
	readDone([]byte("one"), nil)
	ed.Update()
	if got := mlog.Epoch(); got != 1 {
		t.Fatalf("epoch = %d, want 1", got)
	}
	insertAt(t, ed, 5, "!")
	ed.Update()

	// Start a read for epoch 2 and save locally while it is pending.
	deliver(told(sess, kindEpoch, "uA", 2, savedHash([]byte("two")), nil))
	cb := readDone
	readDone = nil
	if cb == nil {
		t.Fatalf("no saved-file read started for epoch 2")
	}
	sess.OnSaved([]byte("local"))
	ed.Update()
	if got := mlog.Epoch(); got != 2 {
		t.Fatalf("local save epoch = %d, want 2", got)
	}
	insertAt(t, ed, 5, "?")
	ed.Update()
	hist := len(mlog.History())
	if hist == 0 {
		t.Fatalf("setup: no local post-save history")
	}
	cb([]byte("two"), nil)
	ed.Update()
	if got := mlog.Epoch(); got != 2 {
		t.Fatalf("stale read changed epoch to %d", got)
	}
	if got := len(mlog.History()); got != hist {
		t.Fatalf("stale read dropped history: %d -> %d", hist, got)
	}
	sess.mu.Lock()
	gotHash := sess.savedAs
	sess.mu.Unlock()
	if want := savedHash([]byte("local")); gotHash != want {
		t.Fatalf("epoch hash = %q, want local %q", gotHash, want)
	}
}

func TestSession_HighestEpochCheckedAfterRead(t *testing.T) {
	ed := editors.NewEditorFromSource("b", "hello", editors.MarkdownFlavor{})
	mlog := editors.NewMergeOpLog(ed.Doc)
	ed.OpLog = mlog
	var reads []func([]byte, error)
	sess := New(Config{
		DocID: "n.md", Editor: ed, Log: mlog, AllowUnstampedPeers: true,
		ReadSaved: func(done func([]byte, error)) { reads = append(reads, done) },
	})
	deliver := func(payload map[string]any) {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		sess.onEvent(Event{Channel: sess.Channel(), Payload: raw})
		ed.Update()
		ed.Update() // the saved-file read completes on a later remote drain
	}
	deliver(told(sess, kindEpoch, "uA", 1, savedHash([]byte("one")), nil))
	if len(reads) != 1 {
		t.Fatalf("reads = %d, want 1", len(reads))
	}
	deliver(told(sess, kindEpoch, "uA", 3, savedHash([]byte("three")), nil))
	deliver(told(sess, kindEpoch, "uA", 2, savedHash([]byte("two")), nil))
	if len(reads) != 1 {
		t.Fatalf("second read started while one in flight: %d", len(reads))
	}
	reads[0]([]byte("one"), nil)
	ed.Update()
	if got := mlog.Epoch(); got != 1 {
		t.Fatalf("epoch after first read = %d, want 1", got)
	}
	if len(reads) != 2 {
		t.Fatalf("pending highest epoch not read: reads = %d, want 2", len(reads))
	}
	reads[1]([]byte("three"), nil)
	ed.Update()
	if got := mlog.Epoch(); got != 3 {
		t.Fatalf("epoch after pending read = %d, want 3", got)
	}
}

func TestSession_LateJoinerAdoptsSavedEpoch(t *testing.T) {
	relay := newFakeRelay("")
	saved := &savedFile{}
	saved.set([]byte("hello!"))
	edA, sessA, edB, sessB := pairOn(t, relay, "hello!", saved)
	sessA.OnSaved([]byte("hello!"))
	testwait.UntilDo(t, 10*time.Second, "both sessions to adopt epoch 1", func() {
		edA.Update()
		edB.Update()
	}, func() bool {
		return sessA.log.Epoch() == 1 && sessB.log.Epoch() == 1
	})

	// C starts late on the saved file, at epoch 0; a hello from an
	// epoch-1 peer carries the hash that lets C verify and adopt it.
	edC := editors.NewEditorFromSource("c", "hello!", editors.MarkdownFlavor{})
	logC := editors.NewMergeOpLog(edC.Doc)
	edC.OpLog = logC
	fl := editors.MarkdownFlavor{}
	sessC := New(Config{
		DocID: "n.md", Editor: edC, Log: logC, Relay: relay, PeerID: "uC",
		Flavor: fl, ResolveEmbed: fl.EmbedFactory, AllowUnstampedPeers: true,
		ReadSaved: saved.read,
	})
	sessC.Start(context.Background())
	t.Cleanup(sessC.Close)
	testwait.UntilDo(t, 10*time.Second, "late joiner to adopt epoch 1", func() {
		edA.Update()
		edB.Update()
		edC.Update()
	}, func() bool {
		return sessC.log.Epoch() == 1
	})
}

func TestSession_SaveThenOtherTypesConverges(t *testing.T) {
	relay := newFakeRelay("")
	saved := &savedFile{}
	saved.set([]byte("hello"))
	edA, sessA, edB, sessB := pairOn(t, relay, "hello", saved)
	// B is typing before the save; A sees it in the saved snapshot.
	insertAt(t, edB, 0, "?")
	if got := settle(t, edA, edB); got != "?hello" {
		t.Fatalf("pre-save tree = %q, want %q", got, "?hello")
	}
	saved.set([]byte("?hello"))
	sessA.OnSaved([]byte("?hello"))
	testwait.UntilDo(t, 10*time.Second, "both sessions to adopt epoch 1", func() {
		edA.Update()
		edB.Update()
	}, func() bool {
		return sessA.log.Epoch() == 1 && sessB.log.Epoch() == 1
	})
	// B keeps typing after the save; both agree on the text.
	insertAt(t, edB, 6, "!")
	if got := settle(t, edA, edB); got != "?hello!" {
		t.Fatalf("post-save tree = %q, want %q", got, "?hello!")
	}
}
