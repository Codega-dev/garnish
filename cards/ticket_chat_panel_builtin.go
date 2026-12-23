package cards

import (
	"context"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"example.com/garnish/app/chatloop"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/mcipresence"
	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/ticketchat"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/theme"
)

// Session-mode backends behind one switch: builtin answers through
// app/chatloop (omni's chat plugin plus omni's /mcp tools, running as the
// signed-in person), harness keeps the mci session path for developers.
// builtin is the default; harness is offered only while mci is attached.
const (
	backendBuiltin  = "builtin"
	backendHarness  = "harness"
	backendOptionID = "backend"
	modelOptionID   = "model"

	backendBuiltinLabel = "Built-in"
	backendHarnessLabel = "Dev harness (mci)"
)

// effectiveProfile is the profile in force — the one decision the loop,
// the dropdowns and the placeholder all read. A profile without a tier
// (assistant) is always in force. A profile with a tier is in force only
// while the chat plugin's last chat.models reply lists that tier; before
// any reply, and whenever the reply does not list it, the panel runs as
// the assistant — so a deployment whose plugin has no strong tier sees
// today's chat unchanged. Must run on the UI goroutine.
func (p *TicketChatPanel) effectiveProfile() chatprofiles.Profile {
	prof, ok := chatprofiles.Get(p.profile)
	if ok && (prof.Tier == "" || (chatloop.ModelList{Tiers: p.builtinTiers}).HasTier(prof.Tier)) {
		return prof
	}
	prof, _ = chatprofiles.Get(chatprofiles.Assistant)
	return prof
}

// sessionPlaceholder is the unbound composer's placeholder: what the chat
// is for under the profile in force. Thread mode has its own.
func (p *TicketChatPanel) sessionPlaceholder() string {
	switch p.effectiveProfile().Name {
	case chatprofiles.Planning:
		return "Describe an Epic…"
	case chatprofiles.DesignIntake:
		return "Describe a new design…"
	case chatprofiles.Wiki:
		return "Ask the wiki…"
	}
	return "Ask about the project…"
}

// applyModels records one chat.models reply: the Model dropdown's list
// and the seats that decide which profile is in force. Every reply the
// panel already fetches lands here — before each built-in turn, on first
// composer activity — so the decision never needs a fetch of its own. A
// reply that changes the decision rewires the unbound panel. Must run on
// the UI goroutine.
func (p *TicketChatPanel) applyModels(list chatloop.ModelList) {
	before, backend := p.effectiveProfile().Name, p.currentBackend()
	p.builtinModels = list.Items
	p.builtinDefault = list.Default
	p.builtinTiers = list.Tiers
	p.builtinVision = list.Vision
	p.builtinVisionTiers = list.VisionTiers
	defer p.rebuildBuiltinMenu()
	if p.effectiveProfile().Name != before {
		p.rewireForProfile(backend)
		return
	}
	p.refreshDropdowns()
}

// rewireForProfile brings the unbound panel in line with the profile in
// force after it changed (SetProfile, or a chat.models reply that added
// or dropped the profile's tier): the placeholder, the dropdowns, and —
// when the change moved the backend away from backend, the one the panel
// was wired for — a fresh session on the new one, as switching from the
// Backend dropdown does. Thread mode (a bound ticket) ignores the
// profile. Must run on the UI goroutine.
func (p *TicketChatPanel) rewireForProfile(backend string) {
	if p.TicketID() != "" && !p.sessionMode {
		return
	}
	if p.currentBackend() != backend {
		p.teardown()
		p.chat.Clear()
		p.chat.SetSource(nil)
		p.clearTickets()
	}
	p.chat.SetPlaceholder(p.sessionPlaceholder())
	p.rewireForBackend()
}

// currentBackend reports the session-mode backend: harness only when
// selected and offered, builtin otherwise. A profile with a tier in force
// always runs built in, whatever backendSel holds: the harness has no
// seats. Thread mode ignores it.
func (p *TicketChatPanel) currentBackend() string {
	if p.effectiveProfile().Tier != "" {
		return backendBuiltin
	}
	if p.backendSel == backendHarness && p.harnessOffered() {
		return backendHarness
	}
	return backendBuiltin
}

// harnessOffered reports whether the Backend dropdown's second option is
// present: mcipresence.Available over the panel's endpoint and token.
// Tests set presenceOverride for a synchronous answer; production caches
// the last async probe in harnessLive.
func (p *TicketChatPanel) harnessOffered() bool {
	if p.presenceOverride != nil {
		return *p.presenceOverride
	}
	return p.harnessLive
}

