package chatpanel

import (
	"context"
	"strings"
	"time"

	"example.com/garnish/app/chatbackend"
	"example.com/garnish/app/server/gql"
	"example.com/omni/omnichat"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/theme"
)

// Tab is one conversation of a Tabbed: a panel around a chat. Its methods run on the UI
// goroutine.
type Tab interface {
	core.Widget
	Chat() *inputs.Chat
	// OpenBuiltinSession shows the stored conversation id and goes on with it.
	OpenBuiltinSession(id string)
	// SubscribeBuiltinSessionOpened tells of a conversation that the panel began.
	SubscribeBuiltinSessionOpened(fn func(id, title string)) func()
	Update()
	Close()
}

// Tabbed is conversations as tabs, a thin host with no chat logic of its own: every tab
// is a Tab that the application makes, so the loop, tool approval and what else a
// conversation has are that panel's. Tabbed only keys tabs to conversation tickets,
// persists which are open where, and rebuilds the history menu.
//
// **invariant:** background results (session-store outcomes) reach widgets
// only through pendingUI, drained by Update on the UI goroutine — as in
// every panel here.
// **invariant:** at least one tab is always open: Start opens one, closing
// the last tab opens a fresh New chat tab, and a scope swap restores the
// new scope's tabs.
type Tabbed struct {
	*core.BaseWidget

	tabs   *inputs.ChatTabs
	newTab func(id string) Tab
	// client is the server and the person's key for it, asked before every call.
	client func() *gql.Client

	// scope is the key the open tabs are stored under.
	scope string
	// store is the session seam. Nil means the live store over
	// client; a test sets a fake whose calls run synchronously on the
	// calling goroutine.
	store conversationStore

	started bool
	// maxOrder is the highest tab order this panel has used; a newly
	// marked-open session takes one more.
	maxOrder int
	// renamed remembers the tabs the person named, by chat: a session
	// created later keeps their title instead of taking the loop's.
	renamed map[*inputs.Chat]bool
	// archived holds the keys whose ArchiveSession succeeded but whose
	// tab has not closed yet, so the close does not mark the session
	// closed.
	archived map[string]bool
	// switching is set while SetScope closes every tab: the closes mark
	// nothing closed and open no replacement tab.
	switching bool
	// suppressNewTitle is set around the panel's own OpenSession calls:
	// ChatTabs publishes new sessions before OpenSession sets their key,
	// so the new-session handler cannot tell a restored tab from the "+"
	// tab and must stay out of the panel's way.
	suppressNewTitle bool

	pendingUI chan func()

	asked *dialogs.Dialog // the last question

	// renameChat is the tab being renamed, held between AskTitle and the
	// rename dialog's Cancel / Rename / Enter; nil when no rename is open.
	renameChat *inputs.Chat
	// archiveChat is the tab being archived, held between openArchiveDialog
	// and the archive dialog's Cancel / Archive; nil when no archive is open.
	archiveChat *inputs.Chat
}

// conversationStore is the persistence seam for open tabs, the history
// menu, rename and archive; *omnichat.Store satisfies it.
type conversationStore interface {
	List(ctx context.Context) ([]omnichat.Conversation, error)
	ListOpen(ctx context.Context, scope string) ([]omnichat.Conversation, error)
	SetOpen(ctx context.Context, id, scope string, order int) error
	Rename(ctx context.Context, id, title string) error
	Archive(ctx context.Context, id string) error
}

// NewTabbed creates an empty tab host whose tabs newTab makes. client answers the server
// and the person's key for it. Call SetScope, then Start to restore the scope's open tabs.
func NewTabbed(id string, newTab func(id string) Tab, client func() *gql.Client) *Tabbed {
	p := &Tabbed{
		BaseWidget: core.NewBaseWidget(id),
		newTab:     newTab,
		client:     client,
		pendingUI:  make(chan func(), 16),
		renamed:    map[*inputs.Chat]bool{},
		archived:   map[string]bool{},
	}
	p.SetSelf(p)
	p.Build()
	p.tabs, _ = core.FindByID(p, p.ID()+".tabs").(*inputs.ChatTabs)
	p.tabs.SetSessionFactory(p.makeSession)
	return p
}

// onActiveChanged rebuilds the history menu for the newly active tab.
func (p *Tabbed) onActiveChanged(*inputs.Chat) { p.refreshHistory() }

