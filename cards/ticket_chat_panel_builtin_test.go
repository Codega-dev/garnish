package cards

import (
	"context"
	"encoding/json"
	"errors"
	"example.com/garnish/internal/testwait"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/chatclient"
	"example.com/garnish/app/chatloop"
	"example.com/garnish/chatpanel"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/popup"
)

// builtinFakeStore is the in-memory chatloop Store: rows in a map, seq
// climbing per plugin-written comment, a watch channel the test never
// needs because the fake model finalizes turns synchronously.
type builtinFakeStore struct {
	mu      sync.Mutex
	rows    map[string]chatloop.Row
	seq     int
	watchCh chan chatloop.Row
}

func newBuiltinFakeStore() *builtinFakeStore {
	return &builtinFakeStore{rows: map[string]chatloop.Row{}, watchCh: make(chan chatloop.Row, 16)}
}

func (s *builtinFakeStore) addRole(sessionID, role, status string) chatloop.Row {
	s.seq++
	id := fmt.Sprintf("row-%d-%s", s.seq, role)
	r := chatloop.Row{ID: id, SessionID: sessionID, Seq: s.seq, Role: role, Status: status}
	s.rows[id] = r
	return r
}

func (s *builtinFakeStore) CreateSession(_ context.Context, _ string) (string, error) {
	return "sess-1", nil
}

func (s *builtinFakeStore) ListSessions(_ context.Context) ([]chatloop.Session, error) {
	return nil, nil
}

func (s *builtinFakeStore) Get(_ context.Context, id string) (chatloop.Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows[id]
	if !ok {
		return chatloop.Row{}, errors.New("no row " + id)
	}
	return r, nil
}

func (s *builtinFakeStore) List(_ context.Context, _ string) ([]chatloop.Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]chatloop.Row, 0, len(s.rows))
	for _, r := range s.rows {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out, nil
}

func (s *builtinFakeStore) Watch(_ context.Context, _ string) <-chan chatloop.Row {
	return s.watchCh
}

// builtinFakeModel scripts two turns: the first ends done with one
// write_file call carrying distinctive arguments (or call, when set), the
// second ends clean.
type builtinFakeModel struct {
	mu    sync.Mutex
	store *builtinFakeStore
	turns int
	call  *chatloop.ToolCall
}

func (m *builtinFakeModel) Models(context.Context) (chatloop.ModelList, error) {
	return chatloop.ModelList{}, nil
}

func (m *builtinFakeModel) StartTurn(_ context.Context, req chatloop.TurnRequest) (string, error) {
	m.mu.Lock()
	m.turns++
	n := m.turns
	m.mu.Unlock()
	m.store.mu.Lock()
	defer m.store.mu.Unlock()
	// Mimic the plugin's ticket path: the person's message and the tool
	// results become comment rows beside the reply.
	if strings.TrimSpace(req.Content) != "" || len(req.Attachments) > 0 {
		u := m.store.addRole(req.SessionID, "user", "done")
		u.Content = req.Content
		u.Attachments = append([]chatloop.Attachment(nil), req.Attachments...)
		m.store.rows[u.ID] = u
	}
	for _, tr := range req.ToolResults {
		t := m.store.addRole(req.SessionID, "tool", "done")
		t.Content = tr.Text
		t.ToolCallID = tr.CallID
		m.store.rows[t.ID] = t
	}
	r := m.store.addRole(req.SessionID, "assistant", "done")
	if n == 1 {
		r.Content = "writing now"
		r.ToolCalls = []chatloop.ToolCall{{ID: "call-1", Name: "write_file", Arguments: `{"path":"a.txt"}`}}
		if m.call != nil {
			r.ToolCalls = []chatloop.ToolCall{*m.call}
		}
	} else {
		r.Content = "done"
	}
	m.store.rows[r.ID] = r
	return r.ID, nil
}

func (m *builtinFakeModel) StopTurn(_ context.Context, _, _ string) error { return nil }

// builtinFakeTools records every call; the write tool is not read-only,
// so the loop must ask the person first.
type builtinFakeTools struct {
	mu    sync.Mutex
	tools []chatloop.Tool
	calls []string
}

func (f *builtinFakeTools) Tools(context.Context) []chatloop.Tool { return f.tools }

func (f *builtinFakeTools) Call(_ context.Context, name string, _ json.RawMessage) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, name)
	return "wrote", false, nil
}

// fakeBuiltinService is the headless built-in loop: it records every
// Respond request and sinks scripted chunks. No network.
type fakeBuiltinService struct {
	mu     sync.Mutex
	calls  []inputs.ChatRequest
	chunks []inputs.ChatChunk
	err    error
}

func (f *fakeBuiltinService) Respond(_ context.Context, req inputs.ChatRequest, sink func(inputs.ChatChunk)) error {
	f.mu.Lock()
	f.calls = append(f.calls, req)
	chunks := append([]inputs.ChatChunk(nil), f.chunks...)
	err := f.err
	f.mu.Unlock()
	for _, ch := range chunks {
		sink(ch)
	}
	return err
}

func (f *fakeBuiltinService) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func (f *fakeBuiltinService) lastContextModel() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		return ""
	}
	return f.calls[len(f.calls)-1].Context.Get(modelOptionID)
}

// builtinModelsFn answers chat.models with the given ids (first is the
// default); builtinModelsErr fails the fetch like an absent plugin.
func builtinModelsFn(ids ...string) func(context.Context) (chatloop.ModelList, error) {
	return func(context.Context) (chatloop.ModelList, error) {
		list := chatloop.ModelList{Default: ""}
		if len(ids) > 0 {
			list.Default = ids[0]
		}
		for _, id := range ids {
			list.Items = append(list.Items, chatloop.ModelOption{ID: id, Label: id})
		}
		return list, nil
	}
}

func builtinModelsErr(err error) func(context.Context) (chatloop.ModelList, error) {
	return func(context.Context) (chatloop.ModelList, error) {
		return chatloop.ModelList{}, err
	}
}

// builtinPanel builds an unbound panel wired to the fake loop: presence,
// models and service are all seams, so nothing touches the network. It
// fills the Model dropdown up front, as if the person already typed.
func builtinPanel(t *testing.T, id string, present bool, models func(context.Context) (chatloop.ModelList, error), svc *fakeBuiltinService) *TicketChatPanel {
	t.Helper()
	return builtinPanelStatus(t, id, present, models, svc, builtinStatusFn(readyStatus, nil))
}

