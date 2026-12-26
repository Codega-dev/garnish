package cards

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/chatclient"
	"example.com/garnish/app/chatloop"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/chattickets"
	"example.com/garnish/app/mcipresence"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/ticketchat"
	"example.com/garnish/chatpanel"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
)

// sessionBackend is the mci chat session surface the panel needs for its
// unbound mode: Open/Send/Stop/Approve/Compact/List over the shared gql
// plugin transport. *chatclient.Client satisfies it; tests substitute a
// fake so session flows stay headless.
type sessionBackend interface {
	Open(ctx context.Context, title, executor, model string) (string, error)
	Send(ctx context.Context, ticketID, text string, attachments []string, scope, skill string) (int, error)
	Stop(ctx context.Context, ticketID string) error
	Approve(ctx context.Context, ticketID, proposalID string, allow, remember bool) error
	Compact(ctx context.Context, ticketID string) error
	List(ctx context.Context, includeArchived bool) ([]chatclient.Session, error)
	File(ctx context.Context, ticketID, title, scope, skill string) (string, error)
	Commands(ctx context.Context) ([]chatclient.CommandOption, error)
}

// TicketChatPanel is a chat that just works: a hosted glimmer Chat with a
// permanent composer (plus button, input, send). A host binds a ticket
// thread through SetRecordID (the same record-binding entry point other
// cards expose); with no ticket the first send opens a per-user mci chat
// session and keeps sending there. There is no connection form — the
// endpoint and token always fall back to app settings. Endpoint and token
// overrides exist only as API setters (tests, escape hatches), never as
// inspector props — tokens must never reach saved docs.
//
// It lives in garnish, not glimmer: endpoints, tokens, and tickets are
// downstream concepts, and glimmer's Chat stays backend-agnostic.
//
// The chat's drawer (its composer accessory, declared in the glimmer file)
// holds a ChatTickets strip: the tickets this conversation created. The
// ids come from the transcript, not a link query — every row's
// Meta["filed"] (chattickets.MetaFiled), which mci writes on harness rows
// and the built-in loop writes on a mutate tool row that created rows —
// so both backends fill it the same way. The ids are re-read after each
// built-in chunk that carries the key, at turn end, after a stored session
// loads and on the bound source's changes; a changed list loads its
// tickets (chattickets.Load, off the UI goroutine, one load at a time).
// While the strip shows a ticket, Update reloads it every
// ticketsPollInterval by comparing a timestamp — no goroutine, no ticker —
// so a ticket a worker moves updates; a load that changes nothing repaints
// nothing. A cleared or switched transcript empties the strip.
//
// **invariant:** at most one live source exists — binding tears down the
// previous source (Watch ctx, subscription, Chat binding) before building
// the next, so a repoint never double-feeds the transcript.
// **invariant:** background results (post/explain/session outcomes, auth
// failures, ticket loads) reach widgets only through pendingUI, drained by
// Update on the UI goroutine — the Assistant page discipline.
// **invariant:** the strip shows the last load whose id list is still the
// transcript's: a load started for another list (before New chat, a
// session switch, or a newer filing) is dropped when it lands.
type TicketChatPanel struct {
	*core.BaseWidget

	chat *inputs.Chat
	// tickets is the drawer's strip of the tickets the transcript filed.
	tickets *ChatTickets
	// ticketIDs is the transcript's filed ids as last read, ticketsWant
	// their comma-joined key, and ticketsLoadedFor the key the shown set
	// was loaded for. ticketsPrint fingerprints the shown set, so an equal
	// load changes nothing.
	ticketIDs        []string
	ticketsWant      string
	ticketsLoadedFor string
	ticketsPrint     string
	// ticketsLoading/ticketsAgain keep one load in flight: a refresh asked
	// for mid-load runs once more after it.
	ticketsLoading bool
	ticketsAgain   bool
	// ticketsPolledAt is when the last load landed; Update reloads once
	// ticketsPollInterval has passed while a ticket shows.
	ticketsPolledAt time.Time
	// ticketsRefreshDue asks Update to re-read the ids after the hosted
	// Chat has drained its queues this frame (a built-in chunk lands there,
	// not in pendingUI). ticketsChangedAt keeps re-reading them each frame
	// for a moment after a bound-source change, while its re-page lands.
	// The zero value means no settle window is armed.
	ticketsRefreshDue bool
	ticketsChangedAt  time.Time
	ticketsSrcUnsub   func()
	// ticketsExec substitutes the loader's GraphQL executor in tests; nil
	// uses a client over the panel's endpoint and token.
	ticketsExec chattickets.Executor
	ticketOpen  core.Publisher[chattickets.Ticket]

	// endpoint and token override app settings when non-blank. Set via
	// setters only — there is no visible form — so production traffic
	// always reads app settings while tests can point at a fake server.
	endpoint string
	token    string
	// ticketID is the bound ticket, or "" when unbound. Thread mode binds
	// it via SetRecordID; session mode binds the ticket Open returns.
	ticketID string

	// sessionMode routes sends through the agent backend instead of posting
	// plain comments. A host SetRecordID always means thread mode; the
	// panel enters session mode only by opening its own session.
	sessionMode bool

	// backend is the mci session client. Nil means the live client over
	// app settings; tests inject a fake.
	sessionSvc sessionBackend

	pendingUI chan func()

	src          *ticketchat.TicketChatSource
	stopWatch    context.CancelFunc
	header       *gqlsource.RecordSource
	headerUnsub  func()
	stopUnsub    func()
	approveUnsub func()
	compactUnsub func()
	exec         *gql.Client

	// title/desc mirror the header record's latest fetch — the context
	// Explain summarizes with. Updated on the UI goroutine via Poll.
	title string
	desc  string

	// backendSel names the session-mode backend: backendBuiltin (the
	// default) or backendHarness. "" means builtin — an absent key keeps
	// today's behavior. Thread mode (a bound ticket) ignores it.
	backendSel string
	// harnessLive is the last async mcipresence probe result: whether the
	// harness option is offered. Tests override it with presenceOverride.
	harnessLive      bool
	presenceOverride *bool
	// builtinModels caches the chat.models list for the Model dropdown;
	// builtinDefault is the plugin's default model id, builtinModelSel
	// the person's committed pick (kept across refetches).
	builtinModels   []chatloop.ModelOption
	builtinDefault  string
	builtinModelSel string
	// builtinTiers is the seats the last chat.models reply listed; nil
	// before any reply. A profile with a tier is in force only while they
	// include it (effectiveProfile).
	builtinTiers []string
	// builtinVision and builtinVisionTiers are the last reply's Vision
	// and VisionTiers: which models and seats take images.
	builtinVision      []string
	builtinVisionTiers []string
	// builtinUploader is a test seam for the loop's Uploader; nil means
	// the live filesUploader.
	builtinUploader chatloop.Uploader
	// filePicker is the host's open-file dialog (SetFilePicker); nil
	// offers no attach items.
	filePicker func(title string, filters []files.FileFilter, onPick func(path string))
	// hostedInTabs drops "New chat" and the sessions from the built-in
	// menu (SetHostedInTabs).
	hostedInTabs bool
	// sessionOpenedSubs are the SubscribeBuiltinSessionOpened callbacks.
	sessionOpenedSubs map[int]func(id, title string)
	sessionOpenedSeq  int
	// listModelsFn substitutes the chat.models fetch in tests; nil runs
	// the live GQLModel over app settings.
	listModelsFn func(ctx context.Context) (chatloop.ModelList, error)
	// pluginStatusFn is the test seam for the chat plugin's registration
	// row, read when chat.models fails; nil runs the live
	// chatloop.FetchPluginStatus over gql.New(endpoint, token).
	pluginStatusFn func(ctx context.Context) (chatloop.PluginStatus, error)
	// builtinSvcOverride substitutes the built-in ChatService in tests;
	// nil builds the live chatloop.Loop.
	builtinSvcOverride inputs.ChatService
	// builtinTransport substitutes the built-in loop's transcript store,
	// model turn and omni tool source in tests; nil builds them over the
	// endpoint and token. Unlike builtinSvcOverride, which replaces the
	// loop whole, the loop is still built from the profile in force.
	builtinTransport func() (chatloop.Store, chatloop.Model, chatloop.ToolSource)
	// builtinSvc is the cached built-in service bound via SetService.
	builtinSvc inputs.ChatService
	// approveSeq mints ChatToolProposal ids for the built-in approver.
	approveSeq int64
	// typeFetchOnce fires the lazy Model fetch on first composer input.
	typeFetchOnce sync.Once

	// threadErrFor is the ticket a thread fetch failure was already reported
	// for: fetch errors surface once per binding as a transcript system line
	// so a dead thread says why instead of showing blank gray.
	threadErrFor string
	// pendingFailedPost holds the failure line for a post that failed
	// while a re-page was in flight: the re-page rebuilds the transcript
	// from the server rows, sweeping the marked echo or the system line
	// in the same Update. Update restores it after the chat drains.
	pendingFailedPost string

	// actionReg is the application's action registry for local chat
	// actions: the `/` popup rows (via Chat.SetActions) and the action
	// tools the built-in loop offers the model. Nil means the panel
	// behaves as it did before local actions existed — no popup rows,
	// omni tools only. Set via SetActionRegistry, never as an inspector
	// prop.
	actionReg *action.Registry
	// listSessionsFn lists the recent conversations for the built-in menu:
	// a test fake via SetSessionLister, the live store via
	// EnableBuiltinSessions. Nil fetches nothing — the menu stays "New
	// chat" alone, so panels that never opt in phone nothing.
	listSessionsFn func(ctx context.Context) ([]chatloop.Session, error)
	// listSessionsSync applies listSessionsFn synchronously (test fakes);
	// the live lister runs off the UI goroutine instead.
	listSessionsSync bool
	// builtinSessionID is the conversation ticket id the built-in loop continues;
	// "" means create on first use, titled from the first message. Set by
	// opening an earlier session, cleared by starting a new chat.
	builtinSessionID string
	// lastSessions is the last session list the built-in menu applied.
	lastSessions []chatloop.Session

	// profile names the chat profile (app/chatprofiles) the page set in
	// its glimmer file through the Profile feature; "" is the assistant.
	// Set via SetProfile only — no setting or menu changes it at run time.
	profile string
}

