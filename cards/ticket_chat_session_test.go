package cards

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/chatclient"
	"github.com/ricochet2200/glimmer/inputs"
)

// fastTrackIdle compresses the session idle poll to 5 ms for one test, so a
// send that waits for busy to clear does not sit through the patient
// production tick. trackIdleTimeout is left alone. The interval is restored
// when the test ends.
func fastTrackIdle(t *testing.T) {
	t.Helper()
	prev := trackIdleInterval
	trackIdleInterval = 5 * time.Millisecond
	t.Cleanup(func() { trackIdleInterval = prev })
}

// TestFastTrackIdle_RestoresInterval pins that the helper puts the prior
// interval back when the test that used it finishes.
func TestFastTrackIdle_RestoresInterval(t *testing.T) {
	before := trackIdleInterval
	t.Run("uses helper", func(t *testing.T) {
		fastTrackIdle(t)
		if trackIdleInterval != 5*time.Millisecond {
			t.Errorf("interval = %v inside the test, want 5ms", trackIdleInterval)
		}
	})
	if trackIdleInterval != before {
		t.Errorf("interval = %v after the subtest, want %v", trackIdleInterval, before)
	}
}

// fakeSessionBackend is the headless mci session: Open/Send/Stop/Approve/
// Compact record their calls and answer from canned data. No network.
type fakeSessionBackend struct {
	mu sync.Mutex

	sessions []chatclient.Session
	openID   string

	opened    int
	sent      []string
	stopped   []string
	approved  []string
	compacted []string
	filed     []string
}

func (f *fakeSessionBackend) Open(_ context.Context, title, executor, model string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened++
	if f.openID != "" {
		return f.openID, nil
	}
	return "t-sess", nil
}

func (f *fakeSessionBackend) Send(_ context.Context, ticketID, text string, _ []string, _, _ string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, ticketID+":"+text)
	return 1, nil
}

func (f *fakeSessionBackend) Stop(_ context.Context, ticketID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = append(f.stopped, ticketID)
	return nil
}

func (f *fakeSessionBackend) Approve(_ context.Context, ticketID, proposalID string, allow, remember bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.approved = append(f.approved, ticketID+":"+proposalID)
	return nil
}

func (f *fakeSessionBackend) Compact(_ context.Context, ticketID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.compacted = append(f.compacted, ticketID)
	return nil
}

func (f *fakeSessionBackend) File(_ context.Context, ticketID, _, _, _ string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.filed = append(f.filed, ticketID)
	return "task-1", nil
}

func (f *fakeSessionBackend) Commands(_ context.Context) ([]chatclient.CommandOption, error) {
	return []chatclient.CommandOption{{Name: "help", Usage: "/help"}}, nil
}

func (f *fakeSessionBackend) List(_ context.Context, _ bool) ([]chatclient.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sessions, nil
}

func (f *fakeSessionBackend) sentCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

// waitSession pumps the panel until cond holds, failing on timeout.
func waitSession(t *testing.T, p *TicketChatPanel, cond func() bool) {
	t.Helper()
	for i := 0; i < 500 && !cond(); i++ {
		p.Update()
		time.Sleep(10 * time.Millisecond)
	}
	if !cond() {
		t.Fatal("timed out waiting for session flow")
	}
}

// The first send on an unbound panel opens a per-user session, binds its
// thread, and sends through the agent backend — no ticket, no form, no
// configuration. The echo arrives through the subscription (never appended
// locally) and busy clears when the session returns to idle.
func TestTicketChatPanel_SessionOpensOnFirstSend(t *testing.T) {
	fastTrackIdle(t)
	withTheme(t)
	srv := panelGQL(t)
	fake := &fakeSessionBackend{
		sessions: []chatclient.Session{{TicketID: "t-sess", Title: "Chat", State: "idle"}},
	}

	p := NewTicketChatPanel("tcp-sess")
	defer p.Close()
	p.sessionSvc = fake
	p.SetEndpointURL(srv.URL)

	p.routeSend(inputs.ChatSubmission{Text: "hello"})
	waitSession(t, p, func() bool { return fake.sentCount() > 0 })
	waitSession(t, p, func() bool { return !p.Chat().Busy() })

	if fake.opened != 1 {
		t.Errorf("opened %d sessions, want exactly 1", fake.opened)
	}
	if got := fake.sent; len(got) != 1 || got[0] != "t-sess:hello" {
		t.Errorf("sent = %+v, want one send to t-sess", got)
	}
	if got := p.TicketID(); got != "t-sess" {
		t.Errorf("TicketID = %q, want the opened session", got)
	}
	waitSession(t, p, func() bool {
		p.Update()
		return len(p.Chat().Messages()) >= 1
	})
	msgs := p.Chat().Messages()
	if msgs[0].ID != "c-1" {
		t.Errorf("first message = %+v, want the thread comment with no session header", msgs[0])
	}
	for _, m := range p.Chat().Messages() {
		if m.Role == inputs.ChatRoleUser && m.Text == "hello" {
			t.Error("session echo was appended locally — it must arrive through the subscription")
		}
	}
}