// readyStatus is a registered, ready, connected chat plugin row.
var readyStatus = chatloop.PluginStatus{Registered: true, Connected: true, Status: "ready"}

// builtinStatusFn answers the chat plugin status probe with st and err.
func builtinStatusFn(st chatloop.PluginStatus, err error) func(context.Context) (chatloop.PluginStatus, error) {
	return func(context.Context) (chatloop.PluginStatus, error) { return st, err }
}

// builtinPanelStatus is builtinPanel with the chat plugin status fake the
// gate reads when chat.models fails.
func builtinPanelStatus(t *testing.T, id string, present bool, models func(context.Context) (chatloop.ModelList, error), svc *fakeBuiltinService, status func(context.Context) (chatloop.PluginStatus, error)) *TicketChatPanel {
	t.Helper()
	srv := panelGQL(t)
	p := NewTicketChatPanel(id)
	t.Cleanup(p.Close)
	p.presenceOverride = &present
	p.listModelsFn = models
	p.pluginStatusFn = status
	if svc != nil {
		p.builtinSvcOverride = svc
	}
	p.SetEndpointURL(srv.URL)
	p.refreshPresenceAsync()
	p.refreshBuiltinModelsAsync()
	p.Update()
	return p
}

// builtinKey sends one non-submitting key to the composer.
func builtinKey(t *testing.T, p *TicketChatPanel) {
	t.Helper()
	inp, ok := core.FindByID(p.Chat(), p.Chat().ID()+".composer.input").(*inputs.TextInput)
	if !ok {
		t.Fatalf("composer input not found under %s", p.Chat().ID())
	}
	inp.OnKeyDown(&core.KeyEvent{Key: core.KeySlash, Rune: '/'})
}

// composerSend types text into the composer and presses Enter — the same
// path a person drives, so service-bound sends travel the ChatService.
func composerSend(t *testing.T, p *TicketChatPanel, text string) {
	t.Helper()
	inp, ok := core.FindByID(p.Chat(), p.Chat().ID()+".composer.input").(*inputs.TextInput)
	if !ok {
		t.Fatalf("composer input not found under %s", p.Chat().ID())
	}
	p.Chat().SetComposerText(text)
	inp.OnKeyDown(&core.KeyEvent{Key: core.KeyEnter})
}

// waitBuiltin pumps the panel until cond holds, failing on timeout.
func waitBuiltin(t *testing.T, p *TicketChatPanel, cond func() bool) {
	t.Helper()
	testwait.UntilDo(t, 5*time.Second, "built-in flow", p.Update, cond)
}

func backendCombo(t *testing.T, p *TicketChatPanel) *inputs.ComboBox {
	t.Helper()
	w := core.FindByID(p.Chat(), p.Chat().ID()+".composer.opt.backend")
	if w == nil {
		return nil
	}
	cb, ok := w.(*inputs.ComboBox)
	if !ok {
		t.Fatalf("backend option is %T, want *inputs.ComboBox", w)
	}
	return cb
}

func modelCombo(t *testing.T, p *TicketChatPanel) *inputs.ComboBox {
	t.Helper()
	w := core.FindByID(p.Chat(), p.Chat().ID()+".composer.opt.model")
	if w == nil {
		return nil
	}
	cb, ok := w.(*inputs.ComboBox)
	if !ok {
		t.Fatalf("model option is %T, want *inputs.ComboBox", w)
	}
	return cb
}

func transcriptHas(p *TicketChatPanel, role inputs.ChatRole, substr string) bool {
	for _, m := range p.Chat().Messages() {
		if m.Role == role && strings.Contains(m.Text, substr) {
			return true
		}
	}
	return false
}

// With mci absent there is no Backend dropdown and the panel runs the
// built-in backend: a service is bound, never the harness Send path.
func TestTicketChatPanel_BuiltinDefaultWhenMCIAbsent(t *testing.T) {
	withTheme(t)
	svc := &fakeBuiltinService{chunks: []inputs.ChatChunk{{Text: "hi"}}}
	p := builtinPanel(t, "tcp-bi-default", false, builtinModelsFn("m1"), svc)

	if got := p.currentBackend(); got != backendBuiltin {
		t.Errorf("currentBackend = %q, want builtin", got)
	}
	if p.Chat().Service() == nil {
		t.Error("built-in backend binds no ChatService")
	}
	if cb := backendCombo(t, p); cb != nil {
		t.Errorf("Backend dropdown present with mci absent: %v", cb.Options())
	}
	if got := p.Chat().DropdownValue(backendOptionID); got != "" {
		t.Errorf("Backend dropdown value = %q, want none", got)
	}
	menu := p.Chat().PlusMenu()
	if len(menu) != 1 || menu[0].Label != "New chat" {
		labels := make([]string, 0, len(menu))
		for _, item := range menu {
			labels = append(labels, item.Label)
		}
		t.Errorf("built-in plus menu = %q, want [New chat]", labels)
	}
}

// With mci present the Backend dropdown offers both backends, defaulting
// to Built-in; switching clears the panel and swaps the wiring.
func TestTicketChatPanel_BackendDropdownOffersHarnessWhenPresent(t *testing.T) {
	withTheme(t)
	svc := &fakeBuiltinService{chunks: []inputs.ChatChunk{{Text: "hi"}}}
	p := builtinPanel(t, "tcp-bi-both", true, builtinModelsFn("m1"), svc)

	cb := backendCombo(t, p)
	if cb == nil {
		t.Fatal("no Backend dropdown with mci present")
	}
	opts := cb.Options()
	want := map[string]bool{backendBuiltinLabel: false, backendHarnessLabel: false}
	for _, o := range opts {
		want[o] = true
	}
	for o, found := range want {
		if !found {
			t.Errorf("Backend dropdown = %v, missing %q", opts, o)
		}
	}
	if got := p.Chat().DropdownValue(backendOptionID); got != backendBuiltinLabel {
		t.Errorf("Backend dropdown value = %q, want the built-in default", got)
	}

	composerSend(t, p, "hello")
	waitBuiltin(t, p, func() bool { return svc.callCount() > 0 })
	if n := len(p.Chat().Messages()); n == 0 {
		t.Fatal("built-in send left no transcript")
	}

	p.setBackend(backendHarness)
	p.Update()
	if n := len(p.Chat().Messages()); n != 0 {
		t.Errorf("backend switch left %d messages, want a cleared panel", n)
	}
	if p.Chat().Service() != nil {
		t.Error("harness backend keeps a ChatService — the Send path never runs")
	}
	menu := p.Chat().PlusMenu()
	var labels []string
	for _, item := range menu {
		labels = append(labels, item.Label)
	}
	for _, wantLabel := range []string{"Commands…", "File as ticket"} {
		found := false
		for _, l := range labels {
			if l == wantLabel {
				found = true
			}
		}
		if !found {
			t.Errorf("harness plus menu = %q, want %q", labels, wantLabel)
		}
	}

	p.setBackend(backendBuiltin)
	p.Update()
	if p.Chat().Service() == nil {
		t.Error("switching back to built-in binds no ChatService")
	}
	if menu := p.Chat().PlusMenu(); len(menu) != 1 || menu[0].Label != "New chat" {
		t.Errorf("built-in plus menu after switch = %+v, want [New chat]", menu)
	}
}