// refreshPresenceAsync probes mci presence off the UI goroutine and posts
// the dropdown refresh. With a test override it applies synchronously.
func (p *TicketChatPanel) refreshPresenceAsync() {
	if p.presenceOverride != nil {
		p.refreshDropdowns()
		p.rewireForBackend()
		return
	}
	// Capture the endpoint and token before leaving the UI goroutine:
	// a concurrent SetEndpointURL must not reroute this probe at a test
	// server that answers nothing it asks.
	endpoint, token := p.resolveEndpointToken()
	if endpoint == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		offered := mcipresence.Available(ctx, gql.New(endpoint, token))
		p.post(func() {
			if p.harnessLive == offered {
				return
			}
			p.harnessLive = offered
			// A departure while harnessed falls back to builtin instead
			// of stranding the dead control selected.
			p.rewireForBackend()
		})
	}()
}

// setBackend switches the session backend from the Backend dropdown:
// clearing the panel and starting a new session. Unknown values read as
// builtin. No-op when nothing changes, and while a profile with a tier is
// in force: that profile runs built in and shows no Backend dropdown.
func (p *TicketChatPanel) setBackend(sel string) {
	if p.effectiveProfile().Tier != "" {
		return
	}
	if sel != backendHarness {
		sel = backendBuiltin
	}
	cur := p.backendSel
	if cur == "" {
		cur = backendBuiltin
	}
	if cur == sel {
		return
	}
	p.backendSel = sel
	p.teardown()
	p.chat.Clear()
	p.chat.SetSource(nil)
	p.clearTickets()
	p.rewireForBackend()
	p.refreshBuiltinModelsAsync()
}

// rewireForBackend binds the session-mode wiring for the current backend:
// the built-in service, menu and dropdowns, or the detached harness path
// with its completion supplier. Thread mode (a bound ticket) keeps its
// own service-detached wiring — callers rewire only when unbound.
func (p *TicketChatPanel) rewireForBackend() {
	if p.TicketID() != "" && !p.sessionMode {
		return
	}
	if p.currentBackend() == backendBuiltin {
		p.ensureBuiltin()
		return
	}
	p.ensureHarness()
}

// ensureBuiltin binds the chatloop service with the omni tool source,
// installs the built-in menu, and refreshes the option bar. Stop and
// clear travel the widget's service path — no harness subscriptions. The
// chat keeps the application's action registry in both backends: here the
// `/` popup lists the actions (stale harness command rows are dropped so
// only actions remain); in harness the same rows list first, followed by
// mci's commands, as glimmer's chat merges them.
func (p *TicketChatPanel) ensureBuiltin() {
	p.chat.SetService(p.builtinService())
	p.chat.SetActions(p.actionReg)
	p.chat.SetCompletionItems(nil)
	p.chat.SetCompletionSupplier(nil)
	p.setBuiltinMenu()
	p.refreshDropdowns()
}

// ensureHarness detaches the service so the Send path runs, and restores
// the harness menu with its mci completion supplier. The action registry
// stays bound so `/` lists the actions first, then mci's commands.
func (p *TicketChatPanel) ensureHarness() {
	p.chat.SetService(nil)
	p.chat.SetActions(p.actionReg)
	p.chat.SetCompletionSupplier(p.loadCommands)
	p.setSessionMenu()
	p.refreshDropdowns()
}

// setBuiltinMenu offers starting over plus the person's ten most recent
// sessions, newest first, by title. glimmer's chat has no menu-open
// hook, so the session list is fetched when the menu is installed and
// refetched after every built-in turn — the only moments it can change
// from here; picking one loads its stored transcript and continues that
// session.
func (p *TicketChatPanel) setBuiltinMenu() {
	p.chat.SetPlusMenu(p.builtinMenuItems(nil))
	p.refreshBuiltinSessionsAsync()
}

// builtinMenuItems builds the built-in "+" menu: the attach items when a
// file picker is set, then "New chat" and the recent sessions unless a
// tab strip owns them. Must run on the UI goroutine.
func (p *TicketChatPanel) builtinMenuItems(sessions []chatloop.Session) []menus.MenuItem {
	var items []menus.MenuItem
	if p.filePicker != nil {
		img := menus.MenuItem{Label: "Add image", IconName: theme.IconImage, OnClick: p.pickImage}
		model := p.modelInForce()
		if !p.takesImages() {
			img.Disabled = true
			img.Detail = model + " does not take images"
		}
		items = append(items, img,
			menus.MenuItem{Label: "Add file", IconName: theme.IconFile, OnClick: p.pickFile})
	}
	if p.hostedInTabs {
		return items
	}
	if len(sessions) > 10 {
		sessions = sessions[:10]
	}
	items = append(items, menus.MenuItem{Label: "New chat", OnClick: p.newBuiltinChat})
	for _, s := range sessions {
		s := s
		title := strings.TrimSpace(s.Title)
		if title == "" {
			title = "Untitled"
		}
		items = append(items, menus.MenuItem{
			Label:   title,
			OnClick: func() { p.OpenBuiltinSession(s.ID) },
		})
	}
	return items
}

