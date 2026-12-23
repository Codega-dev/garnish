package collab

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/editors"
)

// viewerExec answers the identity lookup with a fixed viewer id and records
// the documents it was asked for, so a test can pin which lookup ran.
type viewerExec struct {
	id   string
	docs []string
}

func (v *viewerExec) Execute(_ context.Context, doc string, _ map[string]any) (json.RawMessage, error) {
	v.docs = append(v.docs, doc)
	if v.id == "" {
		return json.RawMessage(`{"viewer":null}`), nil
	}
	raw, err := json.Marshal(map[string]any{"viewer": map[string]any{"id": v.id}})
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// peerPair is one open document over one relay with two live sessions whose
// author ids come from the server's viewer lookup (no pinned PeerID): A
// resolves to "u-a", B to "u-b". The relay is the in-memory fake, so a test
// delivers each op with the actor its author really is.
func peerPair(t *testing.T, src string) (*editors.Editor, *Session, *editors.Editor, *Session, *fakeRelay) {
	t.Helper()
	// Each session publishes under its own vouched author, so the fake
	// relay stamps that author on every delivery: handleOp's author check
	// runs on every message, never stands down on an empty actor.
	// One channel, two people: the relay stamps the author of whoever
	// publishes, so the test says which one each publish is from.
	relay := newFakeRelay("")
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
	// Each client asks its own executor for `{ viewer { id } }`: A is the
	// first human on the user list, B the signed-in viewer. The viewer id —
	// never a shared or guessed author — is what each publishes under.
	sessA := New(Config{DocID: "n.md", Editor: edA, Log: logA, Relay: relay, Exec: &viewerExec{id: "u-a"}, Flavor: fl, ResolveEmbed: fl.EmbedFactory,
		ReadSaved: func(done func([]byte, error)) { done([]byte(src), nil) }})
	sessB := New(Config{DocID: "n.md", Editor: edB, Log: logB, Relay: relay, Exec: &viewerExec{id: "u-b"}, Flavor: fl, ResolveEmbed: fl.EmbedFactory,
		ReadSaved: func(done func([]byte, error)) { done([]byte(src), nil) }})
	ctx := context.Background()
	sessA.Start(ctx)
	sessB.Start(ctx)
	// Start opens the subscription on a goroutine: wait until both are
	// attached before a test publishes inline to the relay.
	deadline := time.Now().Add(5 * time.Second)
	for {
		relay.mu.Lock()
		subs := len(relay.subs[sessA.Channel()])
		relay.mu.Unlock()
		if subs >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("sessions never subscribed: %d subscribers", subs)
		}
		time.Sleep(time.Millisecond)
	}
	t.Cleanup(func() { sessA.Close(); sessB.Close() })
	if !sessA.Live() || !sessB.Live() {
		t.Fatalf("sessions not live: A=%v B=%v", sessA.Live(), sessB.Live())
	}
	return edA, sessA, edB, sessB, relay
}

// publishStamped delivers one op envelope on channel, stamped with the
// verified author the relay pins for that channel (peerPair stamps each
// session's own): omni always stamps the identity, so a message never
// travels with an empty actor and handleOp's author check always runs.
func publishStamped(t *testing.T, relay *fakeRelay, channel, author string, op json.RawMessage) {
	t.Helper()
	relay.stampAs(channel, author)
	raw, err := json.Marshal(map[string]any{"kind": kindOp, "op": string(op)})
	if err != nil {
		t.Fatalf("marshal message: %v", err)
	}
	if err := relay.deliver(channel, raw); err != nil {
		t.Fatalf("publish: %v", err)
	}
}

// waitFor polls cond until it holds or the deadline hits (delivery is
// async: the fake relay fans out inline, the editor applies on Update).
func waitFor(t *testing.T, ed *editors.Editor, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		ed.Update()
		if serialize(ed) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("tree = %q, want %q: handleOp dropped the delivered op", serialize(ed), want)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestCollabPeerIsViewer pins attribution in live collaboration: each
// session's author id is the signed-in viewer's — never the first human on
// the server's user list, never one shared id — and two sessions with
// different viewers accept each other's ops through handleOp, because every
// message carries a non-empty actor: the real author the server stamped on
// it. Under the retired first-human lookup both clients published as the
// same first user, so each receiver dropped the other's op at the author
// check and collaboration silently did nothing for everyone else.
func TestCollabPeerIsViewer(t *testing.T) {
	edA, sessA, edB, sessB, relay := peerPair(t, "hello")
	if got := sessA.PeerID(); got != "u-a" {
		t.Errorf("A author = %q, want the signed-in viewer u-a", got)
	}
	if got := sessB.PeerID(); got != "u-b" {
		t.Errorf("B author = %q, want the signed-in viewer u-b", got)
	}
	if sessA.PeerID() == sessB.PeerID() {
		t.Fatalf("two people share one author %q: every op but the first user's would drop", sessA.PeerID())
	}

	// A's op, stamped with A's real author, applies on B's tree.
	leafA := editors.LeavesInOrder(edA.Doc)[0]
	opA := &editors.OpInsertText{NodeID: leafA.NodeID(), Offset: 5, Text: "!", AuthorID: sessA.PeerID(), Stamp: 100}
	data, err := editors.MarshalOp(opA)
	if err != nil {
		t.Fatalf("marshal A op: %v", err)
	}
	publishStamped(t, relay, sessA.Channel(), sessA.PeerID(), data)
	waitFor(t, edB, "hello!")

	// B's op, stamped with B's real author, applies on A's tree: the
	// author check passes because the actor is the author — whoever that is.
	leafB := editors.LeavesInOrder(edB.Doc)[0]
	opB := &editors.OpInsertText{NodeID: leafB.NodeID(), Offset: 0, Text: "?", AuthorID: sessB.PeerID(), Stamp: 200}
	dataB, err := editors.MarshalOp(opB)
	if err != nil {
		t.Fatalf("marshal B op: %v", err)
	}
	publishStamped(t, relay, sessB.Channel(), sessB.PeerID(), dataB)
	waitFor(t, edA, "?hello!")
}