// A send in built-in mode answers through the service with omni's chat
// plugin and tools: the fake loop is called once with the person's text,
// and the harness backend records nothing.
func TestTicketChatPanel_BuiltinSendCallsServiceNeverMCI(t *testing.T) {
	withTheme(t)
	svc := &fakeBuiltinService{chunks: []inputs.ChatChunk{{Text: "the model says hi"}}}
	p := builtinPanel(t, "tcp-bi-send", false, builtinModelsFn("m1"), svc)
	harnessSpy := &fakeSessionBackend{}
	p.sessionSvc = harnessSpy

	composerSend(t, p, "hello built-in")
	waitBuiltin(t, p, func() bool { return svc.callCount() > 0 })
	waitBuiltin(t, p, func() bool { return !p.Chat().Busy() })

	if got := svc.callCount(); got != 1 {
		t.Errorf("built-in service called %d times, want exactly 1", got)
	}
	svc.mu.Lock()
	text := ""
	if len(svc.calls) > 0 {
		text = svc.calls[0].Text
	}
	svc.mu.Unlock()
	if text != "hello built-in" {
		t.Errorf("service got text %q, want the person's message", text)
	}
	harnessSpy.mu.Lock()
	sent, opened := len(harnessSpy.sent), harnessSpy.opened
	harnessSpy.mu.Unlock()
	if sent != 0 || opened != 0 {
		t.Errorf("harness backend ran %d sends/%d opens during a built-in turn, want none", sent, opened)
	}
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleAssistant, "the model says hi") })
}

// builtinHarnessFake is the headless mci session for harness assertions:
// Open/Send/Commands record their calls and answer from canned data.
type builtinHarnessFake struct {
	mu           sync.Mutex
	sessions     []chatclient.Session
	opened       int
	sent         []string
	commandsSeen int
}

func (f *builtinHarnessFake) Open(_ context.Context, _, _, _ string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened++
	return "t-sess", nil
}

func (f *builtinHarnessFake) Send(_ context.Context, ticketID, text string, _ []string, _, _ string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, ticketID+":"+text)
	return 1, nil
}

func (f *builtinHarnessFake) Stop(_ context.Context, _ string) error { return nil }

func (f *builtinHarnessFake) Approve(_ context.Context, _, _ string, _, _ bool) error {
	return nil
}

func (f *builtinHarnessFake) Compact(_ context.Context, _ string) error { return nil }

func (f *builtinHarnessFake) File(_ context.Context, _, _, _, _ string) (string, error) {
	return "task-1", nil
}

func (f *builtinHarnessFake) Commands(_ context.Context) ([]chatclient.CommandOption, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commandsSeen++
	return []chatclient.CommandOption{{Name: "help", Usage: "/help"}}, nil
}

func (f *builtinHarnessFake) List(_ context.Context, _ bool) ([]chatclient.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sessions, nil
}

// The harness path still calls mci.chat.* and still loads its command
// list; the built-in path installs no mci completion supplier.
func TestTicketChatPanel_HarnessSendStillUsesMCI(t *testing.T) {
	fastTrackIdle(t)
	withTheme(t)
	present := true
	fake := &builtinHarnessFake{
		sessions: []chatclient.Session{{TicketID: "t-sess", Title: "Chat", State: "idle"}},
	}

	srv := panelGQL(t)
	p := NewTicketChatPanel("tcp-bi-harness")
	defer p.Close()
	p.presenceOverride = &present
	p.backendSel = backendHarness
	p.sessionSvc = fake
	p.SetEndpointURL(srv.URL)
	p.rewireForBackend()
	p.Update()

	p.routeSend(inputs.ChatSubmission{Text: "hello harness"})
	waitSession(t, p, func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.sent) > 0
	})
	waitSession(t, p, func() bool { return !p.Chat().Busy() })
	fake.mu.Lock()
	opened, sent := fake.opened, append([]string(nil), fake.sent...)
	fake.mu.Unlock()
	if opened != 1 {
		t.Errorf("harness opened %d sessions, want exactly 1", opened)
	}
	if len(sent) != 1 || sent[0] != "t-sess:hello harness" {
		t.Errorf("harness sent = %+v, want one send to t-sess", sent)
	}

	// Typing "/" loads the slash table through the harness backend.
	composerType(t, p, "/")
	waitSession(t, p, func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fake.commandsSeen > 0
	})

	// The built-in backend installs no mci completion: the same keystrokes
	// on a built-in panel never reach mci.chat.commands.
	svc := &fakeBuiltinService{}
	bi := builtinPanel(t, "tcp-bi-nocompl", false, builtinModelsFn("m1"), svc)
	fake2 := &builtinHarnessFake{}
	bi.sessionSvc = fake2
	composerType(t, bi, "/")
	// No signal exists: the assertion is that no goroutine ever calls
	// mci.chat.commands on a built-in panel.
	settle(t, bi.Update)
	fake2.mu.Lock()
	defer fake2.mu.Unlock()
	if fake2.commandsSeen != 0 {
		t.Errorf("built-in panel loaded mci commands %d times, want none", fake2.commandsSeen)
	}
}

// composerType stages text in the composer without submitting.
func composerType(t *testing.T, p *TicketChatPanel, text string) {
	t.Helper()
	inp, ok := core.FindByID(p.Chat(), p.Chat().ID()+".composer.input").(*inputs.TextInput)
	if !ok {
		t.Fatalf("composer input not found under %s", p.Chat().ID())
	}
	inp.SetText(text)
}