// NewTicketChatPanel creates an unbound panel: an empty transcript with a
// live plus menu. The host binds a thread with SetRecordID, or the user
// just types — the first send opens a per-user session. The constructor
// takes only the id so it round-trips cleanly through the designer's code
// generator.
func NewTicketChatPanel(id string) *TicketChatPanel {
	p := &TicketChatPanel{
		BaseWidget: core.NewBaseWidget(id),
		pendingUI:  make(chan func(), 16),
	}
	p.SetSelf(p)
	p.Build()
	p.chat, _ = core.FindByID(p, p.ID()+".chat").(*inputs.Chat)
	chatpanel.ComposerTooltips(p.chat)
	// The ticket picker is mounted here, not in Build(): a widget handed to
	// a slot is wiring, which the designer does not model.
	p.chat.SetComposerAccessory(NewChatTickets(p.ID() + ".tickets"))
	p.tickets, _ = p.chat.ComposerAccessory().(*ChatTickets)
	p.tickets.SubscribeOpenRequested(func(t chattickets.Ticket) {
		if strings.TrimSpace(t.ID) != "" {
			p.ticketOpen.Publish(t)
		}
	})

	p.chat.SubscribeSend(p.routeSend)
	p.rewireForBackend()
	p.refreshPresenceAsync()
	// The Model dropdown fills on first composer activity, not at
	// construction: building the panel must not phone the chat plugin —
	// shell startup with no one typing starts no handler call.
	p.chat.SubscribeKeyDown(func(*core.KeyEvent) { p.fetchModelsOnce() })
	return p
}

