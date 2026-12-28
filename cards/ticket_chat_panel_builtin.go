package cards

import (
	"context"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"example.com/garnish/app/chatbackend"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/server/gql"
	"example.com/omni/omnichat"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/llmchat"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/theme"
)

// The unbound panel answers through omnichat.Service (llmchat's turn
// loop over omni's /v1, /mcp and the chat plugin, running as the
// signed-in person).
const modelOptionID = "model"

// effectiveProfile is the profile in force — the one decision the
// service, the picker and the placeholder all read. A profile without
// a tier (assistant) is always in force. A profile with a tier is in
// force only while the chat plugin's last tiers read lists that tier;
// before any read, and whenever the read does not list it, the panel
// runs as the assistant — so a deployment whose plugin has no strong
// tier sees today's chat unchanged. Must run on the UI goroutine.
func (p *TicketChatPanel) effectiveProfile() chatprofiles.Profile {
	prof, ok := chatprofiles.Get(p.profile)
	if ok && (prof.Tier == "" || chatbackend.HasTier(p.builtinTiers, prof.Tier)) {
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

// applyModels records one models fetch: the model list for the
// picker and the tiers that decide which profile is in force. Every
// fetch the panel already makes lands here — before each built-in
// turn, on first composer activity — so the decision never needs a
// fetch of its own. A reply that changes the decision rewires the
// unbound panel. Must run on the UI goroutine.
func (p *TicketChatPanel) applyModels(models []inputs.ChatModel, tiers []string) {
	before := p.effectiveProfile().Name
	p.cachedModels = models
	p.builtinTiers = tiers
	if p.effectiveProfile().Tier != "" {
		p.chat.SetModels(nil)
	} else {
		p.chat.SetModels(models)
	}
	defer p.rebuildBuiltinMenu()
	if p.effectiveProfile().Name != before {
		p.rewireForProfile()
		return
	}
}

// rewireForProfile brings the unbound panel in line with the profile in
// force after it changed (SetProfile, or a tiers read that added or
// dropped the profile's tier): the placeholder and the built-in wiring.
// Thread mode (a bound ticket) ignores the profile. Must run on the UI
// goroutine.
func (p *TicketChatPanel) rewireForProfile() {
	if p.TicketID() != "" {
		return
	}
	p.chat.SetPlaceholder(p.sessionPlaceholder())
	p.ensureBuiltin()
}

// ensureBuiltin binds the omnichat service with the omni tool source
// and installs the built-in menu. Stop and clear travel the widget's
// service path. Approval decisions are wired in Build() to
// onApprovalDecided, so they reach the panel in every mode. SetActionRegistry
// binds the application's action registry once; this function does not
// re-bind it, so the `/` popup lists the registry's actions.
func (p *TicketChatPanel) ensureBuiltin() {
	p.chat.SetService(p.builtinService())
	p.chat.SetCompletionItems(nil)
	p.chat.SetCompletionSupplier(nil)
	p.setBuiltinMenu()
}

// onApprovalDecided handles a Chat approval decision (the Build() wire):
// an approval row arriving from the conversation (Meta["proposal"]) is
// answered by the service for the current conversation. Thread mode (a
// bound ticket) ignores decisions: the wire stays installed for the
// panel's life, but only the unbound panel's built-in service decides.
func (p *TicketChatPanel) onApprovalDecided(messageID string, allow bool) {
	if p.TicketID() != "" {
		return
	}
	p.approveFromRow(messageID, allow)
}

// approveFromRow decides one pending approval from its transcript row:
// the row's proposal id (Meta["proposal"], written by omnichat's load)
// goes to the gate's current omnichat.Service.Decide. Must run on the UI
// goroutine (it reads the transcript); the Decide call runs off it.
func (p *TicketChatPanel) approveFromRow(messageID string, allow bool) {
	var proposalID string
	for _, m := range p.chat.Messages() {
		if m.ID == messageID {
			proposalID = m.Meta["proposal"]
			break
		}
	}
	if proposalID == "" {
		return
	}
	g, ok := p.builtinSvc.(*builtinGate)
	if !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		g.mu.Lock()
		svc, ok := g.svc.(*omnichat.Service)
		g.mu.Unlock()
		if !ok {
			return
		}
		_ = svc.Decide(ctx, proposalID, allow)
	}()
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
func (p *TicketChatPanel) builtinMenuItems(sessions []omnichat.Conversation) []menus.MenuItem {
	var items []menus.MenuItem
	if p.filePicker != nil {
		img := menus.MenuItem{Label: "Add image", IconName: theme.IconImage, OnClick: p.pickImage}
		if !p.takesImages() {
			img.Disabled = true
			img.Detail = p.modelInForce() + " does not take images"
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

// modelInForce names the model the picker would send: the picker's
// choice, or the service default for a tier profile.
func (p *TicketChatPanel) modelInForce() string {
	if p.effectiveProfile().Tier != "" {
		return p.effectiveProfile().Tier
	}
	if m, _ := p.chat.ModelChoice(); m != "" {
		return m
	}
	return ""
}

// takesImages reports whether the model in force takes images. The
// model list carries no vision flag, so the panel keeps no second
// list: it assumes images are taken.
func (p *TicketChatPanel) takesImages() bool { return true }

// rebuildBuiltinMenu reinstalls the built-in menu for the unbound panel,
// from the last fetched sessions.
func (p *TicketChatPanel) rebuildBuiltinMenu() {
	if p.TicketID() != "" {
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

// BuiltinSessionID returns the conversation ticket id the built-in
// service is on, "" before the first send of a new chat.
func (p *TicketChatPanel) BuiltinSessionID() string {
	if g, ok := p.builtinSvc.(*builtinGate); ok {
		g.mu.Lock()
		defer g.mu.Unlock()
		if svc, ok := g.svc.(*omnichat.Service); ok && svc.ConversationID() != "" {
			return svc.ConversationID()
		}
	}
	return p.builtinSessionID
}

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
func (p *TicketChatPanel) SetSessionLister(fn func(ctx context.Context) ([]omnichat.Conversation, error)) {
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
func (p *TicketChatPanel) liveSessions(ctx context.Context) ([]omnichat.Conversation, error) {
	endpoint, token := p.resolveEndpointToken()
	if endpoint == "" {
		return nil, nil
	}
	if token == "" && !gql.IsLoopback(endpoint) {
		return nil, nil
	}
	return omnichat.NewStore(chatbackend.Config(endpoint, token)).List(ctx)
}

// refreshBuiltinSessionsAsync fetches the recent sessions and rebuilds
// the menu under "New chat". Nothing is fetched without a lister: the
// menu stays "New chat" alone. The live lister runs off the UI goroutine
// and posts back; any other lister (tests) applies synchronously.
// Failures stay silent — "New chat" alone beats a wrong list.
func (p *TicketChatPanel) refreshBuiltinSessionsAsync() {
	if p.TicketID() != "" {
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
			if p.TicketID() != "" {
				return
			}
			p.applyBuiltinSessions(sessions)
		})
	}()
}

// applyBuiltinSessions rebuilds the built-in menu: "New chat" first,
// then at most ten sessions, newest first, titled (untitled when empty).
// Must run on the UI goroutine.
func (p *TicketChatPanel) applyBuiltinSessions(sessions []omnichat.Conversation) {
	p.lastSessions = sessions
	p.chat.SetPlusMenu(p.builtinMenuItems(sessions))
}

// OpenBuiltinSession continues an earlier session: the cached service
// is dropped, the transcript cleared, and the stored conversation
// opened with omnichat.Service.Open, so the next send continues that
// conversation. Must run on the UI goroutine; the load itself runs
// off it.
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
	p.ensureBuiltin()
	p.refreshBuiltinModelsAsync()
	if p.builtinSvcOverride != nil {
		p.loadBuiltinSessionOverride(id)
		return
	}
	endpoint, token := p.resolveEndpointToken()
	svc := p.newBuiltinService(endpoint, token)
	if g, ok := p.builtinSvc.(*builtinGate); ok {
		g.setService(svc, endpoint, token)
	}
	p.loadBuiltinSession(svc, id)
}

// loadBuiltinSessionOverride renders a stored session through a test
// service override that exposes the open rows directly.
func (p *TicketChatPanel) loadBuiltinSessionOverride(id string) {
	if svc, ok := p.builtinSvcOverride.(interface {
		OpenBuiltinSession(id string) []inputs.ChatMessage
	}); ok {
		for _, m := range svc.OpenBuiltinSession(id) {
			idx := p.chat.AppendMessage(m.Role, m.Text)
			p.chat.SetMessage(idx, m)
		}
		p.refreshTickets()
	}
}

// loadBuiltinSession renders the service's stored rows into the
// panel, then fills the ticket strip from the rows' filed ids. The
// load runs off the UI goroutine; rendering posts back. A failure is
// one transcript line, never a teardown — the session stays bound so
// the next send can still continue it.
func (p *TicketChatPanel) loadBuiltinSession(svc *omnichat.Service, id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		msgs, err := svc.Open(ctx, id)
		p.post(func() {
			if err != nil {
				p.chat.AppendMessage(inputs.ChatRoleSystem, "Couldn't load that conversation: "+err.Error())
				return
			}
			for _, m := range chatbackend.NormalizeFiled(chatbackend.AugmentLoaded(msgs)) {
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
	p.ensureBuiltin()
	p.refreshBuiltinModelsAsync()
}

// fetchModelsOnce fills the model picker on first composer activity.
// Construction and frame pumps never phone the chat plugin on their own.
func (p *TicketChatPanel) fetchModelsOnce() {
	if p.TicketID() != "" {
		return
	}
	p.typeFetchOnce.Do(func() { p.refreshBuiltinModelsAsync() })
}

// refreshBuiltinModelsAsync fills the model picker from omnichat.Models
// off the UI goroutine, and reads the plugin's tiers. A test
// listModelsFn applies synchronously.
func (p *TicketChatPanel) refreshBuiltinModelsAsync() {
	if p.TicketID() != "" {
		return
	}
	if p.listModelsFn != nil {
		models, tiers, err := p.listModelsFn(context.Background())
		if err == nil {
			p.applyModels(models, tiers)
		}
		return
	}
	endpoint, token := p.resolveEndpointToken()
	if endpoint == "" {
		return
	}
	if token == "" && !gql.IsLoopback(endpoint) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		models, err := omnichat.Models(ctx, chatbackend.Config(endpoint, token))
		if err != nil {
			return
		}
		tiers, _ := chatbackend.ModelsTiers(ctx, gql.New(endpoint, token))
		p.post(func() {
			if p.TicketID() != "" {
				return
			}
			p.applyModels(models, tiers)
		})
	}()
}

// builtinService returns the cached built-in ChatService, building the
// gate around one omnichat.Service per panel on first use.
func (p *TicketChatPanel) builtinService() inputs.ChatService {
	if p.builtinSvcOverride != nil {
		return &builtinGate{panel: p, svc: p.builtinSvcOverride}
	}
	if p.builtinSvc != nil {
		return p.builtinSvc
	}
	svc := &builtinGate{panel: p}
	p.builtinSvc = svc
	return svc
}

// gateService returns the gate's current service, for tests.
func (g *builtinGate) gateService() inputs.ChatService {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.svc
}

// newBuiltinService builds one omnichat.Service for endpoint and token
// under the profile in force: the profile's system text (or the
// package prompt), step limit and tools over omni's /mcp plus the
// application's action tools, the hosted Chat as approver, and
// chatbackend.DefaultModel for a question that names no model. Must
// run on the UI goroutine (the profile decision lives there).
func (p *TicketChatPanel) newBuiltinService(endpoint, token string) *omnichat.Service {
	cfg := chatbackend.Config(endpoint, token)
	if p.builtinConfigFn != nil {
		cfg = p.builtinConfigFn(endpoint, token)
	}
	svc := omnichat.NewService(cfg)
	prof := p.effectiveProfile()
	system := prof.System
	if system == "" {
		system = chatbackend.SystemPrompt
	}
	svc.SetSystem(system)
	svc.SetMaxSteps(prof.MaxSteps)
	svc.SetDefaultModel(chatbackend.DefaultModel(prof.Tier))
	svc.SetTools(chatbackend.FiledTools(chatbackend.SortedTools(p.builtinTools(omnichat.NewToolSource(cfg)))))
	svc.SetApprover(p.chat)
	// The subscription lives in chatbackend: the service is a runtime
	// event source, not a widget, and a Subscribe<Signal> written by
	// hand in a cards file would be invisible to the designer.
	chatbackend.WatchSessionOpened(svc, func(id, title string) {
		p.post(func() {
			p.builtinSessionID = id
			for _, fn := range p.sessionOpenedSubs {
				fn(id, title)
			}
		})
	})
	return svc
}

// builtinTools is the built-in service's tool source under the profile
// in force: Profile.Tools over omni's tools and the application's
// action tools. Omni's tools come first, so on a name clash the omni
// tool keeps the name. Must run on the UI goroutine.
func (p *TicketChatPanel) builtinTools(omni llmchat.ToolSource) llmchat.ToolSource {
	return p.effectiveProfile().Tools(omni, p.actionTools())
}

// actionTools is the application's action registry as a tool source, or
// nil when the panel has no registry.
func (p *TicketChatPanel) actionTools() llmchat.ToolSource {
	if p.actionReg == nil {
		return nil
	}
	return llmchat.NewActionSource(p.actionReg, p.chat, p.runOnUIAndWait)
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

// inlineTextAttachments folds non-image attachments into the message
// text under a File <name>: fence, as the old loop did; images ride
// as ChatAttachments for the service to upload.
func inlineTextAttachments(req inputs.ChatRequest) (inputs.ChatRequest, error) {
	text := req.Text
	var images []inputs.ChatAttachment
	for _, a := range req.Attachments {
		if strings.HasPrefix(a.MIME, "image/") {
			images = append(images, a)
			continue
		}
		if !utf8.Valid(a.Data) {
			return req, fmt.Errorf("%s is not an image or a text file", a.Name)
		}
		if len(a.Data) > maxAttachFile {
			return req, fmt.Errorf("%s is larger than %d KB", a.Name, maxAttachFile>>10)
		}
		fence := inlineFence(string(a.Data))
		text += "\n\nFile " + a.Name + ":\n" + fence + "\n" + string(a.Data) + "\n" + fence
	}
	req.Text = text
	req.Attachments = images
	return req, nil
}

func inlineFence(content string) string {
	run, longest := 0, 0
	for _, r := range content {
		if r == '`' {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", max(3, longest+1))
}

// builtinGate guards one built-in turn: the sign-in and chat-plugin gates
// post their one-line transcript notices and send nothing; the plugin
// gate names the chat plugin row's status. It delegates answered turns
// to one omnichat.Service, built once per endpoint, credential and
// profile in force: a change of any of the three builds a new service
// for the next message.
type builtinGate struct {
	panel *TicketChatPanel

	mu          sync.Mutex
	svc         inputs.ChatService
	endpoint    string
	token       string
	profile     string
	pendingOpen string
}

// Respond implements inputs.ChatService.
func (g *builtinGate) Respond(ctx context.Context, req inputs.ChatRequest, sink func(inputs.ChatChunk)) error {
	endpoint, token, models, tiers, ok := g.panel.builtinGate(ctx)
	if !ok {
		return nil
	}
	var err error
	req, err = inlineTextAttachments(req)
	if err != nil {
		return err
	}
	// The fetch updates the profile decision on the UI goroutine,
	// where the decision lives, and this turn runs under the
	// decision it leaves: the first fetch listing the tier already
	// runs the profile.
	var svc inputs.ChatService
	picked := make(chan struct{})
	g.panel.post(func() {
		g.panel.applyModels(models, tiers)
		svc = g.serviceFor(endpoint, token)
		close(picked)
	})
	select {
	case <-picked:
	case <-ctx.Done():
		return ctx.Err()
	}
	// A profile change rebuilt the service: reopen the conversation
	// the old service was on before the first send.
	g.mu.Lock()
	pending := g.pendingOpen
	g.pendingOpen = ""
	g.mu.Unlock()
	if pending != "" {
		if svc, ok := svc.(*omnichat.Service); ok {
			if _, err := svc.Open(ctx, pending); err != nil {
				return err
			}
		}
	}
	ts := chatbackend.NewTurnSink(sink)
	filing := func(ch inputs.ChatChunk) {
		ts.Sink(ch)
		if chunkFiles(ch) {
			g.panel.requestTicketsRefresh()
		}
	}
	err = svc.Respond(ctx, req, filing)
	if err == nil {
		ts.Finish()
	}
	g.panel.post(g.panel.refreshBuiltinSessionsAsync)
	g.panel.requestTicketsRefresh()
	return err
}

// serviceFor returns the service for endpoint and token under the
// profile in force, building a new one when any of the three changed
// since the last message. A profile change on the same endpoint and
// credential carries the conversation over, reopened on the next
// send. Must run on the UI goroutine.
func (g *builtinGate) serviceFor(endpoint, token string) inputs.ChatService {
	prof := g.panel.effectiveProfile().Name
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.svc != nil && g.endpoint == endpoint && g.token == token && g.profile == prof {
		return g.svc
	}
	if g.panel.builtinSvcOverride != nil {
		g.svc = g.panel.builtinSvcOverride
	} else {
		if old, ok := g.svc.(*omnichat.Service); ok && old.ConversationID() != "" && g.endpoint == endpoint && g.token == token {
			g.pendingOpen = old.ConversationID()
		}
		g.svc = g.panel.newBuiltinService(endpoint, token)
	}
	g.endpoint, g.token, g.profile = endpoint, token, prof
	return g.svc
}

// setService points the gate at svc for endpoint and token under the
// profile in force: opening an earlier session primes the freshly
// bound gate so the first send continues that session instead of
// rebuilding a new service. Must run on the UI goroutine.
func (g *builtinGate) setService(svc inputs.ChatService, endpoint, token string) {
	prof := g.panel.effectiveProfile().Name
	g.mu.Lock()
	defer g.mu.Unlock()
	g.svc = svc
	g.endpoint, g.token, g.profile = endpoint, token, prof
	g.pendingOpen = ""
}

// builtinGate checks the sign-in and chat-plugin gates, posting the
// one-line transcript notice on failure. When the models fetch fails
// the plugin gate reads the chat row off plugins and names its status
// (builtinGateLine), so the line is the server's observation, not a
// guess. On success it returns the model list and tiers it fetched,
// which refresh the picker and the profile decision before the turn.
// ok=false means the turn must send nothing.
func (p *TicketChatPanel) builtinGate(ctx context.Context) (endpoint, token string, models []inputs.ChatModel, tiers []string, ok bool) {
	endpoint, token = p.resolveEndpointToken()
	if token == "" && !gql.IsLoopback(endpoint) {
		p.post(func() {
			p.chat.AppendMessage(inputs.ChatRoleSystem, "Sign in to chat — open app settings and connect your account.")
		})
		return "", "", nil, nil, false
	}
	models, tiers, err := p.modelsFetch(ctx, endpoint, token)
	if err != nil {
		st, statusErr := p.builtinPluginStatus(ctx)
		line := builtinGateLine(err, st, statusErr)
		p.post(func() {
			p.chat.AppendMessage(inputs.ChatRoleSystem, line)
		})
		return "", "", nil, nil, false
	}
	return endpoint, token, models, tiers, true
}

// builtinModels fetches the model list and the plugin's tiers: the
// test fake when set, the live omni routes otherwise.
func (p *TicketChatPanel) modelsFetch(ctx context.Context, endpoint, token string) ([]inputs.ChatModel, []string, error) {
	if p.listModelsFn != nil {
		return p.listModelsFn(ctx)
	}
	models, err := omnichat.Models(ctx, chatbackend.Config(endpoint, token))
	if err != nil {
		return nil, nil, err
	}
	tiers, _ := chatbackend.ModelsTiers(ctx, gql.New(endpoint, token))
	return models, tiers, nil
}

// builtinPluginStatus reports the chat plugin's registration row: the
// test fake when set, the live chatbackend.FetchPluginStatus otherwise.
func (p *TicketChatPanel) builtinPluginStatus(ctx context.Context) (chatbackend.PluginStatus, error) {
	if p.pluginStatusFn != nil {
		return p.pluginStatusFn(ctx)
	}
	endpoint, token := p.resolveEndpointToken()
	return chatbackend.FetchPluginStatus(ctx, gql.New(endpoint, token))
}

// builtinGateLine composes the one transcript line the gate posts when
// the models fetch fails, from the server's own observation of the
// chat plugin (its plugins row) instead of one guessed cause. A
// status lookup that itself failed, or a plugin that is ready and
// connected, reports the models error text.
func builtinGateLine(modelsErr error, st chatbackend.PluginStatus, statusErr error) string {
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

// openBuiltinSession is the unexported spelling kept for in-package
// callers; it is OpenBuiltinSession.
func (p *TicketChatPanel) openBuiltinSession(id string) { p.OpenBuiltinSession(id) }
