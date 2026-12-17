package cards

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// panelGQL serves the ticket thread queries a panel Connect needs:
// the ticketComments list, the ticketsByID header row, and the groups
// query Post falls back to for attribution.
func panelGQL(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Watch dials this URL for WebSocket upgrades — not GraphQL. Let
		// the handshake fail quietly; the retry loop is what the live app
		// does against a real server.
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__type"):
			_, _ = io.WriteString(w, `{"data":{"__type":{"fields":[{"name":"id"},{"name":"title"},{"name":"description"}]}}}`)
		case strings.Contains(req.Query, "ticketComments") && !strings.Contains(req.Query, "mutation"):
			_, _ = io.WriteString(w, `{"data":{"ticketComments":[{"id":"c-1","body":"first"}]}}`)
		case strings.Contains(req.Query, "ticketsByID"):
			_, _ = io.WriteString(w, `{"data":{"ticketsByID":{"id":"t-1","title":"Crash","description":"On save"}}}`)
		case strings.Contains(req.Query, "groups"):
			_, _ = io.WriteString(w, `{"data":{"groups":[{"id":"g-1"}]}}`)
		case strings.Contains(req.Query, "users"):
			_, _ = io.WriteString(w, `{"data":{"users":[{"id":"u-1","kind":"human"}]}}`)
		case strings.Contains(req.Query, "createTicketComments"):
			_, _ = io.WriteString(w, `{"data":{"createTicketComments":{"id":"c-9"}}}`)
		case strings.Contains(req.Query, "ticketCommentTurns"):
			_, _ = io.WriteString(w, `{"data":{"ticketCommentTurns":[]}}`)
		case strings.Contains(req.Query, "commentDetails"):
			_, _ = io.WriteString(w, `{"data":{"commentDetails":[]}}`)
		default:
			t.Errorf("unexpected query: %s", req.Query)
			_, _ = io.WriteString(w, `{"data":{}}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func withTheme(t *testing.T) {
	t.Helper()
	prev := theme.Active()
	useLightTheme()
	t.Cleanup(func() { restoreTheme(prev) })
}

// The theme fixture. theme.SetTheme walks every live theme-change hook, and
// the committed real pages rendered for thumbnails stay subscribed for the
// life of the test binary, so each SetTheme costs milliseconds and a pair
// per test dominated the package's run time. The tests therefore share one
// Light theme and only call SetTheme when the active theme is not already
// the one they want; restoring the process's untouched initial theme leaves
// Light active instead of walking the hooks again.
var (
	testLightTheme = sync.OnceValue(themes.Light)
	// pristineTheme is the theme no test has set yet.
	pristineTheme = theme.Active()
)

// useLightTheme makes the shared Light theme active (a no-op when it
// already is).
func useLightTheme() {
	if l := testLightTheme(); theme.Active() != l {
		theme.SetTheme(l)
	}
}

// restoreTheme puts back the theme a test found. The untouched initial
// theme is not restored (Light stays active, see above); any other prev is.
func restoreTheme(prev *theme.Theme) {
	if prev == pristineTheme {
		useLightTheme()
		return
	}
	if theme.Active() != prev {
		theme.SetTheme(prev)
	}
}

// settle pumps for at most 30 ms so a goroutine that would wrongly act has a
// moment to do so before a "nothing happened" assertion. It is only for
// assertions with no positive event to wait on (no goroutine ever calls X);
// each call site says why no signal exists. Where a completion exists, wait
// on that instead.
func settle(t *testing.T, pump func()) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Millisecond)
	for time.Now().Before(deadline) {
		pump()
		time.Sleep(2 * time.Millisecond)
	}
	pump()
}

func waitPanel(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 500 && !cond(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !cond() {
		t.Fatal("timed out waiting for panel background flow")
	}
}

// TestTicketChatPanel_ConnectBindsThread binds like a host does and
// Connects: comments stream into the transcript under a header built from
// the live ticket record.
func TestTicketChatPanel_ConnectBindsThread(t *testing.T) {
	withTheme(t)
	srv := panelGQL(t)

	p := NewTicketChatPanel("tcp")
	p.SetEndpointURL(srv.URL)
	p.SetTicketID("t-1")
	p.Connect()
	defer p.Close()

	waitPanel(t, func() bool {
		p.Update()
		return len(p.Chat().Messages()) >= 2
	})
	msgs := p.Chat().Messages()
	if msgs[0].ID != "ticket:t-1" || !strings.Contains(msgs[0].Text, "Crash") {
		t.Errorf("header = %+v, want live ticket record", msgs[0])
	}
	if msgs[1].ID != "c-1" || msgs[1].Text != "first" {
		t.Errorf("comment = %+v", msgs[1])
	}
}

// TestTicketChatPanel_HeaderWithoutDescriptionColumn proves Connect
// against a server whose Tickets type predates the description column
// still binds: the header carries the title and the comments stream,
// instead of the whole header query failing on one unknown field.
func TestTicketChatPanel_HeaderWithoutDescriptionColumn(t *testing.T) {
	withTheme(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusUpgradeRequired)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "__type"):
			_, _ = io.WriteString(w, `{"data":{"__type":{"fields":[{"name":"id"},{"name":"title"}]}}}`)
		case strings.Contains(req.Query, "ticketComments") && !strings.Contains(req.Query, "mutation"):
			_, _ = io.WriteString(w, `{"data":{"ticketComments":[{"id":"c-1","body":"first"}]}}`)
		case strings.Contains(req.Query, "ticketsByID"):
			if strings.Contains(req.Query, "description") {
				_, _ = io.WriteString(w, `{"data":null,"errors":[{"message":"Cannot query field \"description\" on type \"Tickets\"."}]}`)
				return
			}
			_, _ = io.WriteString(w, `{"data":{"ticketsByID":{"id":"t-1","title":"Crash"}}}`)
		case strings.Contains(req.Query, "groups"):
			_, _ = io.WriteString(w, `{"data":{"groups":[{"id":"g-1"}]}}`)
		case strings.Contains(req.Query, "users"):
			_, _ = io.WriteString(w, `{"data":{"users":[{"id":"u-1","kind":"human"}]}}`)
		case strings.Contains(req.Query, "ticketCommentTurns"):
			_, _ = io.WriteString(w, `{"data":{"ticketCommentTurns":[]}}`)
		case strings.Contains(req.Query, "commentDetails"):
			_, _ = io.WriteString(w, `{"data":{"commentDetails":[]}}`)
		default:
			t.Errorf("unexpected query: %s", req.Query)
			_, _ = io.WriteString(w, `{"data":{}}`)
		}
	}))
	t.Cleanup(srv.Close)

	p := NewTicketChatPanel("tcp-nodesc")
	p.SetEndpointURL(srv.URL)
	p.SetTicketID("t-1")
	p.Connect()
	defer p.Close()

	waitPanel(t, func() bool {
		p.Update()
		return len(p.Chat().Messages()) >= 2
	})
	msgs := p.Chat().Messages()
	if msgs[0].ID != "ticket:t-1" || !strings.Contains(msgs[0].Text, "Crash") {
		t.Errorf("header = %+v, want the title-only record", msgs[0])
	}
	if msgs[1].ID != "c-1" || msgs[1].Text != "first" {
		t.Errorf("comment = %+v", msgs[1])
	}
}

// TestTicketChatPanel_BlankTicketLeavesHint proves binding without a ticket
// unbinds instead of querying: no thread, a neutral placeholder, and no
// form anywhere. Typing from here opens a session (covered by the session
// tests), it never asks for configuration.
func TestTicketChatPanel_BlankTicketLeavesHint(t *testing.T) {
	withTheme(t)
	p := NewTicketChatPanel("tcp")
	p.SetRecordID("")

	if n := len(p.Chat().Messages()); n != 0 {
		t.Errorf("unbound panel transcript has %d messages, want none", n)
	}
	if got := p.Chat().Placeholder(); strings.Contains(got, "ticket") {
		t.Errorf("placeholder = %q, want no ticket ask on an unbound panel", got)
	}
	for _, kid := range p.Base().Children() {
		switch kid.(type) {
		case *inputs.TextInput, *inputs.Button, *inputs.Accordion:
			t.Errorf("panel exposes a form child %T — binding is API-only, never a form", kid)
		}
	}
}

// TestTicketChatPanel_ReconnectReplacesSource connects twice: the second
// Connect tears down the first binding, so the transcript never
// double-feeds and exactly one source is live.
func TestTicketChatPanel_ReconnectReplacesSource(t *testing.T) {
	withTheme(t)
	srv := panelGQL(t)

	p := NewTicketChatPanel("tcp")
	p.SetEndpointURL(srv.URL)
	p.SetTicketID("t-1")
	p.Connect()
	defer p.Close()
	first := p.src
	p.Connect()
	if p.src == first {
		t.Error("reconnect kept the old source — teardown did not replace it")
	}
	waitPanel(t, func() bool {
		p.Update()
		return len(p.Chat().Messages()) >= 2
	})
	if n := len(p.Chat().Messages()); n != 2 {
		t.Errorf("transcript has %d messages after reconnect, want header + 1 (no double-feed)", n)
	}
}

// TestTicketChatPanel_ChildIDs proves the panel's tree is declared in
// Build: exactly one hosted chat child, id "<panel>.chat", wired to Chat().
func TestTicketChatPanel_ChildIDs(t *testing.T) {
	withTheme(t)
	p := NewTicketChatPanel("tcp-ids")
	defer p.Close()

	kids := p.Base().Children()
	if len(kids) != 1 {
		t.Fatalf("panel has %d children, want 1 (the hosted chat)", len(kids))
	}
	if got := kids[0].ID(); got != "tcp-ids.chat" {
		t.Errorf("child id = %q, want %q", got, "tcp-ids.chat")
	}
	if p.Chat() == nil {
		t.Fatal("panel hosts no chat")
	}
	if p.Chat() != kids[0] {
		t.Error("Chat() is not the declared child")
	}
	if found, ok := core.FindByID(p, "tcp-ids.chat").(*inputs.Chat); !ok || found != p.Chat() {
		t.Error("FindByID(tcp-ids.chat) does not resolve to the hosted chat")
	}
}

// TestTicketChatPanelMountsTicketsAccessory pins the ticket picker's mount
// point: NewTicketChatPanel sets it on the chat's accessory slot in code,
// not in Build(), so the designer never has to model the slot's widget.
func TestTicketChatPanelMountsTicketsAccessory(t *testing.T) {
	withTheme(t)
	p := NewTicketChatPanel("p")
	defer p.Close()

	chat, ok := core.FindByID(p, p.ID()+".chat").(*inputs.Chat)
	if !ok {
		t.Fatalf("no chat found by id %q", p.ID()+".chat")
	}
	acc, ok := chat.ComposerAccessory().(*ChatTickets)
	if !ok {
		t.Fatalf("composer accessory is %T, want *ChatTickets", chat.ComposerAccessory())
	}
	if acc.ID() != p.tickets.ID() {
		t.Errorf("accessory id = %q, want %q", acc.ID(), p.tickets.ID())
	}
}

// TestTicketChatPanel_SettersRoundTrip pins the host-facing API the
// designer and tests drive: plain setters, no inputs to poke.
func TestTicketChatPanel_SettersRoundTrip(t *testing.T) {
	withTheme(t)
	p := NewTicketChatPanel("tcp")
	defer p.Close()
	p.SetEndpointURL("http://host/query")
	p.SetAPIToken("sekret")
	p.SetTicketID("t-9")
	if got := p.EndpointURL(); got != "http://host/query" {
		t.Errorf("EndpointURL = %q", got)
	}
	if got := p.TicketID(); got != "t-9" {
		t.Errorf("TicketID = %q", got)
	}
	p.SetRecordID("t-10")
	if got := p.TicketID(); got != "t-10" {
		t.Errorf("TicketID after SetRecordID = %q, want t-10", got)
	}
	if p.Chat() == nil {
		t.Error("panel hosts no chat")
	}
}
