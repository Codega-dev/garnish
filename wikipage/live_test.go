package wikipage

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/collab"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
)

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// A dropped connection says so when it lasts, and everything is read again when
// it is back, since what happened meanwhile was announced to nobody here.
func TestReconnect(t *testing.T) {
	if testing.Short() {
		t.Skip("waits out the reconnect pause; TestOthersSavesReachOpenPages covers the events under -short")
	}
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	r.until("the subscription", func() bool { return r.srv.Subs.Open() == 1 && r.p.live.was })
	r.srv.Subs.Drop(true)
	r.srv.With(func() { r.srv.Pages["d1"]["about.md"] = doc("About us", "Changed unseen.") })
	r.until("the word about it", func() bool { return strings.Contains(r.text("wiki-status"), "Connection lost") })
	contains(t, "text", r.ed().Source(), "Who we are.")
	r.srv.Subs.Drop(false)
	deadline := time.Now().Add(30 * time.Second)
	for !strings.Contains(r.ed().Source(), "Changed unseen.") && time.Now().Before(deadline) {
		r.quiet(20 * time.Millisecond)
	}
	contains(t, "text", r.ed().Source(), "Changed unseen.")
	if strings.Contains(r.text("wiki-status"), "Connection lost") {
		t.Error("the bar still says the connection is lost")
	}
}

// Another server or person: nothing of the old one stays.
func TestRetarget(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.until("the subscription", func() bool { return r.srv.Subs.Open() == 1 })
	other := wikifake.New(map[string]string{"_index.md": doc("Other wiki", "Hello."), "only.md": doc("Only here", "x")})
	defer other.Close()
	other.With(func() {
		other.Access = map[string]any{"read": true, "edit": false, "publish": false}
		other.Drafts = map[string]*wikifake.Draft{}
	})
	r.p.Retarget(Binding{Endpoint: other.Endpoint(), Token: wikifake.Token, Viewer: Viewer{ID: "u2"}})
	r.until("the other wiki", func() bool { return r.p.active == "/_index.md" && strings.Contains(r.ed().Source(), "Hello.") })
	r.until("its rights and drafts", func() bool { return r.p.accessIn && r.p.draftsIn })
	if r.p.ref != "" || r.p.access.Edit || len(r.p.drafts) != 0 {
		t.Errorf("ref %q, access %+v, drafts %v", r.p.ref, r.p.access, r.p.drafts)
	}
	r.until("the subscriptions to move", func() bool { return r.srv.Subs.Open() == 0 && other.Subs.Open() == 1 })
	n := len(r.srv.Requests("tree"))
	other.Put("", "only.md", doc("Only here", "y"))
	r.quiet(100 * time.Millisecond)
	if len(r.srv.Requests("tree")) != n {
		t.Error("the old server is still asked")
	}
	fe := r.p.docs.Explorer()
	r.until("the explorer", func() bool { return len(fe.VisibleNodes()) == 2 && fe.VisibleNodes()[1].Label == "Only here" })
}

// A new token for the same person keeps the tabs and what was typed in them.
func TestANewTokenKeepsTheTabs(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.typeText("mine ")
	b := r.p.bind
	r.p.Retarget(b)
	contains(t, "text", r.ed().Source(), "mine ")
	r.p.SaveAll()
	r.until("the save", func() bool { return !r.p.HasUnsavedChanges() })
}

// memRelay is a co-editing relay in memory that stamps who published.
type memRelay struct {
	mu   *sync.Mutex
	subs map[string][]func(collab.Event)
	who  string
}

func (m memRelay) Publish(_ context.Context, channel string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	m.mu.Lock()
	to := append([]func(collab.Event){}, m.subs[channel]...)
	m.mu.Unlock()
	for _, fn := range to {
		fn(collab.Event{Channel: channel, Payload: raw, Actor: m.who})
	}
	return nil
}

func (m memRelay) Watch(ctx context.Context, channel string, onEvent func(collab.Event), onConnect func(), _ func()) error {
	m.mu.Lock()
	m.subs[channel] = append(m.subs[channel], onEvent)
	m.mu.Unlock()
	onConnect()
	<-ctx.Done()
	return nil
}

func (m memRelay) watchers(channel string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.subs[channel])
}

func (m memRelay) channels() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for c := range m.subs {
		out = append(out, c)
	}
	return out
}