// Update drains background results marshalled off the store goroutines and
// pumps every tab's panel, so a hosted panel keeps working even when this
// host sits outside a walked widget tree (tests, popups) — a second drain
// per frame under the live tree walk is a harmless no-op.
func (p *Tabbed) Update() {
	for {
		select {
		case fn := <-p.pendingUI:
			fn()
		default:
			goto drained
		}
	}
drained:
	for _, panel := range p.Panels() {
		panel.Update()
	}
}

// post marshals fn back to the UI thread (run by Update).
func (p *Tabbed) post(fn func()) { p.pendingUI <- fn }

// SetScope names the key the open tabs are stored under. Changing it while
// started closes every tab without marking its session closed and restores
// the new scope's tabs. Before Start it only records the key.
func (p *Tabbed) SetScope(scope string) {
	if scope == p.scope {
		return
	}
	p.scope = scope
	if !p.started {
		return
	}
	p.switching = true
	for _, c := range p.tabs.Sessions() {
		p.tabs.CloseSession(c)
	}
	p.switching = false
	p.renamed = map[*inputs.Chat]bool{}
	p.maxOrder = 0
	p.restore()
}

// Scope returns the key the open tabs are stored under.
func (p *Tabbed) Scope() string { return p.scope }

// SetSessionStore substitutes the session persistence: a test seam. When
// set, store calls run synchronously on the calling goroutine. Unset, the
// panel uses omnichat.NewStore over its server, runs each call on its own
// goroutine with a 15-second timeout, and posts the result back.
func (p *Tabbed) SetSessionStore(s conversationStore) {
	p.store = s
}

// Start restores the scope's open tabs, then fills the history menu.
// Calling it again does nothing. Must run on the UI goroutine.
func (p *Tabbed) Start() {
	if p.started {
		return
	}
	p.started = true
	p.restore()
}

// Close ends every conversation's work, without closing it on the server: it is open
// again when the scope is restored.
func (p *Tabbed) Close() {
	for _, panel := range p.Panels() {
		panel.Close()
	}
}

// Tabs returns the hosted tab workspace.
func (p *Tabbed) Tabs() *inputs.ChatTabs { return p.tabs }

// Asked is the dialog that asked something last: for a new title, or whether to
// archive. Nil before any.
func (p *Tabbed) Asked() *dialogs.Dialog { return p.asked }

// Panels returns every tab's panel in tab order.
func (p *Tabbed) Panels() []Tab {
	var out []Tab
	for _, c := range p.tabs.Sessions() {
		if panel := p.panelOf(c); panel != nil {
			out = append(out, panel)
		}
	}
	return out
}

// panelOf returns the tab panel hosting c's chat, or nil when c is not one
// of this workspace's sessions.
func (p *Tabbed) panelOf(c *inputs.Chat) Tab {
	panel, _ := p.tabs.SessionBody(c).(Tab)
	return panel
}

// makeSession is the ChatTabs session factory: one of the application's panels.
func (p *Tabbed) makeSession(id string) (core.Widget, *inputs.Chat) {
	panel := p.newTab(id)
	chat := panel.Chat()
	// conformance:ignore hand-wiring -- tab panel built per session by the factory; no designer wire can target it
	panel.SubscribeBuiltinSessionOpened(func(sessID, title string) {
		p.onSessionOpened(chat, sessID, title)
	})
	return panel, chat
}

// onNewSession titles the "+" tab: ChatTabs creates the tab itself with an
// automatic title, and a keyless tab is a new chat. Tabs the panel opens
// itself (restores, history picks, the replacement tab) already carry their
// title, and restored tabs gain their key only after this publishes.
func (p *Tabbed) onNewSession(chat *inputs.Chat) {
	if p.suppressNewTitle {
		return
	}
	if p.tabs.SessionKey(chat) != "" {
		return
	}
	p.tabs.SetSessionTitle(chat, "New chat")
}

// onSessionOpened keys the tab whose panel created a session, takes the
// session's title unless the person renamed the tab (then theirs wins and
// is stored), marks the session open under the scope, and refreshes the
// history menu. Runs on the UI goroutine.
func (p *Tabbed) onSessionOpened(chat *inputs.Chat, id, title string) {
	p.tabs.SetSessionKey(chat, id)
	if p.renamed[chat] {
		p.renameSession(chat, id, p.tabs.SessionTitle(chat))
	} else if strings.TrimSpace(title) != "" {
		p.tabs.SetSessionTitle(chat, title)
	}
	p.maxOrder++
	p.setSessionOpen(chat, id, p.scope, p.maxOrder)
	p.refreshHistory()
}

