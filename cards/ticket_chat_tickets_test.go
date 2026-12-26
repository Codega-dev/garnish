package cards

import (
	"context"
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/chattickets"
	"example.com/garnish/app/ticketchat"
	"example.com/omni/omnichat"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// stripExec answers the ticket loader's queries for the tickets in rows,
// counting every id query; gate, when set, holds each id query until it
// is closed, so a test can act while a load is in flight.
type stripExec struct {
	mu      sync.Mutex
	state   string // stateId every ticket carries
	loads   int
	gate    chan struct{}
	started chan struct{}
}

func newStripExec() *stripExec { return &stripExec{state: "s-run"} }

func (f *stripExec) setState(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state = s
}

func (f *stripExec) loadCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.loads
}

func (f *stripExec) Execute(_ context.Context, doc string, vars map[string]any) (json.RawMessage, error) {
	switch {
	case strings.Contains(doc, "tickets(filter: {id:"):
		f.mu.Lock()
		f.loads++
		gate, started, state := f.gate, f.started, f.state
		f.mu.Unlock()
		if started != nil {
			started <- struct{}{}
		}
		if gate != nil {
			<-gate
		}
		ids, _ := vars["ids"].([]string)
		var rows []string
		for _, id := range ids {
			rows = append(rows, `{"id":"`+id+`","kind":"tasks","title":"Ticket `+id+`","stateId":"`+state+`","createdAt":"2026-11-20T10:00:00Z"}`)
		}
		return json.RawMessage(`{"tickets":[` + strings.Join(rows, ",") + `]}`), nil
	case strings.Contains(doc, "tickets(filter: {parentId:"):
		return json.RawMessage(`{"tickets":[]}`), nil
	case strings.Contains(doc, "workflowStates"):
		return json.RawMessage(`{"workflowStates":[
			{"id":"s-run","name":"running","category":"IN_PROGRESS"},
			{"id":"s-done","name":"done","category":"DONE"}]}`), nil
	case strings.Contains(doc, "planNumber"), strings.Contains(doc, "epicNumber"):
		return json.RawMessage(`{"tasks":[]}`), nil
	}
	return json.RawMessage(`{}`), nil
}

// filingChunk is a built-in chunk whose tool row filed id.
func filingChunk(id string) inputs.ChatChunk {
	return inputs.ChatChunk{Text: "filed it", Rows: []inputs.ChatMessage{{
		ID: "tool-" + id, Role: inputs.ChatRoleTool, Text: "mutate",
		Meta: map[string]string{"status": "done", chattickets.MetaFiled: id},
	}}}
}

// stripPanel is a built-in panel whose service sinks chunks and whose
// ticket loader answers from exec.
func stripPanel(t *testing.T, id string, exec *stripExec, chunks ...inputs.ChatChunk) *TicketChatPanel {
	t.Helper()
	p := builtinPanel(t, id, false, builtinModelsFn("m1"), &fakeBuiltinService{chunks: chunks})
	p.ticketsExec = exec
	return p
}

// stripShows waits until the panel's strip shows want tickets.
func stripShows(t *testing.T, p *TicketChatPanel, want int) {
	t.Helper()
	waitBuiltin(t, p, func() bool {
		return p.Tickets().IsVisible() && p.Tickets().Tickets().Count() == want
	})
}

// The key omnichat stamps on a mutate tool row, live and stored, is the one
// the strip reads (chattickets.MetaFiled): the loop that wrote it moved
// from garnish to omnichat, and the strip must keep seeing its rows. The
// live and stored paths are exercised end to end below; here the key
// itself is pinned.
func TestOmnichatFiledKeyIsTheStripsKey(t *testing.T) {
	if omnichat.MetaFiled != chattickets.MetaFiled {
		t.Fatalf("omnichat.MetaFiled = %q, chattickets.MetaFiled = %q, want the same key", omnichat.MetaFiled, chattickets.MetaFiled)
	}
	msg := inputs.ChatMessage{Meta: map[string]string{omnichat.MetaFiled: "tk-1,tk-2"}}
	if got := transcriptFiledIDs([]inputs.ChatMessage{msg}); strings.Join(got, ",") != "tk-1,tk-2" {
		t.Fatalf("transcriptFiledIDs = %q, want tk-1,tk-2", got)
	}
	if !chunkFiles(inputs.ChatChunk{Rows: []inputs.ChatMessage{msg}}) {
		t.Fatal("chunkFiles = false for a chunk carrying omnichat's filed key")
	}
}