// Every non-read-only tool shows an approval card with the tool name and
// arguments before it runs; declining leaves the tool uncalled.
func TestTicketChatPanel_BuiltinApprovalBeforeWrite(t *testing.T) {
	withTheme(t)
	store := newBuiltinFakeStore()
	model := &builtinFakeModel{store: store}
	tools := &builtinFakeTools{tools: []chatloop.Tool{{Name: "write_file", Description: "write", ReadOnly: false}}}
	p := NewTicketChatPanel("tcp-bi-approve")
	defer p.Close()
	present := false
	p.presenceOverride = &present
	p.listModelsFn = builtinModelsFn("m1")
	p.builtinSvcOverride = &chatloop.Loop{
		Store:    store,
		Model:    model,
		Tools:    tools,
		Approver: chatpanel.NewApprover(p.chat, &p.approveSeq),
	}
	p.SetEndpointURL(panelGQL(t).URL)
	p.refreshPresenceAsync()
	p.refreshBuiltinModelsAsync()
	p.Update()

	composerSend(t, p, "write it")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleApproval, "write_file") })
	if !transcriptHas(p, inputs.ChatRoleApproval, "a.txt") {
		t.Errorf("approval card = %+v, want the tool arguments on it", p.Chat().Messages())
	}
	tools.mu.Lock()
	ran := len(tools.calls)
	tools.mu.Unlock()
	if ran != 0 {
		t.Errorf("write tool ran %d times before approval, want 0", ran)
	}

	// Denying the card declines the call: the tool never runs and the
	// turn ends without the wheel spinning forever.
	p.chat.Clear()
	waitBuiltin(t, p, func() bool { return !p.Chat().Busy() })
	tools.mu.Lock()
	ran = len(tools.calls)
	tools.mu.Unlock()
	if ran != 0 {
		t.Errorf("write tool ran %d times after decline, want 0", ran)
	}
}

// The Model dropdown appears only with more than one model, and its value
// reaches the loop through the request context.
func TestTicketChatPanel_ModelDropdownFeedsLoop(t *testing.T) {
	withTheme(t)
	svc := &fakeBuiltinService{chunks: []inputs.ChatChunk{{Text: "ok"}}}

	single := builtinPanel(t, "tcp-bi-model1", false, builtinModelsFn("solo"), svc)
	if cb := modelCombo(t, single); cb != nil {
		t.Errorf("Model dropdown present for one model: %v", cb.Options())
	}

	multi := builtinPanel(t, "tcp-bi-model2", false, builtinModelsFn("m1", "m2"), svc)
	cb := modelCombo(t, multi)
	if cb == nil {
		t.Fatal("no Model dropdown with two models")
	}
	if got := multi.Chat().DropdownValue(modelOptionID); got != "m1" {
		t.Errorf("Model dropdown value = %q, want the plugin default m1", got)
	}
	multi.Chat().SetDropdownValue(modelOptionID, "m2")
	composerSend(t, multi, "use m2")
	waitBuiltin(t, multi, func() bool { return svc.callCount() > 0 })
	if got := svc.lastContextModel(); got != "m2" {
		t.Errorf("loop got model %q, want the dropdown value m2", got)
	}

	// Construction alone phones nothing: a fresh panel lists no models
	// and shows no dropdown until the first composer key lands.
	listed := 0
	lazy := NewTicketChatPanel("tcp-bi-lazy")
	t.Cleanup(lazy.Close)
	absent := false
	lazy.presenceOverride = &absent
	lazy.listModelsFn = func(ctx context.Context) (chatloop.ModelList, error) {
		listed++
		return builtinModelsFn("m1", "m2")(ctx)
	}
	lazy.SetEndpointURL(panelGQL(t).URL)
	lazy.refreshPresenceAsync()
	// No signal exists: the assertion is that nothing ever lists models
	// before the first key.
	settle(t, lazy.Update)
	if listed != 0 {
		t.Errorf("chat.models listed %d times before any input, want none", listed)
	}
	if cb := modelCombo(t, lazy); cb != nil {
		t.Errorf("Model dropdown present before any input: %v", cb.Options())
	}
	builtinKey(t, lazy)
	lazy.Update()
	if listed != 1 {
		t.Errorf("chat.models listed %d times after first key, want 1", listed)
	}
	if cb := modelCombo(t, lazy); cb == nil {
		t.Error("no Model dropdown after first composer key")
	}
}

// builtinGateLines counts the system lines in the transcript that mention
// the chat plugin, and returns the first.
func builtinGateLines(p *TicketChatPanel) (int, string) {
	n, first := 0, ""
	for _, m := range p.Chat().Messages() {
		if m.Role == inputs.ChatRoleSystem && strings.Contains(m.Text, "chat plugin") {
			if n == 0 {
				first = m.Text
			}
			n++
		}
	}
	return n, first
}

func TestBuiltinGateLine(t *testing.T) {
	const msg = "CHAT_API_KEY is not set; put it in the plugin's secrets file, not the ini"
	modelsErr := errors.New("boom")
	cases := []struct {
		name      string
		st        chatloop.PluginStatus
		statusErr error
		want      string
	}{
		{"status lookup failed", chatloop.PluginStatus{}, errors.New("net down"), "Couldn't reach the chat plugin: boom"},
		{"unregistered", chatloop.PluginStatus{}, nil, "The chat plugin is not installed for this group."},
		{"needs-schema", chatloop.PluginStatus{Registered: true, Connected: true, Status: "needs-schema", StatusMessage: msg}, nil,
			"The chat plugin can't answer yet: " + PluginStatusLine("needs-schema", msg)},
		{"ready but disconnected", chatloop.PluginStatus{Registered: true, Status: "ready"}, nil,
			"The chat plugin is installed but not connected to the server."},
		{"ready and connected", readyStatus, nil, "The chat plugin failed: boom"},
	}
	for _, c := range cases {
		if got := builtinGateLine(modelsErr, c.st, c.statusErr); got != c.want {
			t.Errorf("%s: line = %q, want %q", c.name, got, c.want)
		}
	}
	bug := builtinGateLine(modelsErr, chatloop.PluginStatus{Registered: true, Connected: true, Status: "needs-schema", StatusMessage: msg}, nil)
	for _, want := range []string{"needs-schema", "CHAT_API_KEY is not set"} {
		if !strings.Contains(bug, want) {
			t.Errorf("bug line %q lacks %q", bug, want)
		}
	}
	if strings.Contains(bug, "not installed") {
		t.Errorf("bug line %q says not installed", bug)
	}
}