// onSessionClosed tears a closed tab's panel down and, when it has a key,
// marks its session closed — unless the scope is being switched or the
// session was just archived, which mark nothing. When no tab is left a
// fresh New chat tab opens, so there is never no tab.
func (p *Tabbed) onSessionClosed(closed inputs.ChatTabsClosed) {
	if panel, ok := closed.Body.(Tab); ok {
		panel.Close()
	}
	delete(p.renamed, closed.Chat)
	if closed.Key != "" {
		if p.archived[closed.Key] {
			delete(p.archived, closed.Key)
		} else if !p.switching {
			p.setSessionOpenOnActive(closed.Key, "", 0)
		}
	}
	if len(p.tabs.Sessions()) == 0 && !p.switching {
		p.newBlankTab()
	}
}

// newBlankTab opens one unkeyed tab titled New chat. Must run on the UI
// goroutine.
func (p *Tabbed) newBlankTab() {
	p.suppressNewTitle = true
	defer func() { p.suppressNewTitle = false }()
	p.tabs.OpenSession("", "New chat")
}

// restore lists the scope's open sessions and opens each in order, or one
// New chat tab when there are none or the call fails. Must run on the UI
// goroutine; the fetch itself runs off it unless a test store is set.
func (p *Tabbed) restore() {
	if p.store != nil {
		sessions, err := p.store.ListOpen(context.Background(), p.scope)
		if err != nil {
			p.newBlankTab()
			if active := p.tabs.Active(); active != nil {
				p.tabs.ShowError(active, "Couldn't restore your chats: "+err.Error())
			}
			p.refreshHistory()
			return
		}
		p.applyOpenSessions(sessions)
		p.refreshHistory()
		return
	}
	store := p.liveStore()
	scope := p.scope
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		sessions, err := store.ListOpen(ctx, scope)
		p.post(func() {
			if scope != p.scope {
				return
			}
			if err != nil {
				p.newBlankTab()
				if active := p.tabs.Active(); active != nil {
					p.tabs.ShowError(active, "Couldn't restore your chats: "+err.Error())
				}
				p.refreshHistory()
				return
			}
			p.applyOpenSessions(sessions)
			p.refreshHistory()
		})
	}()
}

// applyOpenSessions opens each stored session in order, or one New chat
// tab when there are none. Must run on the UI goroutine.
func (p *Tabbed) applyOpenSessions(sessions []omnichat.Conversation) {
	if len(sessions) == 0 {
		p.newBlankTab()
		return
	}
	p.suppressNewTitle = true
	defer func() { p.suppressNewTitle = false }()
	for _, s := range sessions {
		if s.TabOrder > p.maxOrder {
			p.maxOrder = s.TabOrder
		}
		chat, _ := p.tabs.OpenSession(s.ID, displaySessionTitle(s.Title))
		if panel := p.panelOf(chat); panel != nil {
			panel.OpenBuiltinSession(s.ID)
		}
	}
}

// refreshHistory rebuilds the strip-end history menu from the recent
// sessions: one item per session, then Archive this chat… when the active
// tab has a key. Rebuilt after Start, after a session is created, renamed
// or archived, and when the active tab changes. No-op before Start.
func (p *Tabbed) refreshHistory() {
	if !p.started || p.switching {
		return
	}
	if p.store != nil {
		sessions, err := p.store.List(context.Background())
		if err != nil {
			if active := p.tabs.Active(); active != nil {
				p.tabs.ShowError(active, "Couldn't load recent chats: "+err.Error())
			}
			return
		}
		p.tabs.SetHistoryMenu(p.historyItems(sessions))
		return
	}
	store := p.liveStore()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		sessions, err := store.List(ctx)
		p.post(func() {
			if err != nil {
				if active := p.tabs.Active(); active != nil {
					p.tabs.ShowError(active, "Couldn't load recent chats: "+err.Error())
				}
				return
			}
			p.tabs.SetHistoryMenu(p.historyItems(sessions))
		})
	}()
}