// A live mutate result parses only create… fields' ids (lists
// included, duplicates collapsed) and stamps them on the tool row;
// update… fields file nothing (main's filed.go create-only rule,
// carried in chatbackend.FiledTools over omnichat's all-fields key).
func TestTicketChatPanel_LiveMutateRowCarriesFiledKey(t *testing.T) {
	withTheme(t)
	f := newFakeV1(t)
	f.mcpTools = []fakeMCPTool{{Name: "mutate", Result: `{"data":{"createTasks":[{"id":"tk-a"},{"id":"tk-b"}],"createPlans":{"id":"tk-a"},"updateTasks":{"id":"tk-no"}}}`}}
	f.scripts = []fakeCompletion{
		{tool: "mutate", toolID: "call-m", toolArgs: `{}`},
		{text: "filed it"},
	}
	p := fakeV1Panel(t, "tcp-strip-key", f)
	composerSend(t, p, "file a ticket")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleApproval, "mutate") })
	approvePending(t, p)
	waitBuiltin(t, p, func() bool {
		for _, m := range p.Chat().Messages() {
			if m.Role == inputs.ChatRoleTool && m.Meta != nil && m.Meta[chattickets.MetaFiled] == "tk-a,tk-b" {
				return true
			}
		}
		return false
	})
}

// A stored mutate row carries the same key when its session loads.
func TestTicketChatPanel_StoredMutateRowCarriesFiledKey(t *testing.T) {
	withTheme(t)
	f := newFakeV1(t)
	f.stored = fakeStored{
		ID: "sess-key",
		Comments: []fakeComment{
			{ID: "c1", Body: "file one", CreatedAt: "2026-11-20T10:00:00Z"},
			{ID: "c2", Body: "filed", CreatedAt: "2026-11-20T10:01:00Z"},
		},
		Turns: []fakeTurn{
			{ID: "t1", CommentID: "c1", Turn: 1, Role: "user", Status: "done"},
			{ID: "t2", CommentID: "c2", Turn: 2, Role: "assistant", Status: "done",
				ToolCalls: `[{"id":"call-m","type":"function","function":{"name":"mutate","arguments":"{}"}}]`},
			{ID: "t3", CommentID: "c2", Turn: 3, Role: "tool", Status: "done",
				ToolCallID: "call-m", ToolName: "mutate",
				ToolOutput:  `{"data":{"createTasks":{"id":"tk-stored"}}}`,
				ToolOutcome: "ok"},
		},
	}
	p := fakeV1Panel(t, "tcp-strip-stored-key", f)
	p.OpenBuiltinSession("sess-key")
	waitBuiltin(t, p, func() bool {
		for _, m := range p.Chat().Messages() {
			if m.Role == inputs.ChatRoleTool && m.Meta != nil && m.Meta[chattickets.MetaFiled] == "tk-stored" {
				return true
			}
		}
		return false
	})
}

// A live mutate tool row fills the strip from Meta["filed"].
func TestTicketChatPanel_LiveMutateFillsStrip(t *testing.T) {
	withTheme(t)
	f := newFakeV1(t)
	f.mcpTools = []fakeMCPTool{{Name: "mutate", Result: `{"data":{"createTasks":{"id":"tk-live"}}}`}}
	f.scripts = []fakeCompletion{
		{tool: "mutate", toolID: "call-m", toolArgs: `{}`},
		{text: "filed it"},
	}
	p := fakeV1Panel(t, "tcp-strip-live", f)
	p.ticketsExec = newStripExec()
	composerSend(t, p, "file a ticket")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleApproval, "mutate") })
	approvePending(t, p)
	stripShows(t, p, 1)
	if _, ok := p.Tickets().Tickets().ByID("tk-live"); !ok {
		t.Fatalf("strip = %+v, want tk-live from the live mutate row", p.Tickets().Tickets())
	}
}

func TestTicketChatPanel_BuiltinTurnShowsFiledTicket(t *testing.T) {
	withTheme(t)
	exec := newStripExec()
	p := stripPanel(t, "tcp-strip-filed", exec, filingChunk("tk-1"))
	if p.Chat().ComposerAccessory() != core.Widget(p.Tickets()) {
		t.Fatal("strip is not docked in the chat's composer accessory")
	}
	composerSend(t, p, "file a ticket")
	stripShows(t, p, 1)
	if _, ok := p.Tickets().Tickets().ByID("tk-1"); !ok {
		t.Fatalf("strip = %+v, want tk-1", p.Tickets().Tickets())
	}

	// A turn that files nothing leaves the strip hidden and loads nothing.
	quiet := newStripExec()
	q := stripPanel(t, "tcp-strip-quiet", quiet, inputs.ChatChunk{Text: "just talk"})
	composerSend(t, q, "hello")
	waitBuiltin(t, q, func() bool { return transcriptHas(q, inputs.ChatRoleAssistant, "just talk") && !q.Chat().Busy() })
	testwait.StaysDo(t, 100*time.Millisecond, "a quiet turn not to open tickets or query", q.Update, func() bool {
		return !q.Tickets().IsVisible() && quiet.loadCount() == 0
	})
	if q.Tickets().IsVisible() || quiet.loadCount() != 0 {
		t.Fatalf("quiet turn: visible=%v loads=%d, want hidden and no query", q.Tickets().IsVisible(), quiet.loadCount())
	}
}

