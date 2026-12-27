package collab

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"context"

	"example.com/garnish/internal/testwait"
	"github.com/ricochet2200/glimmer/editors"
)

// refusable is a session over relay whose OnRefused is counted.
func refusable(t *testing.T, relay Relay, who string) (*editors.Editor, *Session, *atomic.Int32) {
	t.Helper()
	ed := editors.NewEditorFromSource(who, "hello", editors.MarkdownFlavor{})
	log := editors.NewMergeOpLog(ed.Doc)
	ed.OpLog = log
	told := &atomic.Int32{}
	fl := editors.MarkdownFlavor{}
	s := New(Config{DocID: "n.md", Editor: ed, Log: log, Relay: relay, PeerID: who, Flavor: fl, ResolveEmbed: fl.EmbedFactory,
		AllowUnstampedPeers: true, OnRefused: func() { told.Add(1) }})
	s.Start(context.Background())
	t.Cleanup(func() { s.Close(); ed.Close() })
	return ed, s, told
}

// The server refuses the channel: the session was never live, asks once, tells
// once, and publishes nothing, while the editor works on.
func TestRefusedSubscriptionEditsAlone(t *testing.T) {
	relay := newFakeRelay("")
	relay.refuse = fmt.Errorf("%w: not authorized to subscribe channel:doc.*", ErrRefused)
	ed, s, told := refusable(t, relay, "uA")
	if s.Live() {
		t.Error("live before the server has answered")
	}
	until(t, "the word about it", func() bool { return told.Load() == 1 }, ed)
	insertAt(t, ed, 5, "!")
	s.OnSaved([]byte("hello!"))
	insertAt(t, ed, 0, "?")
	testwait.StaysDo(t, 100*time.Millisecond, "", ed.Update, func() bool { return true })
	if !s.Refused() || s.Live() || relay.watched != 1 || relay.publishedCount() != 0 || told.Load() != 1 {
		t.Errorf("refused %v, live %v, asked %d times, published %d, told %d times", s.Refused(), s.Live(), relay.watched, relay.publishedCount(), told.Load())
	}
	if got := serialize(ed); got != "?hello!" {
		t.Errorf("text = %q", got)
	}
}

// Hearing is allowed and publishing is not: as good as refused.
func TestRefusedPublishEditsAlone(t *testing.T) {
	relay := newFakeRelay("")
	relay.refusePublish = fmt.Errorf("%w: not authorized to write channel:doc.*", ErrRefused)
	ed, s, told := refusable(t, relay, "uA")
	insertAt(t, ed, 5, "!")
	until(t, "the word about it", func() bool { return told.Load() == 1 }, ed)
	if s.Live() || !s.Refused() {
		t.Error("the session goes on")
	}
}

// What is typed before the server has accepted, and while the connection is
// gone, reaches the others when it is there.
func TestEditsWaitForTheConnection(t *testing.T) {
	relay := newFakeRelay("")
	edB, sB, _ := refusable(t, relay, "uB")
	testwait.Until(t, 5*time.Second, "B to be live", sB.Live)
	gate := make(chan struct{})
	edA, sA, _ := refusable(t, &lateRelay{relay, gate}, "uA")
	insertAt(t, edA, 5, "!")
	if sA.Live() {
		t.Fatal("live before the server has accepted")
	}
	close(gate)
	if got := settle(t, edA, edB); got != "hello!" {
		t.Fatalf("both hold %q", got)
	}
	relay.mu.Lock()
	relay.refusePublish = fmt.Errorf("connection reset") // a drop, not a refusal
	relay.mu.Unlock()
	insertAt(t, edA, 0, "?")
	testwait.Until(t, 5*time.Second, "the publish to fail", func() bool { sA.mu.Lock(); defer sA.mu.Unlock(); return len(sA.out.ops) > 0 })
	relay.mu.Lock()
	relay.refusePublish = nil
	relay.mu.Unlock()
	relay.drop(sA.Channel())
	relay.reconnect(sA.Channel())
	if got := settle(t, edA, edB); got != "?hello!" {
		t.Fatalf("after the drop both hold %q", got)
	}
	if sA.Refused() || !sA.Live() {
		t.Error("a drop was taken for a refusal")
	}
}

// lateRelay accepts a subscription when gate opens.
type lateRelay struct {
	*fakeRelay
	gate chan struct{}
}

func (l *lateRelay) Watch(ctx context.Context, channel string, onEvent func(Event), onConnect func(), onDisconnect func()) error {
	<-l.gate
	return l.fakeRelay.Watch(ctx, channel, onEvent, onConnect, onDisconnect)
}
