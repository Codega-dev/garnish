package cards

import (
	"context"
	"errors"
	"example.com/garnish/internal/testwait"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/chattickets"
	"example.com/garnish/chatpanel"
	"example.com/omni/omnichat"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// tabsFakeStore is the in-memory omnichat.ConversationStore for ChatTabsPanel
// tests: canned opens per scope, a canned recent list, and a record of
// every write so marking open, renames and archives are observable.
type tabsFakeStore struct {
	mu        sync.Mutex
	opens     map[string][]omnichat.Conversation
	recents   []omnichat.Conversation
	setOpens  []tabsSetOpenCall
	renames   []tabsRenameCall
	archived  []string
	listCalls int
	openErr   error
	listErr   error
}

type tabsSetOpenCall struct {
	id    string
	scope string
	order int
}

type tabsRenameCall struct {
	id    string
	title string
}

func newTabsFakeStore() *tabsFakeStore {
	return &tabsFakeStore{opens: map[string][]omnichat.Conversation{}}
}

func (s *tabsFakeStore) List(context.Context) ([]omnichat.Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listCalls++
	if s.listErr != nil {
		return nil, s.listErr
	}
	return append([]omnichat.Conversation(nil), s.recents...), nil
}

func (s *tabsFakeStore) ListOpen(_ context.Context, scope string) ([]omnichat.Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.openErr != nil {
		return nil, s.openErr
	}
	return append([]omnichat.Conversation(nil), s.opens[scope]...), nil
}

func (s *tabsFakeStore) SetOpen(_ context.Context, id, scope string, order int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setOpens = append(s.setOpens, tabsSetOpenCall{id: id, scope: scope, order: order})
	return nil
}

func (s *tabsFakeStore) Rename(_ context.Context, id, title string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.renames = append(s.renames, tabsRenameCall{id: id, title: title})
	return nil
}

func (s *tabsFakeStore) Archive(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.archived = append(s.archived, id)
	return nil
}

func (s *tabsFakeStore) closedCalls() []tabsSetOpenCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []tabsSetOpenCall
	for _, c := range s.setOpens {
		if c.scope == "" {
			out = append(out, c)
		}
	}
	return out
}

// tabsRig is a ChatTabsPanel on a fake session store, started on scope.
type tabsRig struct {
	p     *ChatTabsPanel
	store *tabsFakeStore
}

func newTabsRig(t *testing.T, id, scope string, store *tabsFakeStore) *tabsRig {
	t.Helper()
	p := NewChatTabsPanel(id)
	p.SetScope(scope)
	p.SetSessionStore(store)
	p.Start()
	p.Update()
	return &tabsRig{p: p, store: store}
}

// waitTabs pumps the panel until cond holds, failing on timeout.
func waitTabs(t *testing.T, p *ChatTabsPanel, cond func() bool) {
	t.Helper()
	testwait.UntilDo(t, 5*time.Second, "tab state", p.Update, cond)
}

// keyedChats maps each tab's key to its chat.
func keyedChats(p *ChatTabsPanel) map[string]*inputs.Chat {
	out := map[string]*inputs.Chat{}
	for _, c := range p.Tabs().Sessions() {
		out[p.Tabs().SessionKey(c)] = c
	}
	return out
}

// wireTabLoop points a tab panel at the fake /v1 server: sends create
// sessions without reaching a real server.
func wireTabLoop(t *testing.T, panel *TicketChatPanel, _ *sessionFakeStore, _ *sessionFakeModel) {
	t.Helper()
	f := newFakeV1(t)
	f.scripts = []fakeCompletion{{text: "fresh answer"}}
	panel.builtinConfigFn = func(endpoint, token string) omnichat.Config {
		return fakeV1Config(endpoint, token, f)
	}
	panel.SetEndpointURL(f.server.URL + "/query")
	panel.SetAPIToken("tok")
	panel.refreshBuiltinModelsAsync()
	panel.Update()
}

// historyLabels returns the history menu's item labels.
func historyLabels(p *ChatTabsPanel) []string {
	var out []string
	for _, item := range p.Tabs().HistoryMenu() {
		out = append(out, item.Label)
	}
	return out
}

// clickHistoryItem invokes the history menu item with label.
func clickHistoryItem(t *testing.T, p *ChatTabsPanel, label string) {
	t.Helper()
	for _, item := range p.Tabs().HistoryMenu() {
		if item.Label == label {
			item.OnClick()
			p.Update()
			return
		}
	}
	labels := historyLabels(p)
	t.Fatalf("no history item %q in %q", label, labels)
}