// A second send reuses the open session: no second Open.
func TestTicketChatPanel_SessionReusesOpenSession(t *testing.T) {
	fastTrackIdle(t)
	withTheme(t)
	srv := panelGQL(t)
	fake := &fakeSessionBackend{
		sessions: []chatclient.Session{{TicketID: "t-sess", Title: "Chat", State: "idle"}},
	}

	p := NewTicketChatPanel("tcp-reuse")
	defer p.Close()
	p.sessionSvc = fake
	p.SetEndpointURL(srv.URL)

	p.routeSend(inputs.ChatSubmission{Text: "one"})
	waitSession(t, p, func() bool { return fake.sentCount() > 0 })
	waitSession(t, p, func() bool { return !p.Chat().Busy() })

	p.routeSend(inputs.ChatSubmission{Text: "two"})
	waitSession(t, p, func() bool { return fake.sentCount() > 1 })

	if fake.opened != 1 {
		t.Errorf("opened %d sessions for two sends, want exactly 1", fake.opened)
	}
}

// Without a signed-in token and off loopback, the panel says to sign in
// instead of spending an Open that the server would refuse.
func TestTicketChatPanel_SessionNeedsSignIn(t *testing.T) {
	withTheme(t)
	fake := &fakeSessionBackend{}

	p := NewTicketChatPanel("tcp-signin")
	defer p.Close()
	p.sessionSvc = fake
	p.SetEndpointURL("https://example.com/query")

	p.routeSend(inputs.ChatSubmission{Text: "hello"})
	// The sign-in line is the positive event: submitSession returns after
	// appending it, before it would open a session.
	waitPanel(t, func() bool {
		p.Update()
		return transcriptHas(p, inputs.ChatRoleSystem, "Sign in")
	})

	if fake.opened != 0 {
		t.Errorf("opened %d sessions without a token, want none", fake.opened)
	}
	found := false
	for _, m := range p.Chat().Messages() {
		if m.Role == inputs.ChatRoleSystem && strings.Contains(m.Text, "Sign in") {
			found = true
		}
	}
	if !found {
		t.Errorf("transcript = %+v, want a sign-in system line", p.Chat().Messages())
	}
}

// Repointing or closing a busy panel drops the wheel: no tracker is
// left to clear it, and the next send re-arms busy itself.
func TestTicketChatPanel_TeardownClearsStrandedBusy(t *testing.T) {
	withTheme(t)
	p := NewTicketChatPanel("tcp-stranded")
	defer p.Close()
	p.SetTicketID("t-1")
	p.chat.SetBusy(true)

	p.teardown()
	if p.Chat().Busy() {
		t.Error("teardown left busy set with the binding gone and no tracker to clear it")
	}

	p.chat.SetBusy(true)
	p.Close()
	if p.Chat().Busy() {
		t.Error("close left busy set on an unbound panel")
	}
}

// Unbinding clears the transcript: the next send opens a fresh session.
func TestTicketChatPanel_UnbindClearsForFreshSession(t *testing.T) {
	withTheme(t)
	srv := panelGQL(t)
	fake := &fakeSessionBackend{
		sessions: []chatclient.Session{{TicketID: "t-sess", Title: "Chat", State: "idle"}},
	}

	p := NewTicketChatPanel("tcp-newsess")
	defer p.Close()
	p.sessionSvc = fake
	p.SetEndpointURL(srv.URL)

	p.routeSend(inputs.ChatSubmission{Text: "one"})
	waitSession(t, p, func() bool { return fake.sentCount() > 0 })

	p.SetRecordID("")
	if got := p.TicketID(); got != "" {
		t.Errorf("TicketID after unbind = %q, want unbound", got)
	}
	if n := len(p.Chat().Messages()); n != 0 {
		t.Errorf("transcript holds %d messages after unbind, want cleared", n)
	}
	p.routeSend(inputs.ChatSubmission{Text: "two"})
	waitSession(t, p, func() bool { return fake.sentCount() > 1 })
	if fake.opened != 2 {
		t.Errorf("opened %d sessions, want a fresh one after reset", fake.opened)
	}
}