// filedGQL is panelGQL whose comment's details carry mci's filed column.
func filedGQL(t *testing.T) *httptest.Server {
	t.Helper()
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
			_, _ = io.WriteString(w, `{"data":{"__type":{"fields":[{"name":"id"},{"name":"title"},{"name":"description"}]}}}`)
		case strings.Contains(req.Query, "ticketComments"):
			_, _ = io.WriteString(w, `{"data":{"ticketComments":[{"id":"c-1","body":"Filed it."}]}}`)
		case strings.Contains(req.Query, "ticketsByID"):
			_, _ = io.WriteString(w, `{"data":{"ticketsByID":{"id":"t-1","title":"Chat","description":""}}}`)
		case strings.Contains(req.Query, "commentDetails"):
			_, _ = io.WriteString(w, `{"data":{"commentDetails":[{"commentId":"c-1","role":"assistant","filed":"tk-h"}]}}`)
		default:
			_, _ = io.WriteString(w, `{"data":{}}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestTicketChatPanel_HarnessRowShowsFiledTicket(t *testing.T) {
	withTheme(t)
	exec := newStripExec()
	p := NewTicketChatPanel("tcp-strip-harness")
	defer p.Close()
	p.ticketsExec = exec
	p.SetEndpointURL(filedGQL(t).URL)
	p.SetTicketID("t-1")
	p.Connect()
	stripShows(t, p, 1)
	if _, ok := p.Tickets().Tickets().ByID("tk-h"); !ok {
		t.Fatalf("strip = %+v, want the harness row's tk-h", p.Tickets().Tickets())
	}
}

func TestTicketChatPanel_StoredSessionShowsFiledTicket(t *testing.T) {
	withTheme(t)
	f := newFakeV1(t)
	f.stored = fakeStored{
		ID: "sess-9",
		Comments: []fakeComment{
			{ID: "c1", Body: "file one", CreatedAt: "2026-11-20T10:00:00Z"},
			{ID: "c2", Body: "filed", CreatedAt: "2026-11-20T10:01:00Z"},
		},
		Turns: []fakeTurn{
			{ID: "t1", CommentID: "c1", Turn: 1, Role: "user", Status: "done"},
			{ID: "t2", CommentID: "c2", Turn: 2, Role: "assistant", Status: "done",
				ToolCalls: `[{"id":"call-m","type":"function","function":{"name":"mutate","arguments":"{}"}}]`},
			{ID: "t3", CommentID: "c2", Turn: 3, Role: "tool", Status: "done",
				ToolCallID: "call-m", ToolName: "mutate",
				ToolOutput:  `{"data":{"createTasks":{"id":"tk-s"}}}`,
				ToolOutcome: "ok"},
		},
	}
	p := fakeV1Panel(t, "tcp-strip-stored", f)
	p.ticketsExec = newStripExec()
	p.OpenBuiltinSession("sess-9")
	stripShows(t, p, 1)
	if _, ok := p.Tickets().Tickets().ByID("tk-s"); !ok {
		t.Fatalf("strip = %+v, want the stored session's tk-s", p.Tickets().Tickets())
	}
}

func TestTicketChatPanel_NewChatEmptiesStrip(t *testing.T) {
	withTheme(t)
	p := stripPanel(t, "tcp-strip-new", newStripExec(), filingChunk("tk-1"))
	composerSend(t, p, "file a ticket")
	stripShows(t, p, 1)
	p.newBuiltinChat()
	if p.Tickets().IsVisible() || p.Tickets().Tickets().Count() != 0 {
		t.Fatalf("after New chat: visible=%v count=%d, want empty and hidden",
			p.Tickets().IsVisible(), p.Tickets().Tickets().Count())
	}
}

func TestTicketChatPanel_PollRepaintsOnlyOnChange(t *testing.T) {
	withTheme(t)
	exec := newStripExec()
	p := stripPanel(t, "tcp-strip-poll", exec, filingChunk("tk-1"))
	composerSend(t, p, "file a ticket")
	stripShows(t, p, 1)
	waitBuiltin(t, p, func() bool { return !p.Chat().Busy() && !p.ticketsLoading })
	root := p.Tickets().list.Root()

	// Nothing due: frames load nothing.
	before := exec.loadCount()
	for i := 0; i < 10; i++ {
		p.Update()
	}
	if exec.loadCount() != before {
		t.Fatalf("frames before the poll loaded %d times", exec.loadCount()-before)
	}

	// A due poll with an unchanged result repaints nothing.
	p.ticketsPolledAt = time.Now().Add(-ticketsPollInterval - time.Second)
	waitBuiltin(t, p, func() bool { return exec.loadCount() > before && !p.ticketsLoading })
	if p.Tickets().list.Root() != root {
		t.Fatal("an unchanged poll rebuilt the strip's rows")
	}

	// A poll after a worker moved the ticket updates its row.
	exec.setState("s-done")
	p.ticketsPolledAt = time.Now().Add(-ticketsPollInterval - time.Second)
	waitBuiltin(t, p, func() bool { return p.Tickets().Tickets().Done() == 1 })
	if p.Tickets().list.Root() == root {
		t.Fatal("a changed poll kept the old rows")
	}
	if got := p.Tickets().Section().Title; got != "Tickets · 1 · 1 done" {
		t.Errorf("title = %q after the ticket moved to done", got)
	}
}

func TestTicketChatPanel_StaleLoadDropped(t *testing.T) {
	withTheme(t)
	exec := newStripExec()
	exec.gate = make(chan struct{})
	exec.started = make(chan struct{}, 4)
	p := stripPanel(t, "tcp-strip-stale", exec, filingChunk("tk-1"))
	composerSend(t, p, "file a ticket")
	waitBuiltin(t, p, func() bool { return len(exec.started) > 0 })
	p.newBuiltinChat()
	close(exec.gate)
	waitBuiltin(t, p, func() bool { return !p.ticketsLoading })
	for i := 0; i < 10; i++ {
		p.Update()
	}
	if p.Tickets().IsVisible() || p.Tickets().Tickets().Count() != 0 {
		t.Fatalf("a load started before New chat landed: visible=%v count=%d",
			p.Tickets().IsVisible(), p.Tickets().Tickets().Count())
	}
}

func TestTicketChatPanel_TicketsSettleWindow(t *testing.T) {
	withTheme(t)
	p := stripPanel(t, "tcp-strip-settle", newStripExec())
	defer p.Close()

	src := ticketchat.New(ticketchat.Config{Endpoint: "http://unused/query", TicketID: "t-1"})
	defer src.Close()
	p.watchTicketsOf(src)

	// (a) Binding arms the window.
	if p.ticketsChangedAt.IsZero() {
		t.Fatal("watchTicketsOf left ticketsChangedAt zero, want the window armed")
	}

	// (b) Within the window, updateTickets refreshes but leaves it armed.
	p.ticketsChangedAt = time.Now()
	p.updateTickets()
	if p.ticketsChangedAt.IsZero() {
		t.Fatal("updateTickets disarmed the window inside ticketsSettle")
	}

	// (c) Past the window, a single updateTickets disarms it.
	p.ticketsChangedAt = time.Now().Add(-ticketsSettle - time.Second)
	p.updateTickets()
	if !p.ticketsChangedAt.IsZero() {
		t.Fatalf("updateTickets left ticketsChangedAt = %v after the window, want zero", p.ticketsChangedAt)
	}

	// (d) teardown disarms it.
	p.ticketsChangedAt = time.Now()
	p.teardown()
	if !p.ticketsChangedAt.IsZero() {
		t.Fatalf("teardown left ticketsChangedAt = %v, want zero", p.ticketsChangedAt)
	}
}

func TestTicketChatPanel_TitleLinkPublishesIDAndKind(t *testing.T) {
	withTheme(t)
	p := stripPanel(t, "tcp-strip-link", newStripExec(), filingChunk("tk-1"))
	var got []string
	p.SubscribeTicketOpenRequested(func(id, kind string) { got = append(got, id+"/"+kind) })
	composerSend(t, p, "file a ticket")
	stripShows(t, p, 1)
	rows := stripRows(t, p.Tickets())
	p.Tickets().list.FireRowAction(1, rows[0])
	if len(got) != 1 || got[0] != "tk-1/tasks" {
		t.Fatalf("open requests = %v, want tk-1/tasks", got)
	}
}