// Update drains background results marshalled off the network goroutines,
// polls the header record source, and pumps the hosted Chat's own Poll so
// its subscription queue drains even when the panel sits outside a walked
// widget tree (tests, popups) — a second drain per frame under the live
// tree walk is a harmless no-op.
func (p *TicketChatPanel) Update() {
	for {
		select {
		case fn := <-p.pendingUI:
			fn()
		default:
			goto drained
		}
	}
drained:
	if p.header != nil {
		p.header.Poll()
	}
	if p.chat != nil {
		p.chat.Update()
	}
	p.restoreFailedPost()
	p.reportThreadError()
	p.updateTickets()
}

// restoreFailedPost re-appends the failure line for a post whose mark was
// swept by a re-page that landed in the same Update. It runs after the
// chat drained, so the line lands on the rebuilt transcript instead of
// being swept with the next one; a line already present is left alone.
func (p *TicketChatPanel) restoreFailedPost() {
	line := p.pendingFailedPost
	if line == "" {
		return
	}
	// One-shot: the restore is for this Update only. Clear the hold
	// now so a later re-page cannot resurrect a stale failure line.
	p.pendingFailedPost = ""
	if p.chat == nil {
		return
	}
	for _, m := range p.chat.Messages() {
		if m.Text == line || strings.Contains(m.Text, "not sent") {
			return
		}
	}
	p.chat.AppendMessage(inputs.ChatRoleSystem, line)
}

// reportThreadError posts the thread's fetch failure once per binding. Runs
// on the UI goroutine from Update, after the polls above delivered.
func (p *TicketChatPanel) reportThreadError() {
	s := p.src
	if s == nil {
		return
	}
	tid := s.TicketID()
	if tid == "" || tid == p.threadErrFor {
		return
	}
	if err := s.PageError(); err != nil {
		p.threadErrFor = tid
		p.chat.AppendMessage(inputs.ChatRoleSystem, "Couldn't load thread: "+err.Error())
	}
}

// post marshals fn back to the UI thread (run by Update).
func (p *TicketChatPanel) post(fn func()) { p.pendingUI <- fn }

// SetMaxHeight caps the hosted chat's height so the transcript scrolls
// internally and follows new messages (glimmer pin-to-bottom) instead of
// growing the panel to full content height and pushing replies below the
// fold of whatever scrolls the host column. h <= 0 clears the cap.
func (p *TicketChatPanel) SetMaxHeight(h int) {
	if h < 0 {
		h = 0
	}
	p.chat.Base().SetMaxSize(0, h)
}

// SetActionRegistry gives the panel the application's action registry:
// the chat lists the registry's available actions in its `/` popup (both
// backends — glimmer merges action rows with the harness's mci command
// rows) and the built-in loop offers them to the model as tools. A nil
// registry detaches: the panel behaves as it does today. Must run on the
// UI goroutine.
func (p *TicketChatPanel) SetActionRegistry(reg *action.Registry) {
	p.actionReg = reg
	p.chat.SetActions(reg)
}

// SetProfile names the chat profile (app/chatprofiles). "" and an
// unknown name mean the assistant profile.
//
// It only records the name and rewires the session backend: it never
// phones the chat plugin, so a page that sets a profile while it builds
// starts no network call. Must run on the UI goroutine.
func (p *TicketChatPanel) SetProfile(name string) {
	prof, ok := chatprofiles.Get(name)
	if !ok {
		prof, _ = chatprofiles.Get(chatprofiles.Assistant)
	}
	if prof.Name == p.Profile() {
		return
	}
	backend := p.currentBackend()
	p.profile = prof.Name
	p.rewireForProfile(backend)
}

// Profile returns the name of the panel's chat profile: "assistant"
// unless a page set another.
func (p *TicketChatPanel) Profile() string {
	if p.profile == "" {
		return chatprofiles.Assistant
	}
	return p.profile
}

// SetEndpointURL presets the endpoint override (used on Connect instead of
// app settings). Empty restores the settings fallback. A test seam and
// escape hatch — there is no visible form.
func (p *TicketChatPanel) SetEndpointURL(url string) { p.endpoint = url }

// SetAPIToken presets the token override. Empty falls back to the settings
// token, and empty-plus-empty posts anonymously (loopback needs nothing).
func (p *TicketChatPanel) SetAPIToken(token string) { p.token = token }

// SetTicketID presets the ticket without connecting — call Connect to bind.
// Prefer SetRecordID, which sets and connects in one step.
func (p *TicketChatPanel) SetTicketID(id string) { p.ticketID = id }

// SetRecordID binds the panel to id's ticket thread: the record-binding
// entry point other cards expose (SetRow/SetRecordID). Thread sends post
// plain comments. Empty unbinds. Safe to call repeatedly; a repoint tears
// the previous thread down first.
func (p *TicketChatPanel) SetRecordID(id string) {
	p.ticketID = id
	p.sessionMode = false
	p.Connect()
}

// EndpointURL returns the endpoint override text.
func (p *TicketChatPanel) EndpointURL() string { return strings.TrimSpace(p.endpoint) }

// TicketID returns the bound ticket id, or "" when unbound.
func (p *TicketChatPanel) TicketID() string { return strings.TrimSpace(p.ticketID) }

// Chat returns the hosted transcript for hosts that need it (tests,
// programmatic sends).
func (p *TicketChatPanel) Chat() *inputs.Chat { return p.chat }

// backend returns the mci session client: the injected fake in tests, the
// live client over app settings in production.
func (p *TicketChatPanel) backend() sessionBackend {
	if p.sessionSvc != nil {
		return p.sessionSvc
	}
	return chatclient.New(gql.ClientFromAppSettings())
}