// modelInForce is the Model dropdown's pick, else the plugin default.
func (p *TicketChatPanel) modelInForce() string {
	if p.builtinModelSel != "" {
		return p.builtinModelSel
	}
	return p.builtinDefault
}

// takesImages reports whether the model in force takes images; before
// any chat.models reply it does.
func (p *TicketChatPanel) takesImages() bool {
	if p.builtinTiers == nil && p.builtinVision == nil && p.builtinVisionTiers == nil && len(p.builtinModels) == 0 && p.builtinDefault == "" {
		return true
	}
	return chatloop.ModelList{
		Default: p.builtinDefault, Vision: p.builtinVision, VisionTiers: p.builtinVisionTiers,
	}.TakesImages(p.modelInForce(), p.effectiveProfile().Tier)
}

// rebuildBuiltinMenu reinstalls the built-in menu when the panel is on the
// built-in backend, from the last fetched sessions.
func (p *TicketChatPanel) rebuildBuiltinMenu() {
	if p.currentBackend() != backendBuiltin || (p.TicketID() != "" && !p.sessionMode) {
		return
	}
	p.chat.SetPlusMenu(p.builtinMenuItems(p.lastSessions))
}

// SetFilePicker sets the host's "open file" dialog. onPick gets the chosen
// path, or "" when the person cancels. Nil (the default) means the panel
// offers no attach items. Setting it rebuilds the built-in menu.
func (p *TicketChatPanel) SetFilePicker(fn func(title string, filters []files.FileFilter, onPick func(path string))) {
	p.filePicker = fn
	p.rebuildBuiltinMenu()
}

// SetHostedInTabs says a tab strip around the panel owns "new chat" and
// the session list, so the built-in "+" menu leaves them out. Setting it
// rebuilds the built-in menu.
func (p *TicketChatPanel) SetHostedInTabs(on bool) {
	p.hostedInTabs = on
	p.rebuildBuiltinMenu()
}

const (
	maxAttachImage = 8 << 20
	maxAttachFile  = 256 << 10
)

func (p *TicketChatPanel) pickImage() {
	if p.filePicker == nil {
		return
	}
	p.filePicker("Add image", []files.FileFilter{{Label: "Images", Patterns: []string{"*.png", "*.jpg", "*.jpeg", "*.gif", "*.webp"}}}, p.attachPath)
}

func (p *TicketChatPanel) pickFile() {
	if p.filePicker == nil {
		return
	}
	p.filePicker("Add file", nil, p.attachPath)
}

// attachPath reads the picked file off the UI goroutine and stages it.
func (p *TicketChatPanel) attachPath(path string) {
	if path == "" {
		return
	}
	go func() {
		name := filepath.Base(path)
		typ := "application/octet-stream"
		if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); t != "" {
			typ, _, _ = strings.Cut(t, ";")
			typ = strings.TrimSpace(typ)
		}
		limit := maxAttachFile
		if strings.HasPrefix(typ, "image/") {
			limit = maxAttachImage
		}
		data, err := os.ReadFile(path)
		reason := ""
		switch {
		case err != nil:
			reason = "it could not be read"
		case len(data) > limit:
			reason = fmt.Sprintf("it is larger than %d KiB", limit>>10)
		}
		p.post(func() {
			if reason != "" {
				p.chat.AppendMessage(inputs.ChatRoleSystem, fmt.Sprintf("Could not add %s: %s.", name, reason))
				return
			}
			p.chat.Attach(inputs.ChatAttachment{Name: name, MIME: typ, Data: data})
		})
	}()
}

// filesUploader stores chat attachments as omni files in the chat folder.
type filesUploader struct{ client *gql.Client }

// Upload implements chatloop.Uploader.
func (u filesUploader) Upload(ctx context.Context, name, mime string, data []byte) (string, error) {
	return omnifs.NewFilesFS(u.client).UploadBytes(ctx, "chat", name, mime, data)
}

// BuiltinSessionID returns the conversation ticket id the built-in loop is on,
// "" before the first send of a new chat.
func (p *TicketChatPanel) BuiltinSessionID() string { return p.builtinSessionID }