// TestChatTabsPanelStartRestoresOpenTabs restores the scope's open sessions
// as tabs in tab order, with keys, titles and bound sessions.
func TestChatTabsPanelStartRestoresOpenTabs(t *testing.T) {
	withTheme(t)
	store := newTabsFakeStore()
	store.opens["design"] = []omnichat.Conversation{
		{ID: "s1", Title: "First", TabOrder: 1},
		{ID: "s2", Title: "", TabOrder: 2},
	}
	r := newTabsRig(t, "ctp-restore", "design", store)

	sessions := r.p.Tabs().Sessions()
	if len(sessions) != 2 {
		t.Fatalf("tabs = %d, want 2", len(sessions))
	}
	if got := r.p.Tabs().SessionKey(sessions[0]); got != "s1" {
		t.Errorf("tab 0 key = %q, want s1", got)
	}
	if got := r.p.Tabs().SessionKey(sessions[1]); got != "s2" {
		t.Errorf("tab 1 key = %q, want s2", got)
	}
	if got := r.p.Tabs().SessionTitle(sessions[0]); got != "First" {
		t.Errorf("tab 0 title = %q, want First", got)
	}
	if got := r.p.Tabs().SessionTitle(sessions[1]); got != "Untitled" {
		t.Errorf("tab 1 title = %q, want Untitled for the empty title", got)
	}
	panels := r.p.Panels()
	if len(panels) != 2 {
		t.Fatalf("panels = %d, want 2", len(panels))
	}
	if got := panels[0].builtinSessionID; got != "s1" {
		t.Errorf("panel 0 session = %q, want s1", got)
	}
	if got := panels[1].builtinSessionID; got != "s2" {
		t.Errorf("panel 1 session = %q, want s2", got)
	}
}

// TestChatTabsPanelStartWithNoneOpensNewChat opens one unkeyed New chat
// tab when the scope holds no open sessions.
func TestChatTabsPanelStartWithNoneOpensNewChat(t *testing.T) {
	withTheme(t)
	r := newTabsRig(t, "ctp-none", "design", newTabsFakeStore())

	sessions := r.p.Tabs().Sessions()
	if len(sessions) != 1 {
		t.Fatalf("tabs = %d, want 1", len(sessions))
	}
	if got := r.p.Tabs().SessionTitle(sessions[0]); got != "New chat" {
		t.Errorf("tab title = %q, want New chat", got)
	}
	if got := r.p.Tabs().SessionKey(sessions[0]); got != "" {
		t.Errorf("tab key = %q, want empty", got)
	}
}

// TestChatTabsPanelEveryTabIsAHostedPanel builds every tab body as a
// *TicketChatPanel hosted in tabs with the panel's profile.
func TestChatTabsPanelEveryTabIsAHostedPanel(t *testing.T) {
	withTheme(t)
	store := newTabsFakeStore()
	p := NewChatTabsPanel("ctp-hosted")
	p.SetProfile(chatprofiles.Planning)
	p.SetScope("design")
	p.SetSessionStore(store)
	p.Start()
	p.Update()

	p.Tabs().NewSession("")
	p.Update()

	panels := p.Panels()
	if len(panels) != 2 {
		t.Fatalf("panels = %d, want 2", len(panels))
	}
	for i, panel := range panels {
		if !panel.hostedInTabs {
			t.Errorf("panel %d is not hosted in tabs", i)
		}
		if got := panel.Profile(); got != chatprofiles.Planning {
			t.Errorf("panel %d profile = %q, want planning", i, got)
		}
	}
	if got := p.Tabs().SessionTitle(p.Tabs().Sessions()[1]); got != "New chat" {
		t.Errorf("plus tab title = %q, want New chat", got)
	}
}

// TestChatTabsPanelSessionOpenedKeysAndPersists keys the tab when its panel
// creates a session, takes the session's title and marks it open with the
// scope and an order.
func TestChatTabsPanelSessionOpenedKeysAndPersists(t *testing.T) {
	withTheme(t)
	store := newTabsFakeStore()
	r := newTabsRig(t, "ctp-opened", "design", store)

	panels := r.p.Panels()
	if len(panels) != 1 {
		t.Fatalf("panels = %d, want 1", len(panels))
	}
	loopStore := newSessionFakeStore(nil)
	wireTabLoop(t, panels[0], loopStore, &sessionFakeModel{})

	chat := r.p.Tabs().Sessions()[0]
	composerSend(t, panels[0], "hello charts")
	waitTabs(t, r.p, func() bool { return r.p.Tabs().SessionKey(chat) != "" })

	if got := r.p.Tabs().SessionKey(chat); got != "conv-1" {
		t.Errorf("tab key = %q, want conv-1", got)
	}
	if got := r.p.Tabs().SessionTitle(chat); got == "" || got == "New chat" {
		t.Errorf("tab title = %q, want the session's title", got)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.setOpens) != 1 {
		t.Fatalf("SetSessionOpen calls = %d, want 1", len(store.setOpens))
	}
	call := store.setOpens[0]
	if call.id != "conv-1" || call.scope != "design" || call.order != 1 {
		t.Errorf("SetSessionOpen = %+v, want {conv-1 design 1}", call)
	}
}