// chatTabsArchiveIcon is the archive glyph's Material Symbols name; it is
// shown only when the active theme's icon provider has it.
const chatTabsArchiveIcon = "archive"

func archiveMenuIcon() string {
	if theme.Active().KnownIcon(chatTabsArchiveIcon) {
		return chatTabsArchiveIcon
	}
	return ""
}

// historyItems builds the history menu: one item per recent session, then
// Archive this chat… for a keyed active tab. Must run on the UI goroutine.
func (p *Tabbed) historyItems(sessions []omnichat.Conversation) []menus.MenuItem {
	items := make([]menus.MenuItem, 0, len(sessions)+1)
	for _, s := range sessions {
		s := s
		items = append(items, menus.MenuItem{
			Label:   displaySessionTitle(s.Title),
			OnClick: func() { p.openHistorySession(s) },
		})
	}
	if active := p.tabs.Active(); active != nil && p.tabs.SessionKey(active) != "" {
		items = append(items, menus.MenuItem{
			Label:    "Archive this chat…",
			IconName: archiveMenuIcon(),
			OnClick:  func() { p.openArchiveDialog(p.tabs.Active()) },
		})
	}
	return items
}

// openHistorySession opens the picked session, or selects its tab when
// already open. A newly opened tab loads the stored transcript and is
// marked open under the scope. Must run on the UI goroutine.
func (p *Tabbed) openHistorySession(s omnichat.Conversation) {
	p.suppressNewTitle = true
	chat, wasOpen := p.tabs.OpenSession(s.ID, displaySessionTitle(s.Title))
	p.suppressNewTitle = false
	if wasOpen {
		return
	}
	if panel := p.panelOf(chat); panel != nil {
		panel.OpenBuiltinSession(s.ID)
	}
	p.maxOrder++
	p.setSessionOpen(chat, s.ID, p.scope, p.maxOrder)
	p.refreshHistory()
}

// AskTitle opens the Rename chat dialog for chat's tab: one text
// input holding the tab's current title, selected, with Cancel and Rename
// (primary); Enter submits like Rename. Rename with a non-blank trimmed
// title sets the tab's title, remembers that the person named it, and
// stores it when the tab has a key. Must run on the UI goroutine.
func (p *Tabbed) AskTitle(chat *inputs.Chat) {
	if chat == nil {
		return
	}
	dlg, _ := core.FindByID(p, p.ID()+".rename").(*dialogs.Dialog)
	if dlg == nil {
		return
	}
	input, _ := core.FindByID(p, p.ID()+".rename.input").(*inputs.TextInput)
	if input == nil {
		return
	}
	input.SetText(p.tabs.SessionTitle(chat))
	input.SelectAll()
	p.renameChat = chat
	p.asked = dlg
	dlg.OpenIn(p)
}