// SubscribeBuiltinSessionOpened calls fn on the UI goroutine whenever the
// built-in loop creates a session. The returned function unsubscribes.
func (p *TicketChatPanel) SubscribeBuiltinSessionOpened(fn func(id, title string)) func() {
	if p.sessionOpenedSubs == nil {
		p.sessionOpenedSubs = map[int]func(id, title string){}
	}
	p.sessionOpenedSeq++
	k := p.sessionOpenedSeq
	p.sessionOpenedSubs[k] = fn
	return func() { delete(p.sessionOpenedSubs, k) }
}

// SetSessionLister substitutes the conversation list fetch: tests hand a
// fake, which applies synchronously. Nil clears back to no fetching —
// the menu stays "New chat" alone.
func (p *TicketChatPanel) SetSessionLister(fn func(ctx context.Context) ([]chatloop.Session, error)) {
	p.listSessionsFn = fn
	p.listSessionsSync = true
}

// EnableBuiltinSessions installs the live conversation lister (the
// store over the panel's endpoint and token, fetched when the menu is
// installed) and refreshes the menu, so the person's recent sessions
// list under "New chat". Called once the application registry reaches
// the panel; without it no session is ever fetched.
func (p *TicketChatPanel) EnableBuiltinSessions() {
	p.listSessionsFn = p.liveSessions
	p.listSessionsSync = false
	p.refreshBuiltinSessionsAsync()
}

// liveSessions lists the recent conversations over the panel's endpoint
// and token. Unsigned off loopback lists nothing — the sign-in gate owns
// that case, not the menu.
func (p *TicketChatPanel) liveSessions(ctx context.Context) ([]chatloop.Session, error) {
	endpoint, token := p.resolveEndpointToken()
	if endpoint == "" {
		return nil, nil
	}
	if token == "" && !ticketchat.IsLoopback(endpoint) {
		return nil, nil
	}
	return chatloop.NewStore(gql.New(endpoint, token)).ListSessions(ctx)
}

// refreshBuiltinSessionsAsync fetches the recent sessions and rebuilds
// the menu under "New chat". Nothing is fetched without a lister: the
// menu stays "New chat" alone. The live lister runs off the UI goroutine
// and posts back; any other lister (tests) applies synchronously.
// Failures stay silent — "New chat" alone beats a wrong list.
func (p *TicketChatPanel) refreshBuiltinSessionsAsync() {
	if p.currentBackend() != backendBuiltin {
		return
	}
	fn := p.listSessionsFn
	if fn == nil {
		return
	}
	if p.listSessionsSync {
		sessions, err := fn(context.Background())
		if err == nil {
			p.applyBuiltinSessions(sessions)
		}
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		sessions, err := fn(ctx)
		if err != nil {
			return
		}
		p.post(func() {
			if p.currentBackend() != backendBuiltin {
				return
			}
			p.applyBuiltinSessions(sessions)
		})
	}()
}

// applyBuiltinSessions rebuilds the built-in menu: "New chat" first,
// then at most ten sessions, newest first, titled (untitled when empty).
// Must run on the UI goroutine.
func (p *TicketChatPanel) applyBuiltinSessions(sessions []chatloop.Session) {
	p.lastSessions = sessions
	p.chat.SetPlusMenu(p.builtinMenuItems(sessions))
}

// OpenBuiltinSession continues an earlier session: the cached service is
// dropped, the transcript cleared, and the stored transcript loaded with
// Loop.Load, so the next send continues that conversation ticket. Must run
// on the UI goroutine; the load itself runs off it.
func (p *TicketChatPanel) OpenBuiltinSession(id string) {
	if strings.TrimSpace(id) == "" {
		return
	}
	p.teardown()
	p.chat.Clear()
	p.chat.SetSource(nil)
	p.clearTickets()
	p.builtinSvc = nil
	p.builtinSessionID = id
	p.rewireForBackend()
	p.refreshBuiltinModelsAsync()
	endpoint, token := p.resolveEndpointToken()
	if p.builtinSvcOverride != nil {
		if loop, ok := p.builtinSvcOverride.(*chatloop.Loop); ok {
			loop.SessionID = id
			p.loadBuiltinSession(loop)
		}
		return
	}
	loop := p.newBuiltinLoop(endpoint, token)
	if g, ok := p.builtinSvc.(*builtinGate); ok {
		g.setLoop(loop, endpoint, token)
	}
	p.loadBuiltinSession(loop)
}