// The chat.models failure of a plugin whose row says needs-schema names
// that status, not "not installed": one line, no loop, chat not busy.
func TestTicketChatPanel_PluginNeedsSchemaShowsStatus(t *testing.T) {
	withTheme(t)
	svc := &fakeBuiltinService{chunks: []inputs.ChatChunk{{Text: "must not run"}}}
	row := chatloop.PluginStatus{Registered: true, Connected: true, Status: "needs-schema",
		StatusMessage: "CHAT_API_KEY is not set; put it in the plugin's secrets file, not the ini"}
	p := builtinPanelStatus(t, "tcp-bi-needsschema", false,
		builtinModelsErr(errors.New(`plugin chat.models HTTP 404: no plugin answers chat.models`)), svc,
		builtinStatusFn(row, nil))

	composerSend(t, p, "hello?")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleSystem, "chat plugin") })
	n, line := builtinGateLines(p)
	if n != 1 {
		t.Fatalf("gate lines = %d, want exactly 1: %+v", n, p.Chat().Messages())
	}
	for _, want := range []string{"needs-schema", "CHAT_API_KEY is not set"} {
		if !strings.Contains(line, want) {
			t.Errorf("line %q lacks %q", line, want)
		}
	}
	if strings.Contains(line, "not installed") {
		t.Errorf("line %q says not installed", line)
	}
	waitBuiltin(t, p, func() bool { return !p.Chat().Busy() })
	testwait.StaysDo(t, 50*time.Millisecond, "the built-in loop not to run", p.Update, func() bool {
		return svc.callCount() == 0 && !p.Chat().Busy()
	})
	p.Update()
	if got := svc.callCount(); got != 0 {
		t.Errorf("built-in loop ran %d times, want 0", got)
	}
	if p.Chat().Busy() {
		t.Error("chat left busy")
	}
}

// A ready, connected plugin whose chat.models still fails shows the error
// text; so does a status lookup that itself fails.
func TestTicketChatPanel_PluginReadyShowsError(t *testing.T) {
	withTheme(t)
	cases := []struct {
		name   string
		status func(context.Context) (chatloop.PluginStatus, error)
	}{
		{"ready row", builtinStatusFn(readyStatus, nil)},
		{"status lookup errors", builtinStatusFn(chatloop.PluginStatus{}, errors.New("net down"))},
	}
	for i, c := range cases {
		svc := &fakeBuiltinService{chunks: []inputs.ChatChunk{{Text: "must not run"}}}
		p := builtinPanelStatus(t, fmt.Sprintf("tcp-bi-ready-%d", i), false,
			builtinModelsErr(errors.New("boom")), svc, c.status)
		composerSend(t, p, "hello?")
		waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleSystem, "chat plugin") })
		n, line := builtinGateLines(p)
		if n != 1 || !strings.Contains(line, "boom") {
			t.Errorf("%s: lines = %d, line = %q, want one containing boom", c.name, n, line)
		}
		waitBuiltin(t, p, func() bool { return !p.Chat().Busy() })
		if got := svc.callCount(); got != 0 {
			t.Errorf("%s: loop ran %d times, want 0", c.name, got)
		}
	}
}

// With the chat plugin absent the panel shows one clear line and the loop
// never runs.
func TestTicketChatPanel_PluginAbsentShowsLine(t *testing.T) {
	withTheme(t)
	svc := &fakeBuiltinService{chunks: []inputs.ChatChunk{{Text: "must not run"}}}
	p := builtinPanelStatus(t, "tcp-bi-noplugin", false,
		builtinModelsErr(errors.New(`plugin chat.models HTTP 404: no plugin answers chat.models`)), svc,
		builtinStatusFn(chatloop.PluginStatus{}, nil))

	composerSend(t, p, "hello?")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleSystem, "chat plugin") })
	if !transcriptHas(p, inputs.ChatRoleSystem, "not installed for this group") {
		t.Errorf("transcript = %+v, want the not-installed line", p.Chat().Messages())
	}
	// One line, not a pile: the gate posts once per send.
	lines := 0
	for _, m := range p.Chat().Messages() {
		if m.Role == inputs.ChatRoleSystem && strings.Contains(m.Text, "chat plugin") {
			lines++
		}
	}
	if lines != 1 {
		t.Errorf("plugin-absent lines = %d, want exactly 1", lines)
	}
	// The turn ends instead of spinning, and the loop never runs.
	waitBuiltin(t, p, func() bool { return !p.Chat().Busy() })
	p.Update()
	if got := svc.callCount(); got != 0 {
		t.Errorf("built-in loop ran %d times with no plugin, want 0", got)
	}
}

// Without a signed-in token off loopback the built-in path keeps the
// existing sign-in line and sends nothing.
func TestTicketChatPanel_BuiltinNeedsSignIn(t *testing.T) {
	withTheme(t)
	svc := &fakeBuiltinService{chunks: []inputs.ChatChunk{{Text: "must not run"}}}
	p := NewTicketChatPanel("tcp-bi-signin")
	defer p.Close()
	present := false
	p.presenceOverride = &present
	p.listModelsFn = builtinModelsFn("m1")
	p.builtinSvcOverride = svc
	p.SetEndpointURL("https://example.com/query")
	p.refreshPresenceAsync()
	p.refreshBuiltinModelsAsync()
	p.Update()

	composerSend(t, p, "hello?")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleSystem, "Sign in") })
	if got := svc.callCount(); got != 0 {
		t.Errorf("built-in loop ran %d times unsigned, want 0", got)
	}
}