// A reader co-edits nothing, in a draft either.
func TestReadersOpenNoCoEditing(t *testing.T) {
	relay := memRelay{mu: &sync.Mutex{}, subs: map[string][]func(collab.Event){}, who: "u1"}
	r := open(t, setup{bind: func(b *Binding) { b.Relay = relay }, srv: func(s *wikifake.Server) {
		s.Access = map[string]any{"read": true, "edit": false, "publish": false}
	}})
	r.draft("d1")
	r.page("/about.md")
	r.quiet(100 * time.Millisecond)
	if got := relay.channels(); len(got) != 0 {
		t.Errorf("channels = %q", got)
	}
}

// Two people in one draft: typing travels, and when one saves the other neither
// loses text nor hears of a stranger's change, and can save next.
func TestCoEditingADraft(t *testing.T) {
	relay := memRelay{mu: &sync.Mutex{}, subs: map[string][]func(collab.Event){}, who: "u1"}
	a := open(t, setup{bind: func(b *Binding) { b.Relay = relay }})
	a.page("/about.md")
	a.quiet(50 * time.Millisecond)
	if got := relay.channels(); len(got) != 0 {
		t.Fatalf("co-editing on the published pages: %q", got)
	}
	a.draft("d1")
	a.until("the page in the draft", func() bool { return a.p.active == "/about.md" })

	other := relay
	other.who = "u2"
	p := New(Options{})
	p.Wire(Binding{Endpoint: a.srv.Endpoint(), Token: wikifake.Token, Viewer: Viewer{ID: "u2"}, Relay: other})
	defer core.FireUnmount(p)
	defer func() { p.docs.CloseAllEditors() }()
	both := func(what string, cond func() bool) {
		t.Helper()
		a.until(what, func() bool {
			p.Update()
			p.docs.Update()
			if fe := p.docs.Explorer(); fe != nil {
				fe.Update()
			}
			for _, f := range p.docs.OpenPaths() {
				p.docs.EditorAt(f).Update()
			}
			return cond()
		})
	}
	both("the second person's rights", func() bool { return p.accessIn && p.draftsIn })
	p.OpenDraft("d1")
	both("the draft", func() bool { return p.ref == "d1" && p.active != "" })
	p.openPath("/about.md", "")
	both("both on the page", func() bool {
		return p.active == "/about.md" && relay.watchers(collab.ChannelName("doc.wiki.d1/about.md")) == 2
	})
	a.typeText("One. ")
	both("the text to travel", func() bool { return strings.Contains(p.docs.EditorAt("/about.md").Source(), "One. Who we are.") })
	a.p.SaveAll()
	both("the save on both sides", func() bool { return !a.p.HasUnsavedChanges() && !p.HasUnsavedChanges() })
	if n := p.notice(); n != nil {
		t.Errorf("the second person hears %q", n.text)
	}
	ed := p.docs.EditorAt("/about.md")
	if ed.Author != "u2" {
		t.Errorf("author = %q, want the signed-in person", ed.Author)
	}
	p.docs.SavePath("/about.md")
	both("nothing to refuse", func() bool { return len(p.saving) == 0 })
	if p.notice() != nil {
		t.Errorf("the second save was refused: %q", p.notice().text)
	}
}

// The server announces a save before it answers it. That event counts as the news
// of the save, and does not leave the page waiting for another.
func TestTheEventComesBeforeTheAnswer(t *testing.T) {
	was := newsAfter
	newsAfter = 100 * time.Millisecond
	t.Cleanup(func() { newsAfter = was })
	r := open(t, setup{})
	r.draft("d1")
	r.until("the events", func() bool { return r.p.live.was })
	answer := make(chan struct{})
	r.srv.With(func() {
		r.srv.Hold = func(op string, _ map[string]any) {
			if op == "save_many" {
				<-answer
			}
		}
	})
	heard := r.p.live.heard
	r.typeText("one ")
	r.p.SaveAll()
	r.until("the event", func() bool { return r.p.live.heard > heard })
	close(answer)
	r.until("the answer", func() bool { return !r.p.HasUnsavedChanges() })
	r.quiet(300 * time.Millisecond)
	if !r.p.live.on() {
		t.Errorf("the bar says %q", r.text("wiki-status"))
	}
}

func newMemRelay(who string) memRelay {
	return memRelay{mu: &sync.Mutex{}, subs: map[string][]func(collab.Event){}, who: who}
}

// groupRelay is a memRelay with groups.
type groupRelay struct {
	memRelay
	group string
}

func (g groupRelay) ForGroup(id string) collab.Relay { g.group = id; return g }

func (g groupRelay) Watch(ctx context.Context, channel string, onEvent func(collab.Event), onConnect, onDisconnect func()) error {
	return g.memRelay.Watch(ctx, "for "+g.group+": "+channel, onEvent, onConnect, onDisconnect)
}