// OpenHarnessSession shows the mci chat session ticketID in this panel: it selects the harness backend
// without starting a new session and binds the session's thread. It does nothing while the harness is not
// offered or a profile with a tier is in force. Must run on the UI goroutine.
func (p *TicketChatPanel) OpenHarnessSession(ticketID string) {
	ticketID = strings.TrimSpace(ticketID)
	if ticketID == "" {
		return
	}
	if p.effectiveProfile().Tier != "" || !p.harnessOffered() {
		return
	}
	p.backendSel = backendHarness
	p.teardown()
	// teardown leaves the previous thread's id in place; rewireForBackend
	// reads it to protect thread mode, so a rebind clears it first — the
	// bind below sets the new one.
	p.ticketID = ""
	p.chat.Clear()
	p.chat.SetSource(nil)
	p.clearTickets()
	p.rewireForBackend()
	p.bindSession(ticketID)
}

// SetPresenceOverride substitutes the harness-offered answer: nil (the
// default) probes presence as usual, true reports the harness offered,
// false reports it not. Pages-package tests use it to drive
// OpenHarnessSession; cards tests set presenceOverride directly.
func (p *TicketChatPanel) SetPresenceOverride(v *bool) { p.presenceOverride = v }

// loadBuiltinSession renders the loop's stored transcript into the panel,
// then fills the ticket strip from the rows' filed ids. The load runs off
// the UI goroutine; rendering posts back. A failure is one transcript
// line, never a teardown — the session stays bound so the next send can
// still continue it.
func (p *TicketChatPanel) loadBuiltinSession(loop *chatloop.Loop) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		msgs, err := loop.Load(ctx)
		p.post(func() {
			if err != nil {
				p.chat.AppendMessage(inputs.ChatRoleSystem, "Couldn't load that conversation: "+err.Error())
				return
			}
			for _, m := range msgs {
				idx := p.chat.AppendMessage(m.Role, m.Text)
				p.chat.SetMessage(idx, m)
			}
			p.refreshTickets()
		})
	}()
}

// newBuiltinChat clears the transcript and starts a new session: the
// cached service (and its loop's session id) is dropped so the next send
// files a fresh conversation ticket.
func (p *TicketChatPanel) newBuiltinChat() {
	p.teardown()
	p.chat.Clear()
	p.chat.SetSource(nil)
	p.clearTickets()
	p.builtinSvc = nil
	p.builtinSessionID = ""
	p.rewireForBackend()
	p.refreshBuiltinModelsAsync()
}

// refreshDropdowns rebuilds the composer's option bar: the Model dropdown
// when the built-in backend offers more than one model, and the Backend
// dropdown when the harness is offered. One or zero options means no
// dropdown — never a dead control. A profile with a tier in force shows
// neither: its seat names the model and it always runs built in.
func (p *TicketChatPanel) refreshDropdowns() {
	// Thread binds keep the composer's bar empty: backend and model are
	// session concepts, and the thread's Explain menu already owns its row.
	if p.TicketID() != "" && !p.sessionMode {
		p.chat.SetDropdowns(nil)
		return
	}
	if p.effectiveProfile().Tier != "" {
		p.chat.SetDropdowns(nil)
		return
	}
	if p.currentBackend() == backendHarness {
		if !p.harnessOffered() {
			p.chat.SetDropdowns(nil)
			return
		}
		p.chat.SetDropdowns([]inputs.ChatDropdown{{
			ID:       backendOptionID,
			Label:    "Backend",
			Options:  []string{backendBuiltinLabel, backendHarnessLabel},
			Selected: 1,
			OnChange: func(v string) { p.setBackend(backendFromLabel(v)) },
		}})
		return
	}
	var defs []inputs.ChatDropdown
	if len(p.builtinModels) > 1 {
		opts := make([]string, 0, len(p.builtinModels))
		sel := 0
		for i, m := range p.builtinModels {
			opts = append(opts, m.ID)
			if m.ID == p.builtinDefault {
				sel = i
			}
		}
		// A refetch must not move the person's pick: keep the live
		// selection (or the last committed one) when still offered, so
		// an Enter keystroke racing the fetch sends the chosen model.
		keep := p.chat.DropdownValue(modelOptionID)
		if keep == "" {
			keep = p.builtinModelSel
		}
		for i, o := range opts {
			if o == keep {
				sel = i
			}
		}
		defs = append(defs, inputs.ChatDropdown{
			ID:       modelOptionID,
			Label:    "Model",
			Options:  opts,
			Selected: sel,
			OnChange: func(v string) { p.builtinModelSel = v; p.rebuildBuiltinMenu() },
		})
	}
	if p.harnessOffered() {
		defs = append(defs, inputs.ChatDropdown{
			ID:       backendOptionID,
			Label:    "Backend",
			Options:  []string{backendBuiltinLabel, backendHarnessLabel},
			Selected: 0,
			OnChange: func(v string) { p.setBackend(backendFromLabel(v)) },
		})
	}
	if len(defs) == 0 {
		p.chat.SetDropdowns(nil)
		return
	}
	p.chat.SetDropdowns(defs)
}