// TestChatTabsPanelCloseMarksClosedAndKeepsOneTab marks a closed tab's
// session closed and leaves one New chat tab behind.
func TestChatTabsPanelCloseMarksClosedAndKeepsOneTab(t *testing.T) {
	withTheme(t)
	store := newTabsFakeStore()
	store.opens["design"] = []omnichat.Conversation{{ID: "s1", Title: "First", TabOrder: 1}}
	r := newTabsRig(t, "ctp-close", "design", store)

	chat := r.p.Tabs().Sessions()[0]
	r.p.Tabs().CloseSession(chat)
	r.p.Update()

	if calls := store.closedCalls(); len(calls) != 1 || calls[0].id != "s1" {
		t.Errorf("closed calls = %+v, want one for s1", calls)
	}
	sessions := r.p.Tabs().Sessions()
	if len(sessions) != 1 {
		t.Fatalf("tabs = %d, want the 1 replacement tab", len(sessions))
	}
	if got := r.p.Tabs().SessionTitle(sessions[0]); got != "New chat" {
		t.Errorf("replacement title = %q, want New chat", got)
	}
	if got := r.p.Tabs().SessionKey(sessions[0]); got != "" {
		t.Errorf("replacement key = %q, want empty", got)
	}
}

// TestChatTabsPanelHistoryOpensOrSelects picks a recent session open when
// closed (marking it open) and selects its tab when already open.
func TestChatTabsPanelHistoryOpensOrSelects(t *testing.T) {
	withTheme(t)
	store := newTabsFakeStore()
	store.recents = []omnichat.Conversation{
		{ID: "s1", Title: "First"},
		{ID: "s2", Title: "Second"},
	}
	r := newTabsRig(t, "ctp-history", "design", store)

	if labels := historyLabels(r.p); len(labels) != 2 || labels[0] != "First" || labels[1] != "Second" {
		t.Fatalf("history = %q, want the two recent sessions", labels)
	}

	clickHistoryItem(t, r.p, "First")
	if len(r.p.Tabs().Sessions()) != 2 {
		t.Fatalf("tabs = %d, want the blank plus the opened one", len(r.p.Tabs().Sessions()))
	}
	chats := keyedChats(r.p)
	opened, ok := chats["s1"]
	if !ok {
		t.Fatalf("no tab keyed s1 after picking it: %q", historyLabels(r.p))
	}
	if got := r.p.Tabs().SessionTitle(opened); got != "First" {
		t.Errorf("opened tab title = %q, want First", got)
	}
	store.mu.Lock()
	found := false
	for _, c := range store.setOpens {
		if c.id == "s1" && c.scope == "design" && c.order > 0 {
			found = true
		}
	}
	store.mu.Unlock()
	if !found {
		t.Errorf("SetSessionOpen calls = %+v, want s1 marked open", store.setOpens)
	}

	clickHistoryItem(t, r.p, "First")
	if len(r.p.Tabs().Sessions()) != 2 {
		t.Fatalf("tabs = %d after re-picking, want no new tab", len(r.p.Tabs().Sessions()))
	}
	if got := r.p.Tabs().Active(); got != opened {
		t.Error("re-picking the open session did not select its tab")
	}
}