// builtinActionRegistry declares two local actions the tests bind
// app-wide: file.save echoes its argument, ping answers "pong".
func builtinActionRegistry(t *testing.T) *action.Registry {
	t.Helper()
	reg := action.New()
	if err := reg.Declare(action.Action{ID: "file.save", Label: "Save"}); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	if err := reg.Declare(action.Action{ID: "ping", Label: "Ping"}); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	if _, err := reg.Handle(nil, "file.save", action.Handler{
		Run: func(_ context.Context, args action.Args) (action.Result, error) {
			return action.Result{Message: "saved"}, nil
		},
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if _, err := reg.Handle(nil, "ping", action.Handler{
		Run: func(context.Context, action.Args) (action.Result, error) {
			return action.Result{Message: "pong"}, nil
		},
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	return reg
}

// slashPopupLabels returns the rows of the composer's open `/` popup,
// read from the popup layer the way a person sees them: popovers live on
// that layer, not in the widget tree, and the completion rows are the
// popover's list.
func slashPopupLabels(t *testing.T, p *TicketChatPanel) []string {
	t.Helper()
	id := builtinComposerInput(t, p).ID() + ".complete_content_list"
	for _, pw := range popup.Widgets() {
		var w core.Widget
		if pc, ok := pw.(interface{ Content() core.Widget }); ok {
			w = core.FindByID(pc.Content(), id)
		}
		list, ok := w.(*inputs.Tree)
		if !ok {
			continue
		}
		out := make([]string, 0, len(list.VisibleNodes()))
		for _, n := range list.VisibleNodes() {
			out = append(out, n.Label)
		}
		return out
	}
	return nil
}

func builtinComposerInput(t *testing.T, p *TicketChatPanel) *inputs.TextInput {
	t.Helper()
	inp, ok := core.FindByID(p.Chat(), p.Chat().ID()+".composer.input").(*inputs.TextInput)
	if !ok {
		t.Fatalf("composer input not found under %s", p.Chat().ID())
	}
	return inp
}

// Typing "/" in built-in mode lists the registry's actions: a partial
// name commits the action instead of sending, and a full "/id " line
// (trailing space closes the popup, as a person does) runs locally
// without touching the service.
func TestTicketChatPanel_BuiltinSlashListsActions(t *testing.T) {
	withTheme(t)
	pd := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	t.Cleanup(func() { dispatch.SetActiveDispatcher(pd) })
	dispatch.ActiveDispatcher().AttachPopupLayer(popup.NewLayer())
	reg := builtinActionRegistry(t)
	svc := &fakeBuiltinService{chunks: []inputs.ChatChunk{{Text: "hi"}}}
	p := builtinPanel(t, "tcp-bi-slash", false, builtinModelsFn("m1"), svc)
	p.SetActionRegistry(reg)
	p.Update()

	inp := builtinComposerInput(t, p)
	p.Chat().SetComposerText("/")
	if got := slashPopupLabels(t, p); strings.Join(got, ",") != "/file.save,/ping" {
		t.Fatalf("popup rows = %q, want the registry's actions only", got)
	}
	p.Chat().SetComposerText("/file")
	inp.OnKeyDown(&core.KeyEvent{Key: core.KeyEnter})
	p.Update()
	if got := inp.Text(); got != "/file.save " {
		t.Fatalf("composer = %q, want the committed action", got)
	}
	if got := svc.callCount(); got != 0 {
		t.Fatalf("service ran %d times for a popup commit, want none", got)
	}

	composerSend(t, p, "/ping ")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleSystem, "pong") })
	if got := svc.callCount(); got != 0 {
		t.Fatalf("service ran %d times for a local action, want none", got)
	}
}

// Switching builtin → harness → builtin must not drop the action rows:
// SetActionRegistry binds the registry once and it stays bound through
// backend switches, so after the round trip `/` still lists only the
// actions.
func TestTicketChatPanel_BackendSwitchKeepsActionRows(t *testing.T) {
	withTheme(t)
	pd := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	t.Cleanup(func() { dispatch.SetActiveDispatcher(pd) })
	dispatch.ActiveDispatcher().AttachPopupLayer(popup.NewLayer())
	svc := &fakeBuiltinService{chunks: []inputs.ChatChunk{{Text: "hi"}}}
	p := builtinPanel(t, "tcp-backend-switch", true, builtinModelsFn("m1"), svc)
	p.SetActionRegistry(builtinActionRegistry(t))
	p.Update()

	p.setBackend(backendHarness)
	p.setBackend(backendBuiltin)
	p.Update()

	p.Chat().SetComposerText("/")
	if got := slashPopupLabels(t, p); strings.Join(got, ",") != "/file.save,/ping" {
		t.Fatalf("popup rows = %q, want the registry's actions only", got)
	}
}

// The harness backend lists the actions too, followed by mci's commands;
// a "/id" line runs locally instead of opening an mci session.
func TestTicketChatPanel_HarnessSlashRunsActionLocally(t *testing.T) {
	withTheme(t)
	pd := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	t.Cleanup(func() { dispatch.SetActiveDispatcher(pd) })
	dispatch.ActiveDispatcher().AttachPopupLayer(popup.NewLayer())
	present := true
	fake := &builtinHarnessFake{}
	srv := panelGQL(t)
	p := NewTicketChatPanel("tcp-harness-slash")
	defer p.Close()
	p.presenceOverride = &present
	p.backendSel = backendHarness
	p.sessionSvc = fake
	p.SetEndpointURL(srv.URL)
	p.SetActionRegistry(builtinActionRegistry(t))
	p.rewireForBackend()
	p.Update()

	// The first "/" lists the actions and loads mci's commands; the next
	// "/" lists both, actions first.
	p.Chat().SetComposerText("/")
	waitBuiltin(t, p, func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fake.commandsSeen > 0
	})
	want := "/file.save,/ping,/help"
	waitBuiltin(t, p, func() bool {
		p.Chat().SetComposerText("")
		p.Chat().SetComposerText("/")
		return strings.Join(slashPopupLabels(t, p), ",") == want
	})
	p.Chat().SetComposerText("")

	composerSend(t, p, "/ping ")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleSystem, "pong") })
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.opened != 0 || len(fake.sent) != 0 {
		t.Errorf("harness ran %d opens/%d sends for a local action, want none", fake.opened, len(fake.sent))
	}
}

// sessionFakeStore is the headless transcript for reopen tests: seeded
// rows per session, a canned session list, and counts of session-scoped
// writes so continuation is observable.
type sessionFakeStore struct {
	mu       sync.Mutex
	rows     map[string]chatloop.Row
	seq      int
	sessions []chatloop.Session
	created  []string
	appended []string
}

func newSessionFakeStore(sessions []chatloop.Session) *sessionFakeStore {
	return &sessionFakeStore{rows: map[string]chatloop.Row{}, sessions: sessions}
}

func (s *sessionFakeStore) seed(sessionID, role, status, content string) {
	s.seq++
	id := fmt.Sprintf("row-%d", s.seq)
	s.rows[id] = chatloop.Row{ID: id, SessionID: sessionID, Seq: s.seq, Role: role, Status: status, Content: content}
}