// resolveEndpointToken resolves the thread endpoint and token (blank → app
// settings), normalizing the URL.
func (p *TicketChatPanel) resolveEndpointToken() (endpoint, token string) {
	endpoint = gql.NormalizeEndpoint(p.EndpointURL())
	if endpoint == "" {
		endpoint = gql.NormalizeEndpoint(appsettings.Load().ServerURL)
	}
	token = strings.TrimSpace(p.token)
	if token == "" {
		token = appsettings.Load().DataToken()
	}
	return endpoint, token
}

// Connect (re)binds the panel's ticket thread: tears down any previous
// source and binds the TicketID thread for plain-comment sends. Safe to
// call repeatedly; a blank ticket unbinds. Session mode never calls this —
// it binds through bindSession instead.
func (p *TicketChatPanel) Connect() {
	p.teardown()
	endpoint, token := p.resolveEndpointToken()
	ticketID := p.TicketID()
	if endpoint == "" {
		p.fail("No server URL — set serverURL in app settings.")
		return
	}
	p.clearTickets()
	if ticketID == "" {
		p.chat.Clear()
		p.chat.SetPlaceholder(p.sessionPlaceholder())
		p.chat.SetSource(nil)
		p.rewireForBackend()
		return
	}
	// Thread mode renders the ticket thread, never the built-in service:
	// detach it so composer sends publish through the Send path below.
	p.chat.SetService(nil)

	src := ticketchat.New(ticketchat.Config{
		Endpoint: endpoint,
		APIKey:   token,
		TicketID: ticketID,
	})
	src.SetAuthFailFn(func() {
		p.post(func() { p.fail("Server rejected the token (401) — check the API token in app settings.") })
	})
	ctx, stop := context.WithCancel(context.Background())
	p.stopWatch = stop
	p.src = src

	p.chat.SetSource(src)
	p.watchTicketsOf(src)
	src.Activate()
	go src.Watch(ctx)

	// The header record follows the same introspection gate as the plugins
	// cards: servers predate the Tickets.description column, and one
	// unknown field fails the whole query — title included. So the header
	// builds after one background introspection round-trip, selecting
	// description only when the live schema carries it.
	p.bindHeaderAsync(src, endpoint, token, ticketID)

	p.exec = gql.New(endpoint, token)
	p.chat.SetSource(src)
	p.chat.SetPlaceholder("Ask about this ticket.")
	p.chat.SetPlusMenu([]menus.MenuItem{{Label: "Explain ticket", OnClick: func() { p.explain() }}})
	if p.compactUnsub != nil {
		p.compactUnsub()
		p.compactUnsub = nil
	}
}

// bindHeaderAsync fetches the header record after one background
// introspection round-trip, then posts the bind to the UI goroutine. The
// bound source guard drops it when torn down or repointed mid-flight.
// Shared by thread and session binds so both transcripts open with the
// ticket framing.
func (p *TicketChatPanel) bindHeaderAsync(bound *ticketchat.TicketChatSource, endpoint, token, ticketID string) {
	go func() {
		withDesc := serverTicketsHasDescription(endpoint, token)
		p.post(func() {
			if p.src != bound {
				return // torn down or repointed while introspecting
			}
			p.bindHeader(endpoint, token, ticketID, withDesc)
		})
	}()
}

// bindHeader binds the ticket header record: title plus description when
// the live schema carries it (see serverTicketsHasDescription). Runs on
// the UI goroutine; bindHeaderAsync posts it there after introspection.
func (p *TicketChatPanel) bindHeader(endpoint, token, ticketID string, withDesc bool) {
	fields := []string{"title"}
	if withDesc {
		fields = append(fields, "description")
	}
	header := gqlsource.NewRecord(gqlsource.RecordConfig{
		Endpoint: endpoint,
		APIKey:   token,
		Query:    "tickets",
		Fields:   fields,
	})
	p.header = header
	p.headerUnsub = header.Changes().Subscribe(func(struct{}) {
		row := header.Row()
		if row == nil {
			return
		}
		p.title = gqlsource.FormatRecordValue(row, "title")
		p.desc = gqlsource.FormatRecordValue(row, "description")
		if s := p.src; s != nil {
			s.SetTicket(ticketID, p.title, p.desc)
		}
	})
	header.SetID(ticketID)
}