// backendFromLabel maps the Backend dropdown value back to a backend.
func backendFromLabel(v string) string {
	if v == backendHarnessLabel {
		return backendHarness
	}
	return backendBuiltin
}

// fetchModelsOnce fills the Model dropdown on first composer activity.
// Construction and frame pumps never phone the chat plugin on their own.
func (p *TicketChatPanel) fetchModelsOnce() {
	if p.currentBackend() != backendBuiltin {
		return
	}
	p.typeFetchOnce.Do(func() { p.refreshBuiltinModelsAsync() })
}

// refreshBuiltinModelsAsync fills the Model dropdown from chat.models off
// the UI goroutine. A test listModelsFn applies synchronously.
func (p *TicketChatPanel) refreshBuiltinModelsAsync() {
	if p.currentBackend() != backendBuiltin {
		return
	}
	if p.listModelsFn != nil {
		list, err := p.listModelsFn(context.Background())
		if err == nil {
			p.applyModels(list)
		}
		return
	}
	// Capture the endpoint and token before leaving the UI goroutine (see
	// refreshPresenceAsync): the probe runs against these, not whatever a
	// later setter points at.
	endpoint, token := p.resolveEndpointToken()
	if endpoint == "" {
		return
	}
	if token == "" && !ticketchat.IsLoopback(endpoint) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		list, err := chatloop.NewModel(gql.New(endpoint, token)).Models(ctx)
		if err != nil {
			return
		}
		p.post(func() {
			if p.currentBackend() != backendBuiltin {
				return
			}
			p.applyModels(list)
		})
	}()
}

// builtinLister reports the chat.models list: the test fake when set, the
// live GQLModel otherwise.
func (p *TicketChatPanel) builtinLister(ctx context.Context) (chatloop.ModelList, error) {
	if p.listModelsFn != nil {
		return p.listModelsFn(ctx)
	}
	endpoint, token := p.resolveEndpointToken()
	return chatloop.NewModel(gql.New(endpoint, token)).Models(ctx)
}

// builtinPluginStatus reports the chat plugin's registration row: the test
// fake when set, the live chatloop.FetchPluginStatus otherwise.
func (p *TicketChatPanel) builtinPluginStatus(ctx context.Context) (chatloop.PluginStatus, error) {
	if p.pluginStatusFn != nil {
		return p.pluginStatusFn(ctx)
	}
	endpoint, token := p.resolveEndpointToken()
	return chatloop.FetchPluginStatus(ctx, gql.New(endpoint, token))
}

// builtinGateLine composes the one transcript line the gate posts when
// chat.models fails, from the server's own observation of the chat plugin
// (its plugins row) instead of one guessed cause. A status lookup that
// itself failed, or a plugin that is ready and connected, reports the
// chat.models error text.
func builtinGateLine(modelsErr error, st chatloop.PluginStatus, statusErr error) string {
	switch {
	case statusErr != nil:
		return "Couldn't reach the chat plugin: " + modelsErr.Error()
	case !st.Registered:
		return "The chat plugin is not installed for this group."
	case !st.Ready():
		return "The chat plugin can't answer yet: " + PluginStatusLine(st.Status, st.StatusMessage)
	case !st.Connected:
		return "The chat plugin is installed but not connected to the server."
	default:
		return "The chat plugin failed: " + modelsErr.Error()
	}
}

// builtinService returns the cached built-in ChatService, building the
// chatloop.Loop wrapper on first use.
func (p *TicketChatPanel) builtinService() inputs.ChatService {
	if p.builtinSvcOverride != nil {
		return &builtinGate{panel: p, loop: p.builtinSvcOverride}
	}
	if p.builtinSvc != nil {
		return p.builtinSvc
	}
	svc := &builtinGate{panel: p}
	p.builtinSvc = svc
	return svc
}

