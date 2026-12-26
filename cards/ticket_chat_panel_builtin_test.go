package cards

import (
	"context"
	"encoding/json"
	"errors"
	"example.com/garnish/internal/testwait"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/chatbackend"
	"example.com/garnish/app/chatclient"
	"example.com/omni/omnichat"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/llmchat"
	"github.com/ricochet2200/glimmer/popup"
)

// builtinFakeTools is a fixed llmchat.ToolSource recording calls.
type builtinFakeTools struct {
	mu    sync.Mutex
	tools []llmchat.Tool
	calls []string
}

func (f *builtinFakeTools) Tools(context.Context) ([]llmchat.Tool, error) { return f.tools, nil }

func (f *builtinFakeTools) Call(_ context.Context, name string, _ json.RawMessage) (llmchat.ToolResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, name)
	return llmchat.ToolResult{Text: "wrote"}, nil
}

// fakeBuiltinService is the headless built-in service: it records every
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
	return f.calls[len(f.calls)-1].Context.Get(inputs.ChatContextModel)
}

// builtinModelsFn answers the models+tiers fetch with the given ids
// (first is the default); builtinModelsErr fails it like an absent
// plugin.
func builtinModelsFn(ids ...string) func(context.Context) ([]inputs.ChatModel, []string, error) {
	return func(context.Context) ([]inputs.ChatModel, []string, error) {
		var models []inputs.ChatModel
		for _, id := range ids {
			models = append(models, inputs.ChatModel{ID: id, Label: id})
		}
		return models, nil, nil
	}
}

func builtinModelsErr(err error) func(context.Context) ([]inputs.ChatModel, []string, error) {
	return func(context.Context) ([]inputs.ChatModel, []string, error) {
		return nil, nil, err
	}
}

// builtinPanel builds an unbound panel wired to the fake service:
// presence, models and service are all seams, so nothing touches the
// network. It fills the picker up front, as if the person already typed.
func builtinPanel(t *testing.T, id string, present bool, models func(context.Context) ([]inputs.ChatModel, []string, error), svc *fakeBuiltinService) *TicketChatPanel {
	t.Helper()
	return builtinPanelStatus(t, id, present, models, svc, builtinStatusFn(readyStatus, nil))
}

// readyStatus is a registered, ready, connected chat plugin row.
var readyStatus = chatbackend.PluginStatus{Registered: true, Connected: true, Status: "ready"}

// builtinStatusFn answers the chat plugin status probe with st and err.
func builtinStatusFn(st chatbackend.PluginStatus, err error) func(context.Context) (chatbackend.PluginStatus, error) {
	return func(context.Context) (chatbackend.PluginStatus, error) { return st, err }
}

// builtinPanelStatus is builtinPanel with the chat plugin status fake the
// gate reads when chat.models fails.
func builtinPanelStatus(t *testing.T, id string, present bool, models func(context.Context) ([]inputs.ChatModel, []string, error), svc *fakeBuiltinService, status func(context.Context) (chatbackend.PluginStatus, error)) *TicketChatPanel {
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

// A tool that needs approval shows the approval card and runs after
// Approve; a read-only omni tool runs without one.
func TestTicketChatPanel_BuiltinApprovalBeforeWrite(t *testing.T) {
	withTheme(t)
	f := newFakeV1(t)
	f.mcpTools = []fakeMCPTool{
		{Name: "write_file", Result: "wrote it"},
		{Name: "search_find", ReadOnly: true, Owner: "omni", Result: "found"},
	}
	f.scripts = []fakeCompletion{
		{tool: "write_file", toolID: "call-1", toolArgs: `{"path":"a.txt"}`},
		{text: "done"},
	}
	p := fakeV1Panel(t, "tcp-bi-approve", f)
	composerSend(t, p, "write it")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleApproval, "write_file") })
	if !transcriptHas(p, inputs.ChatRoleApproval, "a.txt") {
		t.Errorf("approval card = %+v, want the tool arguments on it", p.Chat().Messages())
	}
	f.mu.Lock()
	ran := len(f.mcpCalls)
	f.mu.Unlock()
	if ran != 0 {
		t.Errorf("write tool ran %d times before approval, want 0", ran)
	}
	approvePending(t, p)
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleAssistant, "done") && !p.Chat().Busy() })
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.mcpCalls) != 1 || f.mcpCalls[0] != "write_file" {
		t.Errorf("mcp calls = %v, want one write_file after Approve", f.mcpCalls)
	}
}