func (s *sessionFakeStore) CreateSession(_ context.Context, title string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created = append(s.created, title)
	return "sess-new", nil
}

func (s *sessionFakeStore) ListSessions(_ context.Context) ([]chatloop.Session, error) {
	return append([]chatloop.Session(nil), s.sessions...), nil
}

func (s *sessionFakeStore) Get(_ context.Context, id string) (chatloop.Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows[id]
	if !ok {
		return chatloop.Row{}, errors.New("no row " + id)
	}
	return r, nil
}

func (s *sessionFakeStore) List(_ context.Context, sessionID string) ([]chatloop.Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []chatloop.Row
	for _, r := range s.rows {
		if r.SessionID == sessionID {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out, nil
}

func (s *sessionFakeStore) Watch(_ context.Context, _ string) <-chan chatloop.Row {
	return make(chan chatloop.Row)
}

// sessionFakeModel answers one clean turn per StartTurn: no tools, so no
// approvals.
type sessionFakeModel struct {
	mu    sync.Mutex
	store *sessionFakeStore
	turns int
}

func (m *sessionFakeModel) Models(context.Context) (chatloop.ModelList, error) {
	return chatloop.ModelList{}, nil
}

func (m *sessionFakeModel) StartTurn(_ context.Context, req chatloop.TurnRequest) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.turns++
	m.store.mu.Lock()
	defer m.store.mu.Unlock()
	if strings.TrimSpace(req.Content) != "" || len(req.Attachments) > 0 {
		m.store.appended = append(m.store.appended, req.SessionID+":"+req.Content)
		m.store.seq++
		uid := fmt.Sprintf("row-%d", m.store.seq)
		m.store.rows[uid] = chatloop.Row{ID: uid, SessionID: req.SessionID, Seq: m.store.seq, Role: "user", Status: "done", Content: req.Content, Attachments: append([]chatloop.Attachment(nil), req.Attachments...)}
	}
	for _, tr := range req.ToolResults {
		m.store.seq++
		tid := fmt.Sprintf("row-%d", m.store.seq)
		m.store.rows[tid] = chatloop.Row{ID: tid, SessionID: req.SessionID, Seq: m.store.seq, Role: "tool", Status: "done", Content: tr.Text, ToolCallID: tr.CallID}
	}
	m.store.seq++
	id := fmt.Sprintf("row-%d", m.store.seq)
	m.store.rows[id] = chatloop.Row{ID: id, SessionID: req.SessionID, Seq: m.store.seq, Role: "assistant", Status: "done", Content: "fresh answer"}
	return id, nil
}

func (m *sessionFakeModel) StopTurn(_ context.Context, _, _ string) error { return nil }

// The built-in menu lists the ten most recent sessions under "New chat",
// newest first; picking one loads its stored transcript and the next
// message continues that session instead of opening a new one.
func TestTicketChatPanel_BuiltinSessionsReopen(t *testing.T) {
	withTheme(t)
	sessions := []chatloop.Session{{ID: "sess-9", Title: "Yesterday"}, {ID: "sess-8", Title: ""}}
	for i := 3; i <= 12; i++ {
		sessions = append(sessions, chatloop.Session{ID: fmt.Sprintf("sess-%d", i), Title: fmt.Sprintf("S%d", i)})
	}
	store := newSessionFakeStore(sessions)
	store.seed("sess-9", "user", "done", "old question")
	store.seed("sess-9", "assistant", "done", "old answer")
	loop := &chatloop.Loop{
		Store:    store,
		Model:    &sessionFakeModel{store: store},
		Tools:    &builtinFakeTools{},
		Approver: &chatpanel.Approver{},
	}

	srv := panelGQL(t)
	p := NewTicketChatPanel("tcp-bi-sessions")
	defer p.Close()
	present := false
	p.presenceOverride = &present
	p.listModelsFn = builtinModelsFn("m1")
	p.builtinSvcOverride = loop
	p.SetEndpointURL(srv.URL)
	var listed int
	p.SetSessionLister(func(context.Context) ([]chatloop.Session, error) {
		listed++
		return store.ListSessions(context.Background())
	})
	p.refreshPresenceAsync()
	p.refreshBuiltinModelsAsync()
	p.Update()

	menu := p.Chat().PlusMenu()
	if len(menu) != 11 {
		labels := make([]string, 0, len(menu))
		for _, item := range menu {
			labels = append(labels, item.Label)
		}
		t.Fatalf("plus menu = %q, want New chat plus the 10 most recent", labels)
	}
	if menu[0].Label != "New chat" || menu[1].Label != "Yesterday" || menu[2].Label != "Untitled" {
		labels := make([]string, 0, len(menu))
		for _, item := range menu {
			labels = append(labels, item.Label)
		}
		t.Fatalf("plus menu = %q, want New chat first, then newest first", labels)
	}

	menu[1].OnClick()
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleUser, "old question") })
	if !transcriptHas(p, inputs.ChatRoleAssistant, "old answer") {
		t.Fatalf("transcript = %+v, want the stored session", p.Chat().Messages())
	}
	if loop.SessionID != "sess-9" {
		t.Fatalf("loop session = %q, want the opened sess-9", loop.SessionID)
	}

	before := listed
	composerSend(t, p, "follow up")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleAssistant, "fresh answer") })
	// The finished turn refetches the list, so the menu stays current.
	waitBuiltin(t, p, func() bool { return listed > before })
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.created) != 0 {
		t.Fatalf("created %d sessions after reopen, want the turn to continue sess-9", len(store.created))
	}
	found := false
	for _, a := range store.appended {
		if a == "sess-9:follow up" {
			found = true
		}
	}
	if !found {
		t.Fatalf("appended = %v, want the follow-up on sess-9", store.appended)
	}
}

// pageOpenRegistry declares page.open with a required name; the handler
// records each name and the goroutine it ran on.
func pageOpenRegistry(t *testing.T) (*action.Registry, func() (names, goroutines []string)) {
	t.Helper()
	reg := action.New()
	if err := reg.Declare(action.Action{
		ID:     "page.open",
		Label:  "Open page",
		Params: []action.Param{{Name: "name", Type: catalog.FieldString, Required: true}},
	}); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	var mu sync.Mutex
	var names, goroutines []string
	if _, err := reg.Handle(nil, "page.open", action.Handler{
		Run: func(_ context.Context, args action.Args) (action.Result, error) {
			name, _ := args.String("name")
			mu.Lock()
			defer mu.Unlock()
			names = append(names, name)
			goroutines = append(goroutines, goroutineID())
			return action.Result{Message: "opened " + name}, nil
		},
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	return reg, func() ([]string, []string) {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), names...), append([]string(nil), goroutines...)
	}
}