// File as ticket files through the mci.chat.file tool: the server files
// its stored thread, and the transcript announces the new task id.
func TestTicketChatPanel_FileAsTicketUsesTool(t *testing.T) {
	fastTrackIdle(t)
	withTheme(t)
	srv := panelGQL(t)
	fake := &fakeSessionBackend{
		sessions: []chatclient.Session{{TicketID: "t-sess", Title: "Chat", State: "idle"}},
	}

	p := NewTicketChatPanel("tcp-filetool")
	defer p.Close()
	p.sessionSvc = fake
	p.SetEndpointURL(srv.URL)

	p.routeSend(inputs.ChatSubmission{Text: "one"})
	waitSession(t, p, func() bool { return fake.sentCount() > 0 })
	waitSession(t, p, func() bool { return !p.Chat().Busy() })

	p.fileAsTicket()
	waitSession(t, p, func() bool {
		p.Update()
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.filed) > 0 && !p.Chat().Busy()
	})
	// mci posts the filing to the thread; the panel appends no local line
	// of its own (it would show twice once the thread delivers it).
	for _, m := range p.Chat().Messages() {
		if m.Role == inputs.ChatRoleSystem && strings.Contains(m.Text, "task-1") {
			t.Errorf("transcript = %+v, want no local filed-task line", p.Chat().Messages())
		}
	}
}

// A turn that never returns to idle clears busy on timeout instead of
// spinning the wheel forever — e.g. a turn parked on an undecided
// approval keeps its ticket "running" indefinitely.
func TestTicketChatPanel_TrackIdleTimeoutClearsBusy(t *testing.T) {
	withTheme(t)
	fastTrackIdle(t)
	prevTimeout := trackIdleTimeout
	trackIdleTimeout = 30 * time.Millisecond
	t.Cleanup(func() { trackIdleTimeout = prevTimeout })
	fake := &fakeSessionBackend{
		sessions: []chatclient.Session{{TicketID: "t-1", Title: "Chat", State: "running"}},
	}

	p := NewTicketChatPanel("tcp-idletimeout")
	defer p.Close()
	p.sessionSvc = fake
	p.SetTicketID("t-1")
	p.chat.SetBusy(true)
	p.trackIdle("t-1", trackIdleInterval, trackIdleTimeout)
	waitSession(t, p, func() bool { return !p.Chat().Busy() })
	found := false
	for _, m := range p.Chat().Messages() {
		if m.Role == inputs.ChatRoleSystem && strings.Contains(m.Text, "No reply yet") {
			found = true
		}
	}
	if !found {
		t.Errorf("transcript = %+v, want the stuck-turn notice", p.Chat().Messages())
	}
}

// The harness plus menu is live before any binding: Commands stages a
// slash, Compact and File-as-ticket need a session first and say so.
// (The built-in backend offers "New chat" instead — see the builtin
// panel tests.)
func TestTicketChatPanel_PlusMenuLiveWhenUnbound(t *testing.T) {
	withTheme(t)
	p := NewTicketChatPanel("tcp-plus")
	defer p.Close()
	present := true
	p.presenceOverride = &present
	p.backendSel = backendHarness
	p.rewireForBackend()
	p.Update()
	menu := p.Chat().PlusMenu()
	if len(menu) == 0 {
		t.Fatal("unbound panel has an empty plus menu — the button opens nothing")
	}
	var labels []string
	for _, item := range menu {
		labels = append(labels, item.Label)
	}
	for _, want := range []string{"Commands…", "File as ticket"} {
		found := false
		for _, l := range labels {
			if l == want {
				found = true
			}
		}
		if !found {
			t.Errorf("plus menu = %q, want %q", labels, want)
		}
	}
	p.compactSession()
	found := false
	for _, m := range p.Chat().Messages() {
		if m.Role == inputs.ChatRoleSystem && strings.Contains(m.Text, "No session yet") {
			found = true
		}
	}
	if !found {
		t.Errorf("transcript = %+v, want the no-session notice", p.Chat().Messages())
	}
}