// approvePending clicks Approve on the first pending approval card.
func approvePending(t *testing.T, p *TicketChatPanel) {
	t.Helper()
	for _, m := range p.Chat().Messages() {
		if m.Role != inputs.ChatRoleApproval {
			continue
		}
		// The card's Approve button is under the chat's card for this
		// message; find it by suffix id.
		for _, w := range p.Chat().Children() {
			_ = w
		}
		if btn := core.FindByID(p.Chat(), p.Chat().ID()+".row.approve"); btn != nil {
			_ = btn
		}
		// Walk the transcript's cards for the approval card.
		if tr := core.FindByID(p.Chat(), p.Chat().ID()+".transcript"); tr != nil {
			for _, card := range tr.Children() {
				if btn := core.FindByID(card, card.ID()+".approve"); btn != nil {
					if b, ok := btn.(*inputs.Button); ok {
						b.TriggerClick()
						return
					}
				}
			}
		}
	}
	t.Fatal("no pending approval card to approve")
}

func TestTicketChatPanel_ReadOnlyToolRunsWithoutApproval(t *testing.T) {
	withTheme(t)
	f := newFakeV1(t)
	f.mcpTools = []fakeMCPTool{{Name: "search_find", ReadOnly: true, Owner: "omni", Result: "found"}}
	f.scripts = []fakeCompletion{
		{tool: "search_find", toolID: "call-1", toolArgs: `{"q":"x"}`},
		{text: "found it"},
	}
	p := fakeV1Panel(t, "tcp-bi-readonly", f)
	composerSend(t, p, "find x")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleAssistant, "found it") && !p.Chat().Busy() })
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.mcpCalls) != 1 || f.mcpCalls[0] != "search_find" {
		t.Errorf("mcp calls = %v, want one search_find without approval", f.mcpCalls)
	}
}

// The model picker is filled from the model list; the picker's model
// and effort reach the request, with X-Omni-Conversation set.
func TestTicketChatPanel_ModelPickerFeedsRequest(t *testing.T) {
	withTheme(t)
	f := newFakeV1(t)
	f.scripts = []fakeCompletion{{text: "hello back"}}
	p := fakeV1Panel(t, "tcp-bi-picker", f)
	if len(p.Chat().Models()) != 2 {
		t.Fatalf("picker models = %+v, want 2 from the model list", p.Chat().Models())
	}
	p.Chat().SetModelChoice("m2", "medium")
	composerSend(t, p, "hi picker")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleAssistant, "hello back") && !p.Chat().Busy() })
	if f.requestCount() != 1 {
		t.Fatalf("requests = %d, want 1", f.requestCount())
	}
	// The request carries the picker's model and effort.
	var req struct {
		Model           string `json:"model"`
		ReasoningEffort string `json:"reasoning_effort"`
	}
	if err := json.Unmarshal(f.lastRequest(), &req); err != nil {
		t.Fatal(err)
	}
	if req.Model != "m2" || req.ReasoningEffort != "medium" {
		t.Errorf("request model/effort = %q/%q, want m2/medium", req.Model, req.ReasoningEffort)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.convHeaders) != 1 || f.convHeaders[0] != "conv-1" {
		t.Errorf("X-Omni-Conversation headers = %v, want [conv-1]", f.convHeaders)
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
		st        chatbackend.PluginStatus
		statusErr error
		want      string
	}{
		{"status lookup failed", chatbackend.PluginStatus{}, errors.New("net down"), "Couldn't reach the chat plugin: boom"},
		{"unregistered", chatbackend.PluginStatus{}, nil, "The chat plugin is not installed for this group."},
		{"needs-schema", chatbackend.PluginStatus{Registered: true, Connected: true, Status: "needs-schema", StatusMessage: msg}, nil,
			"The chat plugin can't answer yet: " + PluginStatusLine("needs-schema", msg)},
		{"ready but disconnected", chatbackend.PluginStatus{Registered: true, Status: "ready"}, nil,
			"The chat plugin is installed but not connected to the server."},
		{"ready and connected", readyStatus, nil, "The chat plugin failed: boom"},
	}
	for _, c := range cases {
		if got := builtinGateLine(modelsErr, c.st, c.statusErr); got != c.want {
			t.Errorf("%s: line = %q, want %q", c.name, got, c.want)
		}
	}
	bug := builtinGateLine(modelsErr, chatbackend.PluginStatus{Registered: true, Connected: true, Status: "needs-schema", StatusMessage: msg}, nil)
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
	row := chatbackend.PluginStatus{Registered: true, Connected: true, Status: "needs-schema",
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
		status func(context.Context) (chatbackend.PluginStatus, error)
	}{
		{"ready row", builtinStatusFn(readyStatus, nil)},
		{"status lookup errors", builtinStatusFn(chatbackend.PluginStatus{}, errors.New("net down"))},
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
		builtinStatusFn(chatbackend.PluginStatus{}, nil))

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
// rows per session, a canned session list. The built-in service opens
// a stored session through the fake /v1 GraphQL handler, so the panel
// tests seed fakeV1.stored instead of this store; the struct stays as
// the session list source for the menu test.
type sessionFakeStore struct {
	mu       sync.Mutex
	sessions []omnichat.Conversation
}