// goroutineID names the calling goroutine, so a test can prove an action
// ran on the goroutine that pumps the panel's Update — the UI goroutine.
func goroutineID() string {
	buf := make([]byte, 64)
	buf = buf[:runtime.Stack(buf, false)]
	return strings.Fields(string(buf))[1]
}

// allowApprover approves every call and records the tools it was asked
// about.
type allowApprover struct {
	mu    sync.Mutex
	asked []string
}

func (a *allowApprover) Approve(_ context.Context, name, _, _ string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, name)
	return true, nil
}

// actionToolPanel builds a built-in panel whose loop takes the panel's
// own tool composition (omni plus the registry's actions) and calls
// page_open on the first turn.
func actionToolPanel(t *testing.T, id string, reg *action.Registry, omni *builtinFakeTools, approver func(p *TicketChatPanel) chatloop.Approver) (*TicketChatPanel, *builtinFakeStore) {
	t.Helper()
	store := newBuiltinFakeStore()
	model := &builtinFakeModel{store: store, call: &chatloop.ToolCall{ID: "call-1", Name: "page_open", Arguments: `{"name":"Home"}`}}
	p := NewTicketChatPanel(id)
	t.Cleanup(p.Close)
	present := false
	p.presenceOverride = &present
	p.listModelsFn = builtinModelsFn("m1")
	p.SetActionRegistry(reg)
	p.builtinSvcOverride = &chatloop.Loop{
		Store:    store,
		Model:    model,
		Tools:    p.builtinTools(omni),
		Approver: approver(p),
	}
	p.SetEndpointURL(panelGQL(t).URL)
	p.refreshPresenceAsync()
	p.refreshBuiltinModelsAsync()
	p.Update()
	return p, store
}

// An action tool asks the person through the approval card before it
// runs; once allowed it runs on the UI goroutine with the parsed
// arguments and its message is the tool result. On a clash with an omni
// tool the omni tool answers and the action never runs.
func TestTicketChatPanel_BuiltinActionToolAsksThenRunsOnUI(t *testing.T) {
	withTheme(t)

	reg, ran := pageOpenRegistry(t)
	p, _ := actionToolPanel(t, "tcp-bi-action-ask", reg, &builtinFakeTools{}, func(p *TicketChatPanel) chatloop.Approver {
		return chatpanel.NewApprover(p.chat, &p.approveSeq)
	})
	composerSend(t, p, "open home")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleApproval, "page_open") })
	if !transcriptHas(p, inputs.ChatRoleApproval, "Home") {
		t.Errorf("approval card = %+v, want the action's arguments on it", p.Chat().Messages())
	}
	if names, _ := ran(); len(names) != 0 {
		t.Fatalf("action ran %v before approval, want nothing", names)
	}
	p.chat.Clear() // denies the pending card
	waitBuiltin(t, p, func() bool { return !p.Chat().Busy() })
	if names, _ := ran(); len(names) != 0 {
		t.Fatalf("action ran %v after decline, want nothing", names)
	}

	reg, ran = pageOpenRegistry(t)
	approver := &allowApprover{}
	p, store := actionToolPanel(t, "tcp-bi-action-run", reg, &builtinFakeTools{}, func(*TicketChatPanel) chatloop.Approver { return approver })
	ui := goroutineID() // waitBuiltin pumps Update here
	composerSend(t, p, "open home")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleAssistant, "done") })
	names, goroutines := ran()
	if len(names) != 1 || names[0] != "Home" {
		t.Fatalf("action ran with %v, want [Home]", names)
	}
	if goroutines[0] != ui {
		t.Fatalf("action ran on goroutine %s, want the UI goroutine %s", goroutines[0], ui)
	}
	approver.mu.Lock()
	asked := append([]string(nil), approver.asked...)
	approver.mu.Unlock()
	if len(asked) != 1 || asked[0] != "page_open" {
		t.Fatalf("approvals = %v, want page_open asked once", asked)
	}
	store.mu.Lock()
	var toolRows []string
	for _, r := range store.rows {
		if r.Role == "tool" {
			toolRows = append(toolRows, r.Content)
		}
	}
	store.mu.Unlock()
	if len(toolRows) != 1 || toolRows[0] != "opened Home" {
		t.Fatalf("tool rows = %q, want the action's message", toolRows)
	}

	reg, ran = pageOpenRegistry(t)
	omni := &builtinFakeTools{tools: []chatloop.Tool{{Name: "page_open", Description: "omni page_open"}}}
	p, _ = actionToolPanel(t, "tcp-bi-action-clash", reg, omni, func(*TicketChatPanel) chatloop.Approver { return &allowApprover{} })
	composerSend(t, p, "open home")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleAssistant, "done") })
	omni.mu.Lock()
	calls := append([]string(nil), omni.calls...)
	omni.mu.Unlock()
	if len(calls) != 1 || calls[0] != "page_open" {
		t.Fatalf("omni calls = %v, want the clashed name to reach omni", calls)
	}
	if names, _ := ran(); len(names) != 0 {
		t.Fatalf("action ran %v on a clashed name, want the omni tool to win", names)
	}
}

// runOnUIAndWait parks the closure in the panel's UI queue: nothing runs
// until Update drains it, and the caller waits until it has.
func TestTicketChatPanel_RunOnUIAndWaitUsesQueue(t *testing.T) {
	p := NewTicketChatPanel("tcp-bi-uiqueue")
	defer p.Close()
	ran := make(chan string, 1)
	done := make(chan struct{})
	go func() {
		p.runOnUIAndWait(func() { ran <- goroutineID() })
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("runOnUIAndWait returned before Update drained the queue")
	case <-time.After(50 * time.Millisecond):
	}
	ui := goroutineID()
	select {
	case <-ran:
		t.Fatal("closure ran before Update")
	default:
	}
	for i := 0; i < 100; i++ {
		p.Update()
		select {
		case <-done:
			if got := <-ran; got != ui {
				t.Fatalf("closure ran on goroutine %s, want the Update goroutine %s", got, ui)
			}
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Fatal("runOnUIAndWait never returned")
}