// newBuiltinLoop builds the production loop for endpoint and token under
// the profile in force: the transcript store and model turn over the
// shared plugin transport; the profile's tier, system prompt and step
// limit; its tool source over omni's /mcp as the signed-in person and the
// application's action tools (builtinTools); and approvals through the
// hosted chat's approval card. The assistant profile builds the loop the
// panel has always run: no tier, the package prompt and step limit, and
// omni's tools combined first-wins with the actions. Must run on the UI
// goroutine (the profile decision lives there).
func (p *TicketChatPanel) newBuiltinLoop(endpoint, token string) *chatloop.Loop {
	store, model, omni := p.builtinSeams(endpoint, token)
	prof := p.effectiveProfile()
	var up chatloop.Uploader = p.builtinUploader
	if up == nil && p.builtinTransport == nil {
		up = filesUploader{client: gql.New(endpoint, token)}
	}
	return &chatloop.Loop{
		Uploader: up,
		SessionOpened: func(id, title string) {
			p.post(func() {
				p.builtinSessionID = id
				for _, fn := range p.sessionOpenedSubs {
					fn(id, title)
				}
			})
		},
		Store:    store,
		Model:    model,
		Tools:    p.builtinTools(omni),
		Approver: &panelApprover{chat: p.chat, seq: &p.approveSeq},
		System:   prof.System,
		Tier:     prof.Tier,
		MaxSteps: prof.MaxSteps,
		// An opened earlier session continues here; empty creates on
		// first use, titled from the first message.
		SessionID: p.builtinSessionID,
	}
}

// builtinSeams returns the loop's transcript store, model turn and omni
// tool source: the test transport when set, else the live ones over
// endpoint and token.
func (p *TicketChatPanel) builtinSeams(endpoint, token string) (chatloop.Store, chatloop.Model, chatloop.ToolSource) {
	if p.builtinTransport != nil {
		return p.builtinTransport()
	}
	client := gql.New(endpoint, token)
	origin := strings.TrimSuffix(endpoint, "/query")
	return chatloop.NewStore(client), chatloop.NewModel(client), chatloop.NewMCPSource(origin, token)
}

// builtinTools is the built-in loop's tool source under the profile in
// force: Profile.Tools over omni's tools and the application's action
// tools. For the assistant that is omni's tools combined first-wins with
// the actions, so on a name clash the omni tool keeps the name and the
// action is left out (logged once); no registry means omni's tools alone.
// Must run on the UI goroutine.
func (p *TicketChatPanel) builtinTools(omni chatloop.ToolSource) chatloop.ToolSource {
	return p.effectiveProfile().Tools(omni, p.actionTools())
}

// actionTools is the application's action registry as a tool source, or
// nil when the panel has no registry.
func (p *TicketChatPanel) actionTools() chatloop.ToolSource {
	if p.actionReg == nil {
		return nil
	}
	return chatloop.NewActionSource(p.actionReg, p.chat, p.runOnUIAndWait)
}

// runOnUIAndWait runs fn on the UI goroutine and waits for it: action
// tools are called on a service goroutine, but the action registry lives
// on the UI goroutine only. The closure travels through the panel's
// pendingUI queue, drained by Update.
func (p *TicketChatPanel) runOnUIAndWait(fn func()) {
	done := make(chan struct{})
	p.post(func() {
		fn()
		close(done)
	})
	<-done
}

// builtinGate guards one built-in turn: the sign-in and chat-plugin gates
// post their one-line transcript notices and send nothing; the plugin
// gate names the chat plugin row's status. It delegates
// answered turns to the loop, built once per endpoint, credential and
// profile in force: a change of any of the three builds a new loop for
// the next message.
type builtinGate struct {
	panel *TicketChatPanel

	mu       sync.Mutex
	loop     inputs.ChatService
	endpoint string
	token    string
	profile  string
}

// Respond implements inputs.ChatService.
func (g *builtinGate) Respond(ctx context.Context, req inputs.ChatRequest, sink func(inputs.ChatChunk)) error {
	endpoint, token, list, ok := g.panel.builtinGate(ctx)
	if !ok {
		return nil
	}
	// The reply updates the profile decision on the UI goroutine, where
	// the decision lives, and this turn runs under the decision it
	// leaves: the first reply to list the tier already runs the profile.
	var loop inputs.ChatService
	var refuse error
	picked := make(chan struct{})
	g.panel.post(func() {
		g.panel.applyModels(list)
		if !g.panel.takesImages() {
			for _, a := range req.Attachments {
				if strings.HasPrefix(a.MIME, "image/") {
					refuse = fmt.Errorf("%s does not take images. Remove the image or pick another model.", g.panel.modelInForce())
					close(picked)
					return
				}
			}
		}
		loop = g.loopFor(endpoint, token)
		close(picked)
	})
	select {
	case <-picked:
	case <-ctx.Done():
		return ctx.Err()
	}
	if refuse != nil {
		return refuse
	}
	// A chunk that files a ticket asks the strip to re-read the ids; the
	// chunk lands in the Chat's queue first, and the refresh runs after
	// the Chat drained it — never on this goroutine.
	filing := func(ch inputs.ChatChunk) {
		sink(ch)
		if chunkFiles(ch) {
			g.panel.requestTicketsRefresh()
		}
	}
	err := loop.Respond(ctx, req, filing)
	// The turn may have created this session or moved it to the top, so
	// the menu's session list refetches for the next open; the strip
	// re-reads the finished turn's ids.
	g.panel.post(g.panel.refreshBuiltinSessionsAsync)
	g.panel.requestTicketsRefresh()
	return err
}