// TestChatTabsPanelRenameKeepsPersonsTitle keeps a rename made before the
// first send when the session is created, and stores it.
func TestChatTabsPanelRenameKeepsPersonsTitle(t *testing.T) {
	withTheme(t)
	store := newTabsFakeStore()
	r := newTabsRig(t, "ctp-rename", "design", store)

	chat := r.p.Tabs().Sessions()[0]
	panels := r.p.Panels()
	loopStore := newSessionFakeStore(nil)
	wireTabLoop(t, panels[0], loopStore, &sessionFakeModel{})

	r.p.AskTitle(chat)
	input, ok := core.FindByID(r.p.Asked(), r.p.ID()+".rename.input").(*inputs.TextInput)
	if !ok {
		t.Fatal("rename dialog holds no text input")
	}
	input.SetText("My chat")
	renameBtn, ok := core.FindByID(r.p.Asked(), r.p.ID()+".rename.rename").(*inputs.Button)
	if !ok {
		t.Fatal("rename dialog holds no Rename button")
	}
	renameBtn.TriggerClick()
	r.p.Update()

	if got := r.p.Tabs().SessionTitle(chat); got != "My chat" {
		t.Fatalf("tab title = %q, want My chat", got)
	}

	composerSend(t, panels[0], "hello charts")
	waitTabs(t, r.p, func() bool { return r.p.Tabs().SessionKey(chat) != "" })

	if got := r.p.Tabs().SessionTitle(chat); got != "My chat" {
		t.Errorf("tab title after create = %q, want the person's My chat", got)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	found := false
	for _, rn := range store.renames {
		if rn.id == "conv-1" && rn.title == "My chat" {
			found = true
		}
	}
	if !found {
		t.Errorf("RenameSession calls = %+v, want conv-1 renamed to My chat", store.renames)
	}
}

// TestChatTabsPanelArchiveRemovesSessionAndTab archives the conversation
// through the history menu's Archive item and closes its tab without
// marking it closed.
func TestChatTabsPanelArchiveRemovesSessionAndTab(t *testing.T) {
	withTheme(t)
	store := newTabsFakeStore()
	store.opens["design"] = []omnichat.Conversation{{ID: "s1", Title: "First", TabOrder: 1}}
	store.recents = []omnichat.Conversation{{ID: "s1", Title: "First"}}
	r := newTabsRig(t, "ctp-archive", "design", store)

	icon := ""
	if theme.Active().KnownIcon("archive") {
		icon = "archive"
	}
	for _, item := range r.p.Tabs().HistoryMenu() {
		if item.Label == "Archive this chat…" && item.IconName != icon {
			t.Errorf("archive item icon = %q, want %q", item.IconName, icon)
		}
	}
	chat := r.p.Tabs().Sessions()[0]
	store.mu.Lock()
	listsBefore := store.listCalls
	store.mu.Unlock()
	clickHistoryItem(t, r.p, "Archive this chat…")
	if r.p.Asked() == nil || r.p.Asked().Title != "Archive this chat?" {
		t.Fatalf("archive dialog = %+v, want title Archive this chat?", r.p.Asked())
	}
	body, ok := core.FindByID(r.p.Asked(), r.p.ID()+".archive.body").(*inputs.Label)
	if !ok || body.Text != "It leaves your list. Its messages are kept." {
		t.Fatalf("archive body = %+v, want It leaves your list. Its messages are kept.", body)
	}
	cancelBtn, ok := core.FindByID(r.p.Asked(), r.p.ID()+".archive.cancel").(*inputs.Button)
	if !ok || cancelBtn.Text != "Cancel" {
		t.Fatalf("cancel button = %+v, want Cancel", cancelBtn)
	}
	archiveBtn, ok := core.FindByID(r.p.Asked(), r.p.ID()+".archive.archive").(*inputs.Button)
	if !ok || archiveBtn.Text != "Archive" {
		t.Fatal("archive dialog holds no Archive button")
	}
	archiveBtn.TriggerClick()
	r.p.Update()

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.archived) != 1 || store.archived[0] != "s1" {
		t.Errorf("archived = %v, want [s1]", store.archived)
	}
	if store.listCalls <= listsBefore {
		t.Errorf("history was not refreshed after archive: listCalls %d -> %d", listsBefore, store.listCalls)
	}
	for _, c := range store.setOpens {
		if c.id == "s1" && c.scope == "" {
			t.Errorf("SetSessionOpen marked s1 closed after archive: %+v", store.setOpens)
		}
	}
	for _, c := range r.p.Tabs().Sessions() {
		if c == chat {
			t.Error("archived tab is still open")
		}
	}
}