// renameCancel closes the rename dialog without renaming, clearing the tab held for it.
func (p *Tabbed) renameCancel() {
	p.renameChat = nil
	if dlg, ok := core.FindByID(p, p.ID()+".rename").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

// renameSubmit applies the rename input's text to the held tab, if non-blank,
// and closes the dialog, clearing the held tab. Wired to both the Rename
// button and the input's Enter.
func (p *Tabbed) renameSubmit() {
	chat := p.renameChat
	if chat == nil {
		return
	}
	input, _ := core.FindByID(p, p.ID()+".rename.input").(*inputs.TextInput)
	title := ""
	if input != nil {
		title = strings.TrimSpace(input.Text())
	}
	if title == "" {
		return
	}
	p.tabs.SetSessionTitle(chat, title)
	p.renamed[chat] = true
	if key := p.tabs.SessionKey(chat); key != "" {
		p.renameSession(chat, key, title)
	}
	p.refreshHistory()
	p.renameChat = nil
	if dlg, ok := core.FindByID(p, p.ID()+".rename").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

// openArchiveDialog asks before archiving the active keyed tab's
// conversation: Archive moves it out of the list while keeping its
// messages, then closes the tab without marking the session closed. Must
// run on the UI goroutine.
func (p *Tabbed) openArchiveDialog(chat *inputs.Chat) {
	if chat == nil {
		return
	}
	if p.tabs.SessionKey(chat) == "" {
		return
	}
	dlg, _ := core.FindByID(p, p.ID()+".archive").(*dialogs.Dialog)
	if dlg == nil {
		return
	}
	p.archiveChat = chat
	p.asked = dlg
	dlg.OpenIn(p)
}

// archiveCancel closes the archive dialog without archiving, clearing the tab held for it.
func (p *Tabbed) archiveCancel() {
	p.archiveChat = nil
	if dlg, ok := core.FindByID(p, p.ID()+".archive").(*dialogs.Dialog); ok {
		dlg.Close()
	}
}

// archiveConfirm closes the archive dialog and archives the held tab.
func (p *Tabbed) archiveConfirm() {
	chat := p.archiveChat
	if chat == nil {
		return
	}
	p.archiveChat = nil
	if dlg, ok := core.FindByID(p, p.ID()+".archive").(*dialogs.Dialog); ok {
		dlg.Close()
	}
	p.archiveSession(chat, p.tabs.SessionKey(chat))
}

// setSessionOpen marks id open under scope at order, showing a failure on
// the tab it concerns. Must run on the UI goroutine.
func (p *Tabbed) setSessionOpen(chat *inputs.Chat, id, scope string, order int) {
	if p.store != nil {
		if err := p.store.SetOpen(context.Background(), id, scope, order); err != nil {
			p.tabs.ShowError(chat, "Couldn't save this chat's tab: "+err.Error())
		}
		return
	}
	store := p.liveStore()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := store.SetOpen(ctx, id, scope, order); err != nil {
			p.post(func() { p.tabs.ShowError(chat, "Couldn't save this chat's tab: "+err.Error()) })
		}
	}()
}

// setSessionOpenOnActive marks id closed, showing a failure on the active
// tab: the concerned tab is already gone. Must run on the UI goroutine.
func (p *Tabbed) setSessionOpenOnActive(id, scope string, order int) {
	if p.store != nil {
		if err := p.store.SetOpen(context.Background(), id, scope, order); err != nil {
			if active := p.tabs.Active(); active != nil {
				p.tabs.ShowError(active, "Couldn't close this chat: "+err.Error())
			}
		}
		return
	}
	store := p.liveStore()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := store.SetOpen(ctx, id, scope, order); err != nil {
			p.post(func() {
				if active := p.tabs.Active(); active != nil {
					p.tabs.ShowError(active, "Couldn't close this chat: "+err.Error())
				}
			})
		}
	}()
}

// renameSession stores title for id, showing a failure on the tab it
// concerns. Must run on the UI goroutine.
func (p *Tabbed) renameSession(chat *inputs.Chat, id, title string) {
	if p.store != nil {
		if err := p.store.Rename(context.Background(), id, title); err != nil {
			p.tabs.ShowError(chat, "Couldn't rename this chat: "+err.Error())
		}
		return
	}
	store := p.liveStore()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := store.Rename(ctx, id, title); err != nil {
			p.post(func() { p.tabs.ShowError(chat, "Couldn't rename this chat: "+err.Error()) })
		}
	}()
}

// archiveSession archives key's conversation, then closes chat's tab
// without marking the session closed and refreshes the history menu. A
// failure shows on the tab. Must run on the UI goroutine.
func (p *Tabbed) archiveSession(chat *inputs.Chat, key string) {
	if key == "" {
		return
	}
	if p.store != nil {
		if err := p.store.Archive(context.Background(), key); err != nil {
			p.tabs.ShowError(chat, "Couldn't archive this chat: "+err.Error())
			return
		}
		p.archived[key] = true
		p.tabs.CloseSession(chat)
		p.refreshHistory()
		return
	}
	store := p.liveStore()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := store.Archive(ctx, key); err != nil {
			p.post(func() { p.tabs.ShowError(chat, "Couldn't archive this chat: "+err.Error()) })
			return
		}
		p.post(func() {
			if p.tabs.SessionKey(chat) == "" {
				return
			}
			p.archived[key] = true
			p.tabs.CloseSession(chat)
			p.refreshHistory()
		})
	}()
}

// liveStore is the session store on the server.
func (p *Tabbed) liveStore() *omnichat.Store {
	c := p.client()
	return omnichat.NewStore(chatbackend.Config(c.Endpoint, c.APIKey))
}

// displaySessionTitle is the tab and menu label for a stored title: an
// empty title shows as Untitled.
func displaySessionTitle(title string) string {
	if strings.TrimSpace(title) == "" {
		return "Untitled"
	}
	return title
}