// loopFor returns the loop for endpoint and token under the profile in
// force, building a new one when any of the three changed since the last
// message. A profile change on the same endpoint and credential — the
// first chat.models reply listing the tier, or the tier disappearing —
// carries the session id over, so the conversation continues in the same
// conversation ticket. Must run on the UI goroutine.
func (g *builtinGate) loopFor(endpoint, token string) inputs.ChatService {
	prof := g.panel.effectiveProfile().Name
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.loop != nil && g.endpoint == endpoint && g.token == token && g.profile == prof {
		return g.loop
	}
	if g.panel.builtinSvcOverride != nil {
		g.loop = g.panel.builtinSvcOverride
	} else {
		loop := g.panel.newBuiltinLoop(endpoint, token)
		if old, ok := g.loop.(*chatloop.Loop); ok && old.SessionID != "" && g.endpoint == endpoint && g.token == token {
			loop.SessionID = old.SessionID
		}
		g.loop = loop
	}
	g.endpoint, g.token, g.profile = endpoint, token, prof
	return g.loop
}

// setLoop points the gate at loop for endpoint and token under the
// profile in force: opening an earlier session primes the freshly bound
// gate so the first send continues that session instead of rebuilding a
// new loop. Must run on the UI goroutine.
func (g *builtinGate) setLoop(loop inputs.ChatService, endpoint, token string) {
	prof := g.panel.effectiveProfile().Name
	g.mu.Lock()
	defer g.mu.Unlock()
	g.loop = loop
	g.endpoint, g.token, g.profile = endpoint, token, prof
}

// builtinGate checks the sign-in and chat-plugin gates, posting the
// one-line transcript notice on failure. When chat.models fails the
// plugin gate reads the chat row off plugins and names its status
// (builtinGateLine), so the line is the server's observation, not a
// guess. On success it returns the
// chat.models reply it fetched, which refreshes the Model dropdown and
// the profile decision before the turn. ok=false means the turn must send
// nothing.
func (p *TicketChatPanel) builtinGate(ctx context.Context) (endpoint, token string, list chatloop.ModelList, ok bool) {
	endpoint, token = p.resolveEndpointToken()
	if token == "" && !ticketchat.IsLoopback(endpoint) {
		p.post(func() {
			p.chat.AppendMessage(inputs.ChatRoleSystem, "Sign in to chat — open app settings and connect your account.")
		})
		return "", "", chatloop.ModelList{}, false
	}
	list, err := p.builtinLister(ctx)
	if err != nil {
		st, statusErr := p.builtinPluginStatus(ctx)
		line := builtinGateLine(err, st, statusErr)
		p.post(func() {
			p.chat.AppendMessage(inputs.ChatRoleSystem, line)
		})
		return "", "", chatloop.ModelList{}, false
	}
	return endpoint, token, list, true
}

// panelApprover asks the person through the hosted chat's approval card:
// one Approve/Deny row carrying the tool name, the one-line summary and
// the full arguments as detail. Only tools the loop may not run unasked
// reach here — writes, and read-only tools whose owner is not omni, mci
// or search (including none).
type panelApprover struct {
	chat *inputs.Chat
	seq  *int64
}

// Approve implements chatloop.Approver.
func (a *panelApprover) Approve(ctx context.Context, name, summary, detail string) (bool, error) {
	id := fmt.Sprintf("panel-approval-%d", atomic.AddInt64(a.seq, 1))
	return a.chat.AwaitApproval(ctx, inputs.ChatToolProposal{
		ID:      id,
		Name:    name,
		Summary: summary,
		Detail:  detail,
	})
}

// openBuiltinSession is the unexported spelling kept for in-package
// callers; it is OpenBuiltinSession.
func (p *TicketChatPanel) openBuiltinSession(id string) { p.OpenBuiltinSession(id) }