// serverTicketsHasDescription reports whether the live schema carries the
// Tickets.description column. Any failure reads as absent — the thread
// still binds on the title, it just shows no description — mirroring the
// plugins page's config-column gate.
func serverTicketsHasDescription(endpoint, token string) bool {
	client := gql.New(endpoint, token)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	raw, err := client.Execute(ctx,
		`{ __type(name: "Tickets") { fields { name } } }`, nil)
	if err != nil {
		return false
	}
	var resp struct {
		Type struct {
			Fields []struct {
				Name string `json:"name"`
			} `json:"fields"`
		} `json:"__type"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return false
	}
	for _, f := range resp.Type.Fields {
		if f.Name == "description" {
			return true
		}
	}
	return false
}

// loadCommands fetches the slash table for autocomplete once the user
// types "/". Failures stay silent — no popup beats a wrong one.
func (p *TicketChatPanel) loadCommands() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmds, err := p.backend().Commands(ctx)
		if err != nil {
			return
		}
		items := make([]inputs.CompletionItem, 0, len(cmds))
		for _, c := range cmds {
			items = append(items, inputs.CompletionItem{Name: c.Name, Usage: c.Usage})
		}
		p.post(func() { p.chat.SetCompletionItems(items) })
	}()
}

// routeSend is the single send path, subscribed once at construction.
// Thread mode (a host SetRecordID, or a SetTicketID preset) posts a plain
// comment, reviving the thread when torn down; otherwise the turn goes to
// the per-user agent session (opened on demand). Must run on the UI
// goroutine.
func (p *TicketChatPanel) routeSend(sub inputs.ChatSubmission) {
	// Session mode always routes through the agent backend (reopening
	// when torn down); otherwise a bound ticket posts a plain comment
	// (reviving the thread when torn down), and a fresh panel opens a
	// per-user session on the first send.
	if p.sessionMode {
		if p.src == nil || p.TicketID() == "" {
			p.submitSession(sub)
			return
		}
		text := strings.TrimSpace(sub.Text)
		refs := sessionAttachmentRefs(sub.Attachments)
		if text == "" && len(refs) == 0 {
			return
		}
		p.sendToSession(text, refs)
		return
	}
	if p.TicketID() == "" {
		p.submitSession(sub)
		return
	}
	p.send(p.exec, sub.Text)
}

// setSessionMenu installs the unbound panel's plus menu: the actions that
// work with no ticket bound. Thread mode replaces it with Explain on bind.
func (p *TicketChatPanel) setSessionMenu() {
	p.chat.SetPlusMenu([]menus.MenuItem{
		{Label: "Commands…", OnClick: func() { p.chat.SetComposerText("/") }},
		{Label: "File as ticket", OnClick: p.fileAsTicket},
	})
}

// send posts text as a ticket comment. Must run on the UI goroutine; the
// comment returns through the subscription, never appended locally. A post
// failure is a transcript system line, never a teardown: the connection is
// fine, only the write failed, so the thread stays bound. When unbound (an
// earlier failure tore the source down), Connect revives the session from
// the bound ticket first; the spinner covers the whole attempt so the
// running state is always visible.
func (p *TicketChatPanel) send(exec *gql.Client, text string) {
	if p.src == nil {
		p.Connect()
	}
	// Optimistic echo: the message appears instantly, backend or not. The
	// post's re-page replaces the whole transcript, swapping this
	// placeholder for the server row; on failure it is marked in place (or
	// a system line when a reload already swept it away).
	echoIdx := p.chat.AppendMessage(inputs.ChatRoleUser, text)
	echoID := ""
	if msgs := p.chat.Messages(); echoIdx >= 0 && echoIdx < len(msgs) {
		echoID = msgs[echoIdx].ID
	}
	p.chat.SetBusy(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var err error
		asking := false
		if s := p.src; s != nil {
			err = s.Post(ctx, exec, text)
			if err == nil {
				// Re-page now: the comment must appear even when the
				// subscription event is delayed or lost.
				s.Refresh()
				if ticketchat.IsQuestion(text) && mcipresence.Available(ctx, exec) {
					asking = true
					p.askMCI(exec, s.TicketID(), text)
				}
			}
		} else {
			err = fmt.Errorf("not connected")
		}
		p.post(func() {
			// Busy stays engaged while mci answers so the progress wheel
			// covers the whole minutes-long turn; askMCI clears it.
			if err == nil && asking {
				return
			}
			p.chat.SetBusy(false)
			if err == nil {
				return
			}
			// A re-page may land later in this Update and rebuild
			// the transcript, sweeping the marked echo or the
			// system line just appended. Hold the fallback line
			// for restoreFailedPost, which re-appends after the
			// chat drains when neither survived.
			p.pendingFailedPost = "Post failed: " + err.Error()
			if !p.markEchoFailed(echoID, text, err) {
				p.chat.AppendMessage(inputs.ChatRoleSystem, p.pendingFailedPost)
			}
		})
	}()
}

// mciChatTimeout bounds one answer turn: a local model answer is minutes,
// not seconds. Busy stays engaged (set by send) for the whole turn so the
// composer's progress wheel covers the wait; this clears it.
const mciChatTimeout = 8 * time.Minute

// askMCI routes one question to mci for an answer. Runs off the send path
// so posting stays fast: the answer arrives as mci's comment through the
// thread subscription (plus an explicit re-page). Discussion never reaches
// here - the IsQuestion gate above and mci's own router seed agree on what
// counts as a question. Outcome lines only touch the ticket asked about:
// a repoint mid-answer leaves the new thread alone.
func (p *TicketChatPanel) askMCI(exec *gql.Client, ticketID, question string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), mciChatTimeout)
		defer cancel()
		raw, rpcErr := exec.PluginCall(ctx, "mci.chat", map[string]any{"ticketId": ticketID, "question": question})
		ignored := false
		if rpcErr == nil {
			var out struct {
				Answer  string `json:"answer"`
				Ignored bool   `json:"ignored"`
			}
			if jerr := json.Unmarshal(raw, &out); jerr != nil {
				rpcErr = jerr
			} else {
				ignored = out.Ignored
			}
		}
		p.post(func() {
			p.chat.SetBusy(false)
			if rpcErr != nil {
				if s := p.src; s == nil || s.TicketID() != ticketID {
					return
				}
				p.chat.AppendMessage(inputs.ChatRoleSystem, "mci couldn't answer: "+rpcErr.Error())
				return
			}
			if ignored {
				return
			}
			if s := p.src; s != nil && s.TicketID() == ticketID {
				s.Refresh()
			}
		})
	}()
}

// markEchoFailed rewrites the optimistic echo in place with its failure,
// so the error sits where the user looks. Reports whether the echo was
// still present (a reload may already have replaced it with server rows).
func (p *TicketChatPanel) markEchoFailed(echoID, text string, err error) bool {
	if echoID == "" {
		return false
	}
	msgs := p.chat.Messages()
	for i, m := range msgs {
		if m.ID == echoID {
			p.chat.SetMessageText(i, text+"\n\n— not sent: "+err.Error())
			return true
		}
	}
	return false
}

// explain summarizes the current thread through mci.explain and appends
// the answer ephemerally (never posted as a comment). Must run on the UI
// goroutine.
func (p *TicketChatPanel) explain() {
	exec := p.exec
	if exec == nil {
		return
	}
	thread := p.chat.Messages() // snapshot on the UI goroutine before leaving it
	title, desc := p.title, p.desc
	p.chat.SetBusy(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		summary, err := ticketchat.ExplainViaMCI(ctx, exec, title, desc, thread)
		p.post(func() {
			if err != nil {
				p.fail("Explain failed: " + err.Error())
			} else {
				p.chat.AppendMessage(inputs.ChatRoleAssistant, summary)
			}
			p.chat.SetBusy(false)
		})
	}()
}

// submitSession sends sub through the per-user agent session, opening it on
// demand. The user echo arrives through the thread subscription — never
// appended locally — mirroring the Assistant page. Must run on the UI
// goroutine; network runs off it.
//
// This is the harness path: built-in sends travel the ChatService bound by
// ensureBuiltin and never publish through Send, so they never reach here.
func (p *TicketChatPanel) submitSession(sub inputs.ChatSubmission) {
	text := strings.TrimSpace(sub.Text)
	refs := sessionAttachmentRefs(sub.Attachments)
	if text == "" && len(refs) == 0 {
		return
	}
	endpoint, token := p.resolveEndpointToken()
	if endpoint == "" {
		p.chat.AppendMessage(inputs.ChatRoleSystem, "No server URL — set serverURL in app settings.")
		return
	}
	if token == "" && !gql.IsLoopback(endpoint) {
		p.chat.AppendMessage(inputs.ChatRoleSystem, "Sign in to chat — open app settings and connect your account.")
		return
	}
	p.chat.SetBusy(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		id, err := p.backend().Open(ctx, "Chat", "", "")
		if err != nil {
			p.post(func() {
				p.chat.AppendMessage(inputs.ChatRoleSystem, "Open session failed: "+err.Error())
				p.chat.SetBusy(false)
			})
			return
		}
		p.post(func() { p.bindSession(id) })
		p.post(func() { p.sendToSession(text, refs) })
	}()
}

// sendToSession posts text to the bound agent session and clears busy when
// the ticket returns to idle. Must run on the UI goroutine.
func (p *TicketChatPanel) sendToSession(text string, refs []string) {
	ticketID := p.TicketID()
	if ticketID == "" {
		return
	}
	p.chat.SetBusy(true)
	every, limit := trackIdleInterval, trackIdleTimeout
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := p.backend().Send(ctx, ticketID, text, refs, "general", "build")
		if err != nil {
			p.post(func() {
				p.chat.AppendMessage(inputs.ChatRoleSystem, "Send failed: "+err.Error())
				p.chat.SetBusy(false)
			})
			return
		}
		p.trackIdle(ticketID, every, limit)
	}()
}

// trackIdleInterval is the session-state poll cadence and
// trackIdleTimeout bounds one turn's busy state. Vars (not consts) so
// tests can compress time; production keeps the patient values. Read them on
// the UI goroutine and hand them to the workers, which outlive a test.
var (
	trackIdleInterval = 500 * time.Millisecond
	trackIdleTimeout  = 5 * time.Minute
)

// trackIdle clears busy when the session ticket returns to idle, polling
// the session list. Consecutive list failures clear busy with a system
// line instead of spinning until the context times out: a dead server
// must never hold the progress wheel. The timeout itself also clears
// busy with a note — a turn blocked longer than that (e.g. waiting on an
// approval) must not pin the wheel forever; deciding or stopping still
// resolves the turn server-side. Runs off the UI goroutine; every widget
// mutation goes through post.
func (p *TicketChatPanel) trackIdle(ticketID string, every, limit time.Duration) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), limit)
		defer cancel()
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		failures := 0
		for {
			select {
			case <-ctx.Done():
				p.post(func() {
					if p.TicketID() == ticketID {
						p.chat.AppendMessage(inputs.ChatRoleSystem, "No reply yet — the turn may still be running.")
						p.chat.SetBusy(false)
					}
				})
				return
			case <-ticker.C:
				sessions, err := p.backend().List(ctx, false)
				if err != nil {
					failures++
					if failures >= 6 {
						p.post(func() {
							if p.TicketID() == ticketID {
								p.chat.AppendMessage(inputs.ChatRoleSystem, "Connection lost while waiting for a reply.")
								p.chat.SetBusy(false)
							}
						})
						return
					}
					continue
				}
				failures = 0
				for _, s := range sessions {
					if s.TicketID == ticketID && strings.EqualFold(strings.TrimSpace(s.State), "idle") {
						p.post(func() {
							if p.TicketID() == ticketID {
								p.chat.SetBusy(false)
							}
						})
						return
					}
				}
			}
		}
	}()
}

// bindSession binds the opened agent session's thread for rendering and
// routes future sends through it. Must run on the UI goroutine.
func (p *TicketChatPanel) bindSession(ticketID string) {
	// Harness sessions render the ticket thread: the built-in service
	// stays detached so sends publish through the Send path.
	p.chat.SetService(nil)
	p.teardown()
	endpoint, token := p.resolveEndpointToken()
	src := ticketchat.New(ticketchat.Config{
		Endpoint: endpoint,
		APIKey:   token,
		TicketID: ticketID,
	})
	ctx, stop := context.WithCancel(context.Background())
	p.stopWatch = stop
	p.src = src
	p.exec = gql.New(endpoint, token)
	p.ticketID = ticketID
	p.sessionMode = true
	p.clearTickets()
	p.chat.SetSource(src)
	p.watchTicketsOf(src)
	src.Activate()
	go src.Watch(ctx)
	// Session transcripts open with no header: the session title ("Chat")
	// is a placeholder, not content. Thread binds keep the record header.
	p.chat.SetPlaceholder(p.sessionPlaceholder())
	p.setSessionMenu()
	if p.stopUnsub == nil {
		p.stopUnsub = p.chat.SubscribeStop(func() {
			id := p.TicketID()
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				_ = p.backend().Stop(ctx, id)
			}()
		})
	}
	if p.approveUnsub == nil {
		p.approveUnsub = p.chat.SubscribeApprovalDecided(func(messageID string, allow bool) {
			p.approveFromRow(messageID, allow)
		})
	}
	if p.compactUnsub == nil {
		p.compactUnsub = p.chat.SubscribeCompactRequest(p.compactSession)
	}
}

// approveFromRow decides one pending tool proposal from its transcript row:
// the row's proposal id (Meta, written by the thread source) goes to
// Approve with remember=false. The verdict arrives through the
// subscription — the row is never decided locally. Must run on the UI
// goroutine (it reads the transcript); the Approve call runs off it.
func (p *TicketChatPanel) approveFromRow(messageID string, allow bool) {
	ticketID := p.TicketID()
	if ticketID == "" || !p.sessionMode {
		return
	}
	var proposalID string
	for _, m := range p.chat.Messages() {
		if m.ID == messageID {
			proposalID = m.Meta["proposalId"]
			break
		}
	}
	if proposalID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = p.backend().Approve(ctx, ticketID, proposalID, allow, false)
	}()
}

// compactSession compacts the active agent session into its description.
// Must run on the UI goroutine.
func (p *TicketChatPanel) compactSession() {
	ticketID := p.TicketID()
	if ticketID == "" || !p.sessionMode {
		p.chat.AppendMessage(inputs.ChatRoleSystem, "No session yet — send a message first.")
		return
	}
	p.chat.SetBusy(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		err := p.backend().Compact(ctx, ticketID)
		p.post(func() {
			if err != nil {
				p.chat.AppendMessage(inputs.ChatRoleSystem, "Compact failed: "+err.Error())
			} else {
				p.chat.AppendMessage(inputs.ChatRoleSystem, "Compacted the session into its description.")
			}
			p.chat.SetBusy(false)
		})
	}()
}

// fileAsTicket files the session's conversation as a Task in "open" via
// the mci.chat.file tool: the server files its stored thread, so the
// transcript never leaves the client. Tagged general/build. Must run on
// the UI goroutine; filing runs off it.
func (p *TicketChatPanel) fileAsTicket() {
	ticketID := p.TicketID()
	if ticketID == "" || !p.sessionMode {
		p.chat.AppendMessage(inputs.ChatRoleSystem, "Nothing to file — chat first.")
		return
	}
	p.chat.SetBusy(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		// Success needs no local line: mci posts the filing to the thread
		// (with the ticket id in data.filed), and the thread is the record.
		_, err := p.backend().File(ctx, ticketID, "", "general", "build")
		p.post(func() {
			if err != nil {
				p.chat.AppendMessage(inputs.ChatRoleSystem, "Make ticket failed: "+err.Error())
			}
			p.chat.SetBusy(false)
		})
	}()
}

// sessionAttachmentRefs converts staged attachments to the server's string
// refs: the display names. Binary upload is future work; the names keep
// the turn honest about what rode along instead of silently dropping files.
func sessionAttachmentRefs(atts []inputs.ChatAttachment) []string {
	out := make([]string, 0, len(atts))
	for _, att := range atts {
		name := strings.TrimSpace(att.Name)
		if name == "" {
			name = "attachment"
		}
		out = append(out, name)
	}
	return out
}

// Close tears the live binding down and unbinds the transcript — the
// teardown half of Connect, for hosts that retire the panel (page
// teardown) and for tests. Safe with nothing bound.
func (p *TicketChatPanel) Close() {
	p.teardown()
	p.chat.SetSource(nil)
}

// teardown drops the live binding: subscription ctx, source, header, Chat
// attachment, the stop/approval/compact subscriptions session mode
// installed, the ticket strip's watch of the source, and the busy state — a repointed or closed panel must never
// inherit a spinning wheel with no tracker left to clear it; the next
// send re-arms busy itself. Idempotent; safe with nothing bound. The send
// subscription is permanent (subscribed once at construction), so
// repoints never double-post.
func (p *TicketChatPanel) teardown() {
	if p.stopWatch != nil {
		p.stopWatch()
		p.stopWatch = nil
	}
	if p.src != nil {
		p.src.Close()
		p.src = nil
	}
	if p.headerUnsub != nil {
		p.headerUnsub()
		p.headerUnsub = nil
	}
	if p.stopUnsub != nil {
		p.stopUnsub()
		p.stopUnsub = nil
	}
	if p.approveUnsub != nil {
		p.approveUnsub()
		p.approveUnsub = nil
	}
	if p.compactUnsub != nil {
		p.compactUnsub()
		p.compactUnsub = nil
	}
	if p.ticketsSrcUnsub != nil {
		p.ticketsSrcUnsub()
		p.ticketsSrcUnsub = nil
	}
	p.ticketsChangedAt = time.Time{}
	p.header = nil
	p.title, p.desc = "", ""
	p.sessionMode = false
	p.pendingFailedPost = ""
	p.chat.SetBusy(false)
}

// fail reports msg as a transcript system line. The thread is torn down;
// the host rebinds with SetRecordID (or the user sends, opening a session)
// to retry.
func (p *TicketChatPanel) fail(msg string) {
	p.teardown()
	p.chat.SetSource(nil)
	p.chat.AppendMessage(inputs.ChatRoleSystem, msg)
}

// ticketsPollInterval is how often a strip showing tickets reloads them,
// so a worker moving a ticket shows up; ticketsLoadTimeout bounds one load.
// ticketsSettle is how long after a bound-source change the ids are
// re-read each frame, while the source's re-page lands in the transcript.
const (
	ticketsPollInterval = 20 * time.Second
	ticketsLoadTimeout  = 15 * time.Second
	ticketsSettle       = 5 * time.Second
)

// Tickets returns the drawer's ticket strip.
func (p *TicketChatPanel) Tickets() *ChatTickets { return p.tickets }

// SubscribeTicketOpenRequested registers fn for a ticket title link
// activated in the drawer, with the ticket's id and storage kind; MainPage
// raises the Tickets page with it open. Returns an unsubscribe handle.
func (p *TicketChatPanel) SubscribeTicketOpenRequested(fn func(id, kind string)) func() {
	return p.ticketOpen.Subscribe(func(t chattickets.Ticket) { fn(t.ID, t.Kind) })
}

// transcriptFiledIDs collects every row's filed ids in transcript order,
// duplicates collapsed.
func transcriptFiledIDs(msgs []inputs.ChatMessage) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range msgs {
		for _, id := range chattickets.FiledIDs(m.Meta) {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// chunkFiles reports whether a built-in chunk carries a filed key.
func chunkFiles(ch inputs.ChatChunk) bool {
	for _, r := range ch.Rows {
		if r.Meta[chattickets.MetaFiled] != "" {
			return true
		}
	}
	return false
}

// requestTicketsRefresh asks Update to re-read the transcript's ids once
// the hosted Chat has drained this frame. Safe from any goroutine: it only
// posts.
func (p *TicketChatPanel) requestTicketsRefresh() {
	p.post(func() { p.ticketsRefreshDue = true })
}

// watchTicketsOf refreshes the strip on each change of the bound source:
// harness and thread rows carry mci's filed key. Must run on the UI
// goroutine; teardown unsubscribes.
func (p *TicketChatPanel) watchTicketsOf(src *ticketchat.TicketChatSource) {
	if p.ticketsSrcUnsub != nil {
		p.ticketsSrcUnsub()
	}
	p.ticketsSrcUnsub = src.Changes().Subscribe(func(data.Change[inputs.ChatMessage]) {
		p.ticketsChangedAt = time.Now()
	})
	// Binding re-pages the transcript without a change event.
	p.ticketsChangedAt = time.Now()
}

// updateTickets is the strip's per-frame step, run by Update after the
// hosted Chat drained: a refresh asked for since the last frame, the
// settle window after a source change, and the reload poll while tickets
// show. With nothing asked and nothing due it reads nothing.
func (p *TicketChatPanel) updateTickets() {
	if p.ticketsRefreshDue {
		p.ticketsRefreshDue = false
		p.refreshTickets()
	}
	if !p.ticketsChangedAt.IsZero() {
		if time.Since(p.ticketsChangedAt) > ticketsSettle {
			p.ticketsChangedAt = time.Time{}
		}
		p.refreshTickets()
	}
	if p.tickets.Tickets().Count() > 0 && !p.ticketsLoading &&
		!p.ticketsPolledAt.IsZero() && time.Since(p.ticketsPolledAt) >= ticketsPollInterval {
		p.loadTickets(p.ticketIDs)
	}
}

// refreshTickets re-reads the transcript's filed ids and loads their
// tickets when the list changed or a poll is due. No ids empties the strip
// and sends no query. Must run on the UI goroutine.
func (p *TicketChatPanel) refreshTickets() {
	ids := transcriptFiledIDs(p.chat.Messages())
	key := strings.Join(ids, ",")
	p.ticketIDs, p.ticketsWant = ids, key
	if len(ids) == 0 {
		p.ticketsLoadedFor = ""
		p.applyTickets(chattickets.Set{})
		return
	}
	due := !p.ticketsPolledAt.IsZero() && time.Since(p.ticketsPolledAt) >= ticketsPollInterval
	if key == p.ticketsLoadedFor && !due {
		return
	}
	p.loadTickets(ids)
}

// clearTickets empties the strip for a cleared or switched transcript; a
// load still in flight lands for an id list no longer wanted and is
// dropped. Must run on the UI goroutine.
func (p *TicketChatPanel) clearTickets() {
	p.ticketIDs, p.ticketsWant, p.ticketsLoadedFor = nil, "", ""
	p.ticketsPolledAt = time.Time{}
	p.applyTickets(chattickets.Set{})
}

// loadTickets loads ids off the UI goroutine and posts the result back.
// One load runs at a time; a refresh asked for meanwhile runs after it. A
// failed load keeps what is shown — the list goes stale, it does not
// vanish — and the next poll tries again.
func (p *TicketChatPanel) loadTickets(ids []string) {
	if len(ids) == 0 {
		return
	}
	if p.ticketsLoading {
		p.ticketsAgain = true
		return
	}
	exec := p.ticketsExec
	if exec == nil {
		endpoint, token := p.resolveEndpointToken()
		if endpoint == "" {
			return
		}
		exec = gql.New(endpoint, token)
	}
	p.ticketsLoading = true
	ids = append([]string(nil), ids...)
	key := strings.Join(ids, ",")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), ticketsLoadTimeout)
		defer cancel()
		set, err := chattickets.Load(ctx, exec, ids)
		p.post(func() {
			p.ticketsLoading = false
			p.ticketsPolledAt = time.Now()
			if err == nil && key == p.ticketsWant {
				p.ticketsLoadedFor = key
				p.applyTickets(set)
			}
			if p.ticketsAgain {
				p.ticketsAgain = false
				p.refreshTickets()
			}
		})
	}()
}

// applyTickets shows set when it differs from what is shown.
func (p *TicketChatPanel) applyTickets(set chattickets.Set) {
	fp := ticketsFingerprint(set)
	if fp == p.ticketsPrint {
		return
	}
	p.ticketsPrint = fp
	p.tickets.SetTickets(set)
}

// ticketsFingerprint renders everything the strip shows of a set, so an
// unchanged load is a no-op.
func ticketsFingerprint(set chattickets.Set) string {
	var b strings.Builder
	var walk func(ts []chattickets.Ticket, depth int)
	walk = func(ts []chattickets.Ticket, depth int) {
		for _, t := range ts {
			b.WriteString(strings.Join([]string{
				t.ID, t.Title, t.Kind, t.State, string(t.Category),
				strconv.Itoa(t.EpicNumber), strconv.Itoa(depth),
			}, "\x1f"))
			b.WriteString("\x1e")
			walk(t.Children, depth+1)
		}
	}
	walk(set.Roots, 0)
	return b.String()
}