// TestChatTabsPanelSetScopeSwapsTabsWithoutClosingSessions swaps the tabs
// for the new scope's without marking the old scope's sessions closed.
func TestChatTabsPanelSetScopeSwapsTabsWithoutClosingSessions(t *testing.T) {
	withTheme(t)
	store := newTabsFakeStore()
	store.opens["a"] = []omnichat.Conversation{{ID: "sa", Title: "A chat", TabOrder: 1}}
	store.opens["b"] = []omnichat.Conversation{{ID: "sb", Title: "B chat", TabOrder: 2}}
	r := newTabsRig(t, "ctp-scope", "a", store)

	r.p.SetScope("b")
	r.p.Update()

	sessions := r.p.Tabs().Sessions()
	if len(sessions) != 1 {
		t.Fatalf("tabs = %d, want the 1 tab of scope b", len(sessions))
	}
	if got := r.p.Tabs().SessionKey(sessions[0]); got != "sb" {
		t.Errorf("tab key = %q, want sb", got)
	}
	if got := r.p.Tabs().SessionTitle(sessions[0]); got != "B chat" {
		t.Errorf("tab title = %q, want B chat", got)
	}
	for _, c := range store.closedCalls() {
		t.Errorf("scope swap marked a session closed: %+v", c)
	}
}

// TestChatTabsPanelForwardsTicketOpen forwards every tab panel's ticket
// open signal.
func TestChatTabsPanelForwardsTicketOpen(t *testing.T) {
	withTheme(t)
	r := newTabsRig(t, "ctp-ticket", "design", newTabsFakeStore())

	var got []string
	r.p.SubscribeTicketOpenRequested(func(id, kind string) { got = append(got, id+":"+kind) })
	panels := r.p.Panels()
	if len(panels) != 1 {
		t.Fatalf("panels = %d, want 1", len(panels))
	}
	panels[0].ticketOpen.Publish(chattickets.Ticket{ID: "t-9", Kind: "bugs"})
	if len(got) != 1 || got[0] != "t-9:bugs" {
		t.Errorf("forwarded = %v, want [t-9:bugs]", got)
	}
}

// TestChatTabsPanelCatalogVariantSetsProfile applies a catalog variant to
// the panel's Profile feature.
func TestChatTabsPanelCatalogVariantSetsProfile(t *testing.T) {
	withTheme(t)
	p := NewChatTabsPanel("ctp-variant")
	if err := catalog.ApplyVariant(p, "ChatTabsPanel", "Planning"); err != nil {
		t.Fatalf("ApplyVariant: %v", err)
	}
	if got := p.Profile(); got != chatprofiles.Planning {
		t.Errorf("Profile() = %q, want planning", got)
	}
}

// TestChatTabsPanelStartFailureOpensNewChatWithError opens one tab and
// shows the failure on it when the open list cannot load.
func TestChatTabsPanelStartFailureOpensNewChatWithError(t *testing.T) {
	withTheme(t)
	store := newTabsFakeStore()
	store.openErr = errors.New("db is down")
	r := newTabsRig(t, "ctp-fail", "design", store)

	sessions := r.p.Tabs().Sessions()
	if len(sessions) != 1 {
		t.Fatalf("tabs = %d, want the 1 fallback tab", len(sessions))
	}
	if got := r.p.Tabs().SessionTitle(sessions[0]); got != "New chat" {
		t.Errorf("fallback title = %q, want New chat", got)
	}
}

// TestChatTabsPickerIsThereFromTheStart: a tab has its model picker with no key
// pressed, whether it is a new chat or a stored one, from one fetch each.
func TestChatTabsPickerIsThereFromTheStart(t *testing.T) {
	for name, store := range map[string]*tabsFakeStore{
		"new chat":    {},
		"stored chat": {opens: map[string][]omnichat.Conversation{"s": {{ID: "c1", Title: "Stored"}}}},
	} {
		t.Run(name, func(t *testing.T) {
			fetches := 0
			p := NewChatTabsPanel("picker-tabs")
			base := p.Tabbed
			p.Tabbed = chatpanel.NewTabbed("picker-tabs", func(id string) chatpanel.Tab {
				panel := p.newTab(id).(*TicketChatPanel)
				panel.listModelsFn = func(context.Context) ([]inputs.ChatModel, error) {
					fetches++
					return []inputs.ChatModel{{ID: "m1", Label: "Model One"}}, nil
				}
				return panel
			}, nil)
			base.Close()
			p.SetScope("s")
			p.SetSessionStore(store)
			p.Start()
			p.Update()
			panels := p.Panels()
			if len(panels) != 1 {
				t.Fatalf("%d tabs, want 1", len(panels))
			}
			if got, _ := panels[0].Chat().ModelChoice(); got != "m1" {
				t.Errorf("model in the picker = %q, want m1", got)
			}
			p.Update()
			if fetches != 1 {
				t.Errorf("%d fetches, want 1", fetches)
			}
		})
	}
}