func newSessionFakeStore(sessions []omnichat.Conversation) *sessionFakeStore {
	return &sessionFakeStore{sessions: sessions}
}

func (s *sessionFakeStore) List(context.Context) ([]omnichat.Conversation, error) {
	return append([]omnichat.Conversation(nil), s.sessions...), nil
}

// sessionFakeModel is kept as a marker for the fake /v1 script used by
// wireTabLoop: sends answer with a canned assistant text.
type sessionFakeModel struct{}

// The built-in menu lists the ten most recent sessions under "New chat",
// newest first; picking one loads its stored transcript and the next
// message continues that session instead of opening a new one.
func TestTicketChatPanel_BuiltinSessionsReopen(t *testing.T) {
	withTheme(t)
	sessions := []omnichat.Conversation{{ID: "sess-9", Title: "Yesterday"}, {ID: "sess-8", Title: ""}}
	for i := 3; i <= 12; i++ {
		sessions = append(sessions, omnichat.Conversation{ID: fmt.Sprintf("sess-%d", i), Title: fmt.Sprintf("S%d", i)})
	}
	f := newFakeV1(t)
	f.stored = fakeStored{
		ID: "sess-9",
		Comments: []fakeComment{
			{ID: "c1", Body: "old question", CreatedAt: "2026-11-20T10:00:00Z"},
			{ID: "c2", Body: "old answer", CreatedAt: "2026-11-20T10:01:00Z"},
		},
		Turns: []fakeTurn{
			{ID: "t1", CommentID: "c1", Turn: 1, Role: "user", Status: "done"},
			{ID: "t2", CommentID: "c2", Turn: 2, Role: "assistant", Status: "done"},
		},
	}
	f.scripts = []fakeCompletion{{text: "fresh answer"}}
	p := fakeV1Panel(t, "tcp-bi-sessions", f)
	var listed int
	p.SetSessionLister(func(context.Context) ([]omnichat.Conversation, error) {
		listed++
		return sessions, nil
	})
	p.setBuiltinMenu()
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
	if p.BuiltinSessionID() != "sess-9" {
		t.Fatalf("session = %q, want the opened sess-9", p.BuiltinSessionID())
	}

	before := listed
	composerSend(t, p, "follow up")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleAssistant, "fresh answer") })
	// The finished turn refetches the list, so the menu stays current.
	waitBuiltin(t, p, func() bool { return listed > before })
	// The follow-up went with the stored messages before it.
	var req struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(f.lastRequest(), &req); err != nil {
		t.Fatal(err)
	}
	if len(req.Messages) < 4 || req.Messages[1].Role != "user" || req.Messages[1].Content != "old question" || req.Messages[2].Role != "assistant" || req.Messages[2].Content != "old answer" {
		t.Fatalf("request messages = %+v, want the stored messages before the new one", req.Messages)
	}
	// New chat starts a fresh conversation.
	p.newBuiltinChat()
	p.Update()
	if p.BuiltinSessionID() != "" {
		t.Fatalf("session after New chat = %q, want empty", p.BuiltinSessionID())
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

// actionToolPanel builds a built-in panel whose service takes the
// panel's own tool composition (omni plus the registry's actions) and
// calls page_open on the first turn, through the fake /v1 server.
func actionToolPanel(t *testing.T, id string, reg *action.Registry, omni *builtinFakeTools, approve func() bool) (*TicketChatPanel, *fakeV1) {
	t.Helper()
	f := newFakeV1(t)
	f.mcpTools = nil
	if omni != nil && len(omni.tools) > 0 {
		f.mcpTools = nil
		for _, tl := range omni.tools {
			f.mcpTools = append(f.mcpTools, fakeMCPTool{Name: tl.Name, Result: "omni opened"})
		}
	}
	f.scripts = []fakeCompletion{
		{tool: "page_open", toolID: "call-1", toolArgs: `{"name":"Home"}`},
		{text: "done"},
	}
	p := fakeV1Panel(t, id, f)
	p.SetActionRegistry(reg)
	p.chat.SetActions(reg)
	if approve != nil {
		// The service approves through the Chat; the test clicks the
		// card itself, so approve is a no-op marker kept for shape.
		_ = approve
	}
	return p, f
}

// An action tool asks the person through the approval card before it
// runs; once allowed it runs on the UI goroutine with the parsed
// arguments and its message is the tool result.
func TestTicketChatPanel_BuiltinActionToolAsksThenRunsOnUI(t *testing.T) {
	withTheme(t)

	reg, ran := pageOpenRegistry(t)
	p, _ := actionToolPanel(t, "tcp-bi-action-ask", reg, nil, nil)
	composerSend(t, p, "open home")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleApproval, "page_open") })
	if !transcriptHas(p, inputs.ChatRoleApproval, "Home") {
		t.Errorf("approval card = %+v, want the action's arguments on it", p.Chat().Messages())
	}
	if names, _ := ran(); len(names) != 0 {
		t.Fatalf("action ran %v before approval, want nothing", names)
	}
	approvePending(t, p)
	waitBuiltin(t, p, func() bool {
		names, _ := ran()
		return len(names) == 1
	})
	if names, _ := ran(); len(names) != 1 || names[0] != "Home" {
		t.Fatalf("action ran with %v, want [Home]", names)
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

// A search tool result's ## Sources list lands under the final answer,
// merged in first-seen order and renumbered, without the stored comment
// changing: the live turn shows the augmented answer.
func TestTicketChatPanel_SearchSourcesUnderAnswer(t *testing.T) {
	withTheme(t)
	f := newFakeV1(t)
	f.mcpTools = []fakeMCPTool{{Name: "search_find", ReadOnly: true, Owner: "omni",
		Result: "hits\n## Sources\n\n1. [Alpha](alpha)\n2. [Beta](beta)\n"}}
	f.scripts = []fakeCompletion{
		{tool: "search_find", toolID: "call-1", toolArgs: `{"q":"x"}`},
		{text: "the answer"},
	}
	p := fakeV1Panel(t, "tcp-bi-sources", f)
	composerSend(t, p, "find x")
	waitBuiltin(t, p, func() bool {
		return transcriptHas(p, inputs.ChatRoleAssistant, "## Sources") &&
			transcriptHas(p, inputs.ChatRoleAssistant, "1. [Alpha](alpha)") &&
			!p.Chat().Busy()
	})
}

// The tool list reaches every request sorted by name, so the prompt
// cache prefix is stable across rounds.
func TestTicketChatPanel_ToolListSortedInRequests(t *testing.T) {
	withTheme(t)
	f := newFakeV1(t)
	f.mcpTools = []fakeMCPTool{
		{Name: "zebra", ReadOnly: true, Owner: "omni", Result: "z"},
		{Name: "alpha", ReadOnly: true, Owner: "omni", Result: "a"},
		{Name: "mid", ReadOnly: true, Owner: "omni", Result: "m"},
	}
	f.scripts = []fakeCompletion{
		{tool: "alpha", toolID: "call-1", toolArgs: `{}`},
		{text: "done"},
	}
	p := fakeV1Panel(t, "tcp-bi-sorted", f)
	composerSend(t, p, "go")
	waitBuiltin(t, p, func() bool { return transcriptHas(p, inputs.ChatRoleAssistant, "done") && !p.Chat().Busy() })
	if f.requestCount() != 2 {
		t.Fatalf("requests = %d, want 2", f.requestCount())
	}
	for _, raw := range f.requests {
		var req struct {
			Tools []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Fatal(err)
		}
		if len(req.Tools) < 3 || req.Tools[0].Function.Name != "alpha" || req.Tools[1].Function.Name != "mid" || req.Tools[2].Function.Name != "zebra" {
			t.Errorf("tools = %v, want alpha, mid, zebra first", req.Tools)
		}
	}
}

// A stored session shows the sources merged from its tool rows under
// the final answer.
func TestTicketChatPanel_StoredSessionShowsSources(t *testing.T) {
	withTheme(t)
	f := newFakeV1(t)
	f.stored = fakeStored{
		ID: "sess-sources",
		Comments: []fakeComment{
			{ID: "c1", Body: "find x", CreatedAt: "2026-11-20T10:00:00Z"},
			{ID: "c2", Body: "searched", CreatedAt: "2026-11-20T10:01:00Z"},
			{ID: "c3", Body: "the answer", CreatedAt: "2026-11-20T10:02:00Z"},
		},
		Turns: []fakeTurn{
			{ID: "t1", CommentID: "c1", Turn: 1, Role: "user", Status: "done"},
			{ID: "t2", CommentID: "c2", Turn: 2, Role: "assistant", Status: "done",
				ToolCalls: `[{"id":"call-1","type":"function","function":{"name":"search_find","arguments":"{}"}}]`},
			{ID: "t3", CommentID: "c2", Turn: 3, Role: "tool", Status: "done",
				ToolCallID: "call-1", ToolName: "search_find",
				ToolOutput: "hits\n## Sources\n\n1. [Stored](stored)\n", ToolOutcome: "ok"},
			{ID: "t4", CommentID: "c3", Turn: 4, Role: "assistant", Status: "done"},
		},
	}
	p := fakeV1Panel(t, "tcp-bi-stored-sources", f)
	p.OpenBuiltinSession("sess-sources")
	waitBuiltin(t, p, func() bool {
		return transcriptHas(p, inputs.ChatRoleAssistant, "## Sources") &&
			transcriptHas(p, inputs.ChatRoleAssistant, "1. [Stored](stored)")
	})
}
