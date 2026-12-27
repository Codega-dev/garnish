package pages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/chatclient"
	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/models"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/omniblocks"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/servernotices"
	"example.com/garnish/app/session"
	"example.com/garnish/app/themestate"
	"example.com/garnish/app/voice"
	"example.com/garnish/app/voicecmd"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/command"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/menus"
	"github.com/ricochet2200/glimmer/nav"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// MainPage is the root widget. It owns the action registry and the
// project-wide widget catalog, runs Build() to install the shell (today
// a vertical TabView nav rail; any AppShell chrome), and wires the
// sub-pages together at boot. Each
// sub-page declares its verbs once and binds handlers onto the registry;
// MainPage itself owns no save / open / undo bodies. App-level services
// live in env (HostEnv), threaded into pages at Wire time; all navigation
// goes through the AppShell interface so a re-skinned Build boots.
//
// **invariant:** the embedded *core.BaseWidget gives MainPage the Widget
// contract; Build() (main_page.glimmer.go) populates its subtree.
type MainPage struct {
	*core.BaseWidget
	commands *action.Registry
	registry *catalog.Registry
	// Fonts may be nil when no Google Fonts API key is configured.
	Fonts     *fontstore.Env
	filesPage *Files
	wikiPage  *Wiki
	// designer backs the window-close unsaved-changes aggregate
	// (HasUnsavedChanges / SaveAllForClose); captured at boot alongside
	// the other page wirings.
	designer *Designer
	// shell is the top-level navigation container (nav rail + content
	// stack). All routing goes through the AppShell interface — page
	// indices, never rail indices — so the chrome can be swapped
	// (rail / top-tabs / drawer) without touching the pages.
	shell *inputs.AppShell
	// server works on the projects of the server, in the browser build; nil on the
	// desktop, where a project is a folder.
	server *ServerProject
	// hotkey is the global voice hotkey, held while mci is present so its
	// message-loop goroutine stays registered. Nil while mci is absent —
	// the hotkey drives the voice-command controller, whose answers only
	// mci produces, so it registers only while mci is attached (see
	// wirePresence).
	hotkey voiceHotkey
	// newVoiceHotkey builds the system-wide hotkey updateVoiceHotkey
	// registers. Nil means defaultVoiceHotkey (voice.HotkeySupported gates
	// the platform, so only Windows registers); tests substitute a fake.
	newVoiceHotkey func() (voiceHotkey, bool)
	// presence tracks whether mci is attached. While absent the dev-only
	// tabs stay hidden and the voice hotkey stays unregistered, per the
	// no-dead-controls rule; both follow the watcher without a restart.
	presence *PresenceWatcher
	// voiceUI carries the presence probe's advisory deliveries back to the
	// UI thread; Update drains it.
	voiceUI chan func()
	// voiceCtrl is the voice-command controller the hotkey and the in-app
	// F8 hold key drive; nil while mci is absent or capture is
	// unsupported.
	voiceCtrl *voicecmd.Controller
	// voiceUnsub removes voiceCtrl's event subscriber.
	voiceUnsub func()
	// voiceHeld records an F8 hold in flight: the key-down that started a
	// recording, ended by its key-up. The handlers sit on the shell root
	// (wireVoiceHoldKey), so the key works wherever focus is.
	voiceHeld bool
	// voiceReqs carries the controller's RunOnUI requests (its goroutines
	// wait for each to run) to the UI thread; Update drains it. Unbuffered
	// on purpose: a request runs the moment the UI picks it up.
	voiceReqs chan func()
	// voiceStopped is closed when the shell goes away, so a controller
	// goroutine still waiting on RunOnUI runs its closure inline instead of
	// hanging on a dead UI loop. voiceBridgeDone guards the one close.
	voiceStopped    chan struct{}
	voiceBridgeDone bool
	// voiceSeams substitutes the controller's collaborators in tests; nil
	// fields mean the real ones (see newVoiceController).
	voiceSeams voiceCmdSeams
	// voiceMic is the top bar's mic button, resolved at boot by id; nil
	// while the layout holds no such button.
	voiceMic *inputs.Button
	// voiceCaption is the top bar's caption label the voice events write
	// their heard and outcome text to; nil while the layout holds no such
	// label.
	voiceCaption *inputs.Label
	// voiceUndo is the top bar's Undo button, visible only while a posted
	// caption carries a voice edit to undo; nil while the layout holds no
	// such button.
	voiceUndo *inputs.Button
	// voiceCaptionTimer arms the caption's expiry; nil while no caption is
	// up. voiceCaptionTTL substitutes the expiry in tests; zero waits the
	// default.
	voiceCaptionTimer *time.Timer
	voiceCaptionTTL   time.Duration
	// voiceUndoUnsub tears down the canvas watch that retires the caption
	// once the document moves; nil while no undoable caption is up.
	voiceUndoUnsub func()
	// voiceHistory is the history popover last shown (one of
	// voiceEmptyPopover and voicePanelPopover, built on the entry's first
	// click); voiceHistoryOpen tracks Show against the popover's own
	// dismiss path.
	voiceHistory     *inputs.Popover
	voiceHistoryOpen bool
	// voiceHistoryPanel is the popover's session content: the project's
	// voice-session chat panel, built on the entry's first click.
	voiceHistoryPanel *cards.TicketChatPanel
	// voiceEmptyPopover and voicePanelPopover are the two history
	// popovers, one per content: the empty-state caption (voiceEmptyLabel)
	// and the session's chat panel. voiceHistory points at whichever is
	// shown.
	voiceEmptyPopover *inputs.Popover
	voicePanelPopover *inputs.Popover
	voiceEmptyLabel   *inputs.Label
	// voiceSessionProbe substitutes the voice-session id read in tests;
	// nil reads the session state.
	voiceSessionProbe func() string
	// paletteDialog is the dialog the command palette last opened into —
	// Show detaches the dialog from the tree, so the pointer is how the
	// tests reach the shown paper. nil until the first open.
	paletteDialog *dialogs.Dialog
	// env groups the app-level services built once here and threaded into
	// pages at Wire time: commands, shell toast sink, shell alert strip,
	// ambient ticket selection, and fonts. One struct so the next service
	// joins the struct, not every Wire signature.
	env HostEnv
	// ApplyWindowTitle presents the computed window title on the OS
	// window. Set by the launcher (cmd/garnish owns the ebiten driver;
	// pages must not import it); nil disables title updates, so tests
	// and embeds boot without a window.
	ApplyWindowTitle func(string)
	// startupProject is the --project override (name or path) parsed in
	// cmd/garnish. Empty means "restore the session".
	startupProject string
	// sessionRestored gates the main-shell PageChanged wire (shellPageChanged):
	// set by wireSessionRestore immediately after session.Load(), so changes
	// made while the app boots cannot overwrite the session about to be
	// restored, while the restore's own shell.Select still saves.
	sessionRestored bool
	// saveSessionHook substitutes saveSession in tests for shellPageChanged;
	// nil calls saveSession directly.
	saveSessionHook func()
	// gateSignedIn mirrors appsettings at the last gate refresh: true while
	// a per-user API key is stored (rail visible), false while the sign-in
	// gate owns the window. Update polls for external changes (SSO save,
	// Settings sign-out) and reflips on drift.
	gateSignedIn bool
	// gateToken is the credential then: another person may sign in with no
	// frame in between in which nobody was.
	gateToken string
	// barIdentityProbe substitutes the signed-in user's name lookup in
	// tests; nil resolves it against the omni server.
	barIdentityProbe func(token string) string
	person           person
	// topBar is the shell's Header area, resolved at boot by wireTopBar;
	// nil while the layout holds no shell. The per-frame compact watch
	// reads the header's granted width from here.
	topBar *inputs.Container
	// barCompact tracks the bar's compact-breakpoint shape: true while
	// the bar's granted width is below the compact tier — the search
	// field collapsed to its icon button, the caption stood down.
	barCompact bool

	// Server notices: a per-user feed of omni Notifications rows, shown as
	// toasts in main-toasts. Started at sign-in, stopped at sign-out.
	serverNoticesCtx      context.Context
	serverNoticesCancel   context.CancelFunc
	serverNoticesSource   *gqlsource.Source
	serverNoticesUnsub    func()
	serverNoticesWatch    func(ctx context.Context, src *gqlsource.Source)
	serverNoticesShown    map[string]bool
	serverNoticesMarked   map[string]bool
	serverNoticesFailures int
	serverNoticesToken    string
}

// NewMainPage builds the top-level Garnish widget: it seeds the base
// widget, runs Build() (in main_page.glimmer.go) to install the vertical
// TabView nav rail (rail + content stack), then wires runtime behaviour into
// each sub-page. The caller (cmd/garnish) just renders the result.
func NewMainPage() *MainPage {
	return newMainPage("", nil)
}

// NewMainPageWithProject builds the shell opening startupProject (a
// --project name or path) instead of the session's last project. Empty
// restores the session.
func NewMainPageWithProject(startupProject string) *MainPage {
	return newMainPage(startupProject, nil)
}

// Outdated reports whether the shell is of a sign-in that is over, and another has to take
// its place before the next frame: every page has the token, the data and the text of the
// person before. Only the browser build does that. On the desktop the pages follow the
// sign-in one by one.
func (s *MainPage) Outdated() bool { return s.server != nil && s.server.outdated() }

// Successor builds the shell for the sign-in there is now, in place of s, which the caller
// unmounts. It gets nothing of s but the projects on the server, which hold what the
// person before had not saved until they are back.
//
// **Requires:** Outdated.
func (s *MainPage) Successor() *MainPage {
	s.server.letGo()
	return newMainPage("", s.server)
}

// newMainPage builds the shell. server is that of the shell before, nil for none.
func newMainPage(startupProject string, server *ServerProject) *MainPage {
	token := appsettings.Load().DataToken() // first: the pages ask for it as they are built
	s := &MainPage{
		BaseWidget:     core.NewBaseWidget("mainPage"),
		commands:       action.New(),
		registry:       catalog.New(),
		startupProject: startupProject,
	}
	s.Build()

	// Register project widgets in the catalog before any goread.Parse
	// runs — saved pages reference <pkg>.New<Name>() calls that the
	// parser resolves through the catalog. The Builders map is generated
	// (cmd/genprojectwidgets), so registration doesn't need to walk the
	// filesystem.
	projectwidgets.RegisterAll(s.registry)

	// Register the omni-table fence embed before any page loads a document —
	// documents parsed earlier would keep their blocks as plain code fences.
	// The table blocks' gear opens the Configure-data wizard; the hook must be
	// installed before any embed builds, or those embeds render gearless.
	omniblocks.Register()
	installFenceTableWizard()

	// Same ordering rule: chat rows built before this keep glimmer's
	// default message view, whose links go nowhere.
	registerChatMessageView()

	// notifyFn feeds the shell toast sink threaded into Designer, Files,
	// and the command handlers. It resolves the main-toasts list live
	// (nil-guarded) so a layout edit that drops the list degrades
	// gracefully instead of panicking.
	notifyFn := notify.Func(s.showNote)

	// env groups the app-level services: the registry everything
	// registers onto, the toast sink above, the Alert1 strip bound as
	// the shell alerter, a fresh ticket-selection provider the Bugs
	// queue feeds, and fonts (nil until SetFonts lands the async load).
	s.env = NewHostEnv(s.commands)
	s.env.Notify = notifyFn
	if alert, _ := core.FindByID(s, "Alert1").(*inputs.NotificationList); alert != nil {
		s.env.Alert = AlertBannerFor(alert)
	}
	s.wireActionFailures(notifyFn)

	// The shell's post queue carries presence deliveries back to the UI
	// thread; Update drains it. Created here so the presence watcher, built
	// below before any page loads, can post through it from its probe
	// goroutine. Non-blocking: a stalled UI drops advisory posts rather
	// than wedging the probe.
	s.voiceUI = make(chan func(), 64)
	// The controller bridge: RunOnUI requests rendezvous here with Update's
	// drain, and voiceStopped releases anyone waiting once the shell is
	// unmounted.
	s.voiceReqs = make(chan func())
	s.voiceStopped = make(chan struct{})
	// The in-app hold key: F8 frames a spoken command wherever focus is,
	// on every platform — the browser build has no system hotkey to
	// register, and F8 is the hold key there.
	s.wireVoiceHoldKey()

	// Find the sub-pages Build() constructed. Each ID matches the root ID
	// its New<Page>() constructor assigns. We hold none of these as
	// fields: the closures below capture what they need.
	designer := core.FindByID(s, "designer").(*Designer)
	uml := core.FindByID(s, "uml").(*Uml)
	filesPage := core.FindByID(s, "files").(*Files)
	// The shell is whatever Build() installed as "main-shell" — an
	// inputs.AppShell. A layout edit that drops it degrades gracefully
	// (nil shell: routing no-ops, the menu and session hooks skip) instead
	// of panicking, so a re-skinned Build boots.
	if sh, ok := core.FindByID(s, "main-shell").(*inputs.AppShell); ok && sh != nil {
		s.shell = sh
	} else {
		log.Printf("main-page: no main-shell AppShell in Build; shell routing disabled")
	}

	// The presence watcher exists before any page can load, so the guarded
	// pages (Training, Review, GPU) see it from their first Update. It does
	// not probe until wirePresence starts it near the end of boot.
	s.presence = NewPresenceWatcher(shellPresenceCheck, s.postUI)
	s.attachPresence(s.presence)

	// selectDesignerTab raises the Designer destination. Matched by page
	// type, not index, so a shell reorder or re-skin doesn't silently
	// break the routing.
	selectDesignerTab := func() {
		ShellSelectWhere(s.shell, func(w core.Widget) bool {
			_, ok := w.(*Designer)
			return ok
		})
	}

	// The GPU page links a training job to its run: the route raises the
	// Training page and shows the run. Both pages are found by type among
	// the shell's pages, like selectDesignerTab: an id lookup would also
	// match the Training page's own "gpu-queue" link.
	if gq, tr := shellPageOf[*GpuQueue](s.shell), shellPageOf[*Training](s.shell); gq != nil && tr != nil {
		gq.TicketRoutes = map[string]func(string){
			"sfttrainings": func(id string) {
				ShellSelectWhere(s.shell, func(w core.Widget) bool { return w == core.Widget(tr) })
				tr.SetRunID(id)
			},
		}
	}

	command.SetCommandResolver(func(id string) func() {
		return func() {
			from := dispatch.Focused()
			if from == nil {
				from = core.Widget(s)
			}
			_, _ = s.commands.Run(context.Background(), from, id, action.EmptyArgs())
		}
	})
	dispatch.SetActions(s.commands)
	s.applyMainPageStyling()

	// Wire runtime behaviour into each page. Designer's cross-page hooks
	// are publishers — MainPage subscribes so the active doc feeds the UML
	// binder, save requests route through the action registry, and
	// raise-me requests select Designer's nav-rail entry.
	designer.Wire(s.registry)
	designer.SubscribeActiveDocChanged(func(doc *models.Document, _ string) {
		uml.SetDocument(doc)
	})
	designer.SubscribeRaiseRequested(selectDesignerTab)
	designer.SubscribeNotified(notifyFn)
	s.designer = designer
	s.filesPage = filesPage
	filesPage.Wire(notifyFn)
	templatesPage := core.FindByID(s, "templates").(*Templates)
	templatesPage.Wire(designer.ProjectRoot, notifyFn)
	templatesPage.RegisterTemplateCommands(s.commands)
	// Wire with the document Designer already has open, if any. Handing the page
	// a throwaway document here and letting SetDocument correct it later meant
	// the boot fetch was tagged with a document that was never active, so its
	// result arrived stale and was discarded.
	uml.Wire(designer.ActiveDoc(), func() {
		from := dispatch.Focused()
		if from == nil {
			from = core.Widget(s)
		}
		_, _ = s.commands.Run(context.Background(), from, "file.save", action.EmptyArgs())
	})
	uml.SubscribeSchemaApplied(designer.InvalidateSchemaCache)
	core.FindByID(s, "review").(*Models).Wire()

	// Pages declare their verbs once and bind handlers at their own roots
	// (plus application-wide fallbacks so shell chrome and unfocused runs
	// still resolve). Nearest scope wins, so construction order never
	// matters: focus inside Files resolves to Files' handlers, focus
	// elsewhere to the designer's.
	designer.RegisterCommands(s.commands, notifyFn)
	filesPage.RegisterCommands(s.commands, designer, notifyFn)
	// Project switch owns project.open alone (one owner, no override) and
	// the retarget subscribes before any switch can publish.
	s.wireProjectSwitch(notifyFn)
	s.wireTicketPalette(s.env.Tickets, notifyFn)
	// A ticket link in a chat's drawer (the tickets that conversation
	// created) raises the Tickets page with that ticket open, like the
	// palette's open. Every chat host in the tree is wired once, here: the
	// designer's Chat1 and the Designs page's designs-chat, both
	// ChatTabsPanels (each tab is a whole TicketChatPanel, and the panel
	// forwards its tabs' ticket-open signals). A panel mounted later is not
	// wired (none is today). The Tickets page sits inside its rail tab's
	// container, so it is found by id and the rail page holding it is the
	// one raised.
	if tp, _ := core.FindByID(s, "tickets").(*Tickets); tp != nil {
		openInTickets := func(id, kind string) { s.openInTickets(id, kind, "") }
		var wireChats func(w core.Widget)
		wireChats = func(w core.Widget) {
			if w == nil {
				return
			}
			if panel, ok := w.(*cards.ChatTabsPanel); ok {
				panel.SubscribeTicketOpenRequested(openInTickets)
				return
			}
			children := w.Children()
			if owner, ok := w.(core.AllChildrenOwner); ok {
				children = owner.AllChildren()
			}
			for _, ch := range children {
				wireChats(ch)
			}
		}
		wireChats(s)
		if chat, ok := core.FindByID(s, "designs-chat").(*cards.ChatTabsPanel); ok && chat != nil {
			chat.SetFilePicker(func(title string, filters []files.FileFilter, onPick func(path string)) {
				openFilePickerWithFilters(s, title, "", "", filters, onPick)
			})
			chat.SetScope("designs")
			chat.Start()
		}
	}
	// Open in Tickets, in the Board page's ticket dialog, raises the Tickets
	// page with that ticket open, through the same path the chat's tickets drawer uses.
	// The Board page sits inside its rail tab's container, so it is found
	// by id and the rail page holding it is the one raised.
	if tp, _ := core.FindByID(s, "tickets").(*Tickets); tp != nil {
		if board, _ := core.FindByID(s, "board").(*Board); board != nil {
			board.OnOpen = func(id, kind string) { s.openInTickets(id, kind, "") }
		}
	}
	// One router over the shell answers app URLs ("#/…"): a notification's
	// button and a document's app link both call nav.Open, which needs an
	// installed router. It also keeps the URL naming what is showing, which
	// Restore reads back below.
	var router *nav.Router
	if s.shell != nil {
		// A router follows the browser's address as long as the program runs, so it has to
		// lose the shell when another one takes its place.
		host := &shellPages{s.shell}
		router = nav.New(host)
		nav.SetDefault(router)
		unroute := router.HandleRoute("tickets", s.ticketsRoute)
		s.AddUnmountCancel(func() { unroute(); host.AppShell = nil })
	}
	s.wireWiki(router, notifyFn)
	s.bindThemeUndoRedo()

	// The header chrome (search, voice, avatar) wires before the project
	// menu on the shell's Brand button.
	s.wireTopBar()
	s.wireProjectMenu()

	linked := browser.Current() != ""
	restoreSessionThenURL(router, func() { s.wireSessionRestore(s.shell, designer, notifyFn) })
	switch {
	case server != nil:
		s.server = server
		server.moveInto(s, linked)
	case inBrowser():
		s.server = newServerProject(s, token, linked)
	}
	s.wireAuthGate()

	// The bar's mic, its caption and the history popover wire before
	// presence: the first applyPresence delivery is what shows or hides the
	// surface with the controller's lifetime.
	s.wireVoiceControl()
	s.wirePresence()
	s.RefreshWindowTitle()
	s.installShortcuts()
	return s
}

// shellPages is the shell as its router sees it, without pages once it is unmounted.
type shellPages struct{ *inputs.AppShell }

// PageCount implements nav.PageHost.
func (r *shellPages) PageCount() int {
	if r.AppShell == nil {
		return 0
	}
	return r.AppShell.PageCount()
}

// Active implements nav.PageHost.
func (r *shellPages) Active() int {
	if r.AppShell == nil {
		return -1
	}
	return r.AppShell.Active()
}

// PageAt implements nav.PageHost.
func (r *shellPages) PageAt(i int) core.Widget {
	if r.AppShell == nil {
		return nil
	}
	return r.AppShell.PageAt(i)
}

// windowTitleForDir computes the OS window title: the project's display
// name (its garnish.json name, else the folder base), or plain "Garnish"
// with no project. The marker is the source — never directory casing,
// never display-time title-casing.
func windowTitleForDir(dir string) string {
	if dir == "" {
		return "Garnish"
	}
	if name := startupMarkerName(dir); name != "" {
		return name
	}
	return filepath.Base(dir)
}

// ProjectRoot reports the open project's directory, the same value the
// designer holds; "" when no designer or no project is open. Exposed so
// callers (e.g. cmd/garnish) can hand a project-root function to the image
// loader.
func (s *MainPage) ProjectRoot() string {
	if s == nil || s.designer == nil {
		return ""
	}
	return s.designer.ProjectRoot()
}

// surfaces: the top bar's project button and, through ApplyWindowTitle, the
// OS window title. The title half is a no-op without the hook. Exported so
// the launcher refreshes after installing the hook — the constructor runs
// before the launcher can assign it, so a boot-time refresh inside
// newMainPage alone would always see a nil hook.
func (s *MainPage) RefreshWindowTitle() {
	dir := ""
	if s.designer != nil {
		dir = s.designer.ProjectRoot()
	}
	s.refreshTopBarProject(dir)
	if s.ApplyWindowTitle == nil {
		return
	}
	s.ApplyWindowTitle(windowTitleForDir(dir))
}

// showNote puts a Note into the main-toasts toast list Build() installed:
// severity follows Kind, the toast is dismissible, and Warning and Error
// stay until closed (Persistent) while Info and Success time out. Progress
// shows as Info and stays until its outcome replaces it on the same Topic.
// An empty Text removes the Topic's toast. It resolves the list live and
// nil-guarded, so a layout edit that drops the list degrades gracefully
// instead of panicking.
// wireActionFailures surfaces an action the registry ran from a key chord
// whose handler failed as one error toast naming the action and the error.
// The subscription is released when the shell is unmounted.
func (s *MainPage) wireActionFailures(notifyFn notify.Func) {
	// conformance:ignore hand-wiring -- action registry failures are not a widget signal; the wire model cannot express it
	unsub := s.commands.SubscribeFailed(func(f action.Failure) {
		text := s.actionLabel(f.ID) + " failed"
		if f.Err != nil {
			text += ": " + f.Err.Error()
		}
		notifyFn.Error("action:"+f.ID, text)
	})
	s.AddUnmountCancel(unsub)
}

// actionLabel returns the declared label for an action id resolvable from
// somewhere in the shell, falling back to the id itself (a fallback-answered
// action may never be declared).
func (s *MainPage) actionLabel(id string) string {
	seen := map[core.Widget]bool{}
	find := func(w core.Widget) (string, bool) {
		if w == nil || seen[w] {
			return "", false
		}
		seen[w] = true
		for _, a := range s.commands.Available(w) {
			if a.ID == id {
				return a.Label, true
			}
		}
		return "", false
	}
	if label, ok := find(dispatch.Focused()); ok {
		if label != "" {
			return label
		}
		return id
	}
	var walk func(core.Widget) (string, bool)
	walk = func(w core.Widget) (string, bool) {
		if label, ok := find(w); ok {
			return label, true
		}
		for _, ch := range w.Children() {
			if label, ok := walk(ch); ok {
				return label, true
			}
		}
		return "", false
	}
	if label, ok := walk(core.Widget(s)); ok && label != "" {
		return label
	}
	return id
}

func (s *MainPage) showNote(n notify.Note) {
	list, _ := core.FindByID(s, "main-toasts").(*inputs.NotificationList)
	if list == nil {
		return
	}
	if n.Text == "" {
		list.Remove(n.Topic)
		return
	}
	list.Put(n.Topic, inputs.NoticeData{
		Body:        n.Text,
		Severity:    noticeSeverityFor(n.Kind),
		Dismissible: true,
		Persistent:  n.Kind == notify.Warning || n.Kind == notify.Error || n.Kind == notify.Progress,
	})
}

// noticeSeverityFor maps a notify.Kind onto the toast severity.
func noticeSeverityFor(k notify.Kind) inputs.NoticeSeverity {
	switch k {
	case notify.Success:
		return inputs.NoticeSuccess
	case notify.Warning:
		return inputs.NoticeWarning
	case notify.Error:
		return inputs.NoticeError
	default:
		return inputs.NoticeInfo
	}
}

// openInTickets raises the rail page holding the Tickets page and opens
// ticket id there (kind as openTicket takes it); a non-empty commentID also
// targets that comment in the ticket's thread. The chat drawers, the Board
// and the tickets route all open a ticket through here. It reports an error
// when the shell holds no Tickets page.
func (s *MainPage) openInTickets(id, kind, commentID string) error {
	tp, _ := core.FindByID(s, "tickets").(*Tickets)
	if tp == nil {
		return errors.New("no Tickets page")
	}
	ShellSelectWhere(s.shell, func(w core.Widget) bool {
		return core.FindByID(w, "tickets") == core.Widget(tp)
	})
	if commentID != "" {
		tp.openTicketComment(id, commentID)
		return nil
	}
	tp.openTicket(id, kind)
	return nil
}

// ticketsRoute answers app URLs under #/tickets: [<id>] opens that ticket,
// [<id>, "comments", <comment id>] opens it and targets the comment (a
// mention notification's button URL). Any other shape opens nothing.
func (s *MainPage) ticketsRoute(rest []string) error {
	switch {
	case len(rest) == 1 && rest[0] != "":
		return s.openInTickets(rest[0], "", "")
	case len(rest) == 3 && rest[0] != "" && rest[1] == "comments" && rest[2] != "":
		return s.openInTickets(rest[0], "", rest[2])
	}
	return fmt.Errorf("no ticket at %q", "#/tickets/"+strings.Join(rest, "/"))
}

// wireWiki binds the Wiki page. It answers app URLs under #/wiki itself
// ("#/wiki/setup/install#steps"), raising the rail page that holds it.
func (s *MainPage) wireWiki(router *nav.Router, notifyFn notify.Func) {
	wp, _ := core.FindByID(s, "wiki").(*Wiki)
	if wp == nil {
		return
	}
	s.wikiPage = wp
	wp.openTicket = func(id, kind string) { _ = s.openInTickets(id, kind, "") }
	wp.Wire(gql.ClientFromAppSettings(), router, s.raiseWiki, notifyFn)
	// Another key may be stored without the sign-in gate ever showing.
	s.AddUnmountCancel(appsettings.SubscribeKeyChanged(func() {
		wp.host.Post(func() { wp.Retarget(gql.ClientFromAppSettings()) })
	}))
}

// raiseWiki selects the rail page holding the Wiki page.
func (s *MainPage) raiseWiki() {
	ShellSelectWhere(s.shell, func(w core.Widget) bool {
		return core.FindByID(w, "wiki") == core.Widget(s.wikiPage)
	})
}

// leaveWiki runs next once nothing unsaved in the Wiki would be lost by it. The
// Wiki asks in its own page, so that comes to the front first.
func (s *MainPage) leaveWiki(next func()) {
	if s.wikiPage == nil || !s.wikiPage.page.HasUnsavedChanges() {
		next()
		return
	}
	s.raiseWiki()
	s.wikiPage.page.Leave(next, nil)
}

// restoreSessionThenURL runs restoreSession, then goes to the page that the browser's
// URL named before, so a link wins over the saved destination, whose page has replaced
// the URL by then. On the desktop there is no URL and only the session counts.
func restoreSessionThenURL(router *nav.Router, restoreSession func()) {
	url := browser.Current()
	restoreSession()
	if router == nil || url == "" {
		return
	}
	browser.ReplaceHistory(url)
	router.Restore()
}

// wireSessionRestore keeps the developer's place across a restart: it records
// the open project, destination, and document as they change, and puts them
// back at boot.
//
// This matters more than ordinary convenience because the fix-review loop
// restarts the app to compile a proposed fix in or out (see cmd/garnish-dev). A
// restart that dumped you at the front door would make comparing before and
// after a chore instead of a glance.
//
// Saving on change rather than on exit means there is no shutdown hook to miss,
// and a crash restores the same as a clean quit.
// saveSession persists where the developer is — per-project destination
// and document — so a relaunch restores each project separately. Fire on
// every change; a write failure costs a restored tab, nothing more.
func (s *MainPage) saveSession() {
	if s.shell == nil || s.designer == nil {
		return
	}
	// Page index, not rail index: stable across shell kinds, so a
	// re-skin restores the same destination.
	if err := session.SaveProject(s.designer.ProjectRoot(), s.shell.Active(), s.designer.ActivePath()); err != nil {
		log.Printf("session: %v", err)
	}
}

// shellPageChanged is the main-shell PageChanged wire in Build(): it saves
// the session on a destination change, but only once wireSessionRestore has
// loaded the session (sessionRestored). Before that, boot-time changes must
// not overwrite the session about to be restored.
func (s *MainPage) shellPageChanged(int) {
	if !s.sessionRestored {
		return
	}
	if s.saveSessionHook != nil {
		s.saveSessionHook()
		return
	}
	s.saveSession()
}

func (s *MainPage) wireSessionRestore(shell *inputs.AppShell, designer *Designer, notifyFn notify.Func) {
	if shell == nil || designer == nil {
		return
	}
	// Read before subscribing: the page-change save is now the main-shell
	// PageChanged wire in Build() (shellPageChanged), gated until the session
	// has been loaded — the restore below, and any change the app makes while
	// booting, must not overwrite what we are about to restore from.
	saved := session.Load()
	s.sessionRestored = true

	designer.SubscribeActiveDocChanged(func(*models.Document, string) { s.saveSession() })

	// The --project override wins over the session so two windows can sit
	// on two projects. It resolves against the session's known roots, so a
	// remembered project opens by name without a full path.
	project := saved.Project
	if s.startupProject != "" {
		if resolved, err := ResolveStartupProject(s.startupProject, saved); err == nil {
			project = resolved
		} else {
			log.Printf("garnish: %v", err)
			notifyFn.Error("startup:"+s.startupProject, err.Error())
		}
	}

	// Project first: it re-roots the explorer, binds the server, and opens
	// the entry tab. The saved document reopens after it (unless it is the
	// entry itself), so the active tab is exactly where the developer was.
	// Tab and document come from the project's own entry: rail indices
	// differ per project. A project that is gone — or was never a
	// project — restores as project-less; the document fallback below
	// still applies.
	// Document second: opening one raises the Designer destination, which
	// would otherwise win over the destination we are restoring.
	ps := saved.ForProject(project)
	if inBrowser() {
		ps.Document = "" // ServerProject opens the person's project, once their copy is there
	} else if projectRestorableDir(project) && isProjectDir(project) {
		designer.OpenProject(project, notifyFn)
	}
	if ps.Restorable() && ps.Document != resolveProjectEntry(project) {
		designer.OpenCanvasTab(ps.Document)
	}
	if ps.Tab >= 0 && ps.Tab < shell.PageCount() {
		shell.Select(ps.Tab)
	}
}

// wireAuthGate wires the sign-in gate that Build declares in the auth-gate
// slot: while no per-user API key is stored the gate shows and the
// data-bearing rail hides, per the no-dead-controls rule; a completed
// sign-in flips both back. The gate is the existing AuthPage (Google SSO
// loopback); this binds its completion hook and its stretch.
func (s *MainPage) wireAuthGate() {
	host, ok := core.FindByID(s, "auth-gate").(*inputs.Container)
	if !ok || host == nil {
		return
	}
	if gate, ok := core.FindByID(host, "auth").(*AuthPage); ok && gate != nil {
		gate.onAuthed = func() { s.refreshAuthGate() }
		gate.SetStretch(1, 1)
	}
	s.refreshAuthGate()
}

// refreshAuthGate applies the signed-in state to the gate slot, the top bar
// and the rail. A saved APIKey shows the panels; without one the sign-in
// control owns the window and no data panel stays live to issue an
// empty-token request.
func (s *MainPage) refreshAuthGate() {
	token := appsettings.Load().DataToken()
	has := token != ""
	flipped := has != s.gateSignedIn || token != s.gateToken
	s.gateSignedIn, s.gateToken = has, token
	if host, ok := core.FindByID(s, "auth-gate").(*inputs.Container); ok && host != nil {
		host.SetVisible(!has)
	}
	if s.shell != nil {
		s.shell.SetVisible(has)
	}
	if s.wikiPage != nil {
		// It has the token of whoever is signed in, and none in between.
		s.wikiPage.Retarget(gql.ClientFromAppSettings())
	}
	if s.filesPage != nil {
		s.filesPage.followSignIn(token)
	}
	if has {
		if s.serverNoticesToken != "" && s.serverNoticesToken != token {
			s.stopServerNotices()
		}
		if s.serverNoticesCancel == nil {
			s.startServerNotices()
		}
	} else {
		s.stopServerNotices()
	}
	if has && flipped {
		// Signed in just now: resolve the avatar's identity — the name the
		// bar's avatar menu shows — off the UI thread. Until it is known the
		// bar shows nobody, and not who was signed in before.
		s.applyBarIdentity("")
		go s.resolveBarIdentityAsync(token)
	}
	if flipped && s.presence != nil {
		// Signed-in state decides presence (not signed in counts as
		// absent), so re-probe at once instead of waiting out the
		// 30-second ticker: the dev tabs should follow the sign-in
		// without a restart and without a wait.
		s.presence.Refresh()
	}
}

// serverNoticeDismissed turns closing a server-notice toast into a server-side
// dismiss. Garnish's own toasts carry no "server:" key and write nothing.
func (s *MainPage) serverNoticeDismissed(ev inputs.RowActivated) {
	key := string(ev.Key)
	if !strings.HasPrefix(key, "server:") {
		return
	}
	src := s.serverNoticesSource
	if src == nil {
		return
	}
	id := strings.TrimPrefix(key, "server:")
	ctx := s.serverNoticesCtx
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		if err := servernotices.Dismiss(ctx, src, id); err != nil {
			s.postUI(func() {
				if s.env.Notify != nil {
					s.env.Notify.Error("server-notice:"+id, "notice could not be dismissed")
				}
			})
		}
	}()
}

// serverNoticeActionTapped handles an action tap on a server-notice toast:
// dismiss on the server, open the URL, remove the toast and clear the
// shown/marked state. Garnish's own toasts carry no "server:" key.
func (s *MainPage) serverNoticeActionTapped(ev inputs.RowActivated) {
	key := string(ev.Key)
	if !strings.HasPrefix(key, "server:") {
		return
	}
	src := s.serverNoticesSource
	if src == nil {
		return
	}
	id := strings.TrimPrefix(key, "server:")
	ctx := s.serverNoticesCtx
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		if err := servernotices.Dismiss(ctx, src, id); err != nil {
			log.Printf("garnish: dismissing server notice %s: %v", id, err)
		}
	}()
	if l, _ := core.FindByID(s, "main-toasts").(*inputs.NotificationList); l != nil {
		l.Remove(key)
	}
	if s.serverNoticesShown != nil {
		delete(s.serverNoticesShown, key)
		delete(s.serverNoticesMarked, key)
	}
}

// startServerNotices builds the per-user Notifications feed and starts showing
// its open rows as toasts in main-toasts. A no-op when no server is
// configured or the person is not signed in.
func (s *MainPage) startServerNotices() {
	if s.serverNoticesCancel != nil {
		return
	}
	src := servernotices.NewSource()
	if src == nil {
		return
	}
	s.serverNoticesSource = src
	s.serverNoticesShown = map[string]bool{}
	s.serverNoticesMarked = map[string]bool{}
	s.serverNoticesFailures = 0
	ctx, cancel := context.WithCancel(context.Background())
	s.serverNoticesCtx = ctx
	s.serverNoticesCancel = cancel
	s.serverNoticesUnsub = src.Changes().Subscribe(func(ch inputs.Change) {
		if ch.Kind == inputs.ChangeReload {
			src.Page("", 0, 0, func(page inputs.Page, err error) {
				s.handleServerNoticesPage(page, err)
			})
		}
	})
	src.Activate()
	watch := s.serverNoticesWatch
	if watch == nil {
		watch = func(ctx context.Context, src *gqlsource.Source) { src.Watch(ctx) }
	}
	go watch(ctx, src)
	s.serverNoticesToken = appsettings.Load().DataToken()
}

// stopServerNotices ends the feed and removes its toasts from main-toasts.
func (s *MainPage) stopServerNotices() {
	if s.serverNoticesCancel != nil {
		s.serverNoticesCancel()
		s.serverNoticesCancel = nil
	}
	if s.serverNoticesUnsub != nil {
		s.serverNoticesUnsub()
		s.serverNoticesUnsub = nil
	}
	list, _ := core.FindByID(s, "main-toasts").(*inputs.NotificationList)
	if list != nil && s.serverNoticesShown != nil {
		for key := range s.serverNoticesShown {
			list.Remove(key)
		}
	}
	s.serverNoticesShown = nil
	s.serverNoticesMarked = nil
	s.serverNoticesSource = nil
	s.serverNoticesCtx = nil
	s.serverNoticesToken = ""
}

// handleServerNoticesPage applies one fetched page of notifications to the
// toast list.
func (s *MainPage) handleServerNoticesPage(page inputs.Page, err error) {
	if err != nil {
		s.serverNoticesFailures++
		if s.serverNoticesFailures == 1 {
			log.Printf("garnish: server notifications unavailable: %v", err)
		}
		return
	}
	s.serverNoticesFailures = 0
	list, _ := core.FindByID(s, "main-toasts").(*inputs.NotificationList)
	if list == nil {
		return
	}
	if s.serverNoticesShown == nil {
		s.serverNoticesShown = map[string]bool{}
	}
	if s.serverNoticesMarked == nil {
		s.serverNoticesMarked = map[string]bool{}
	}
	current := map[string]bool{}
	for _, row := range page.Items {
		notice := servernotices.FromRecord(row.Record)
		key := "server:" + notice.ID
		// A dismissed row is gone: drop its toast. (The server filters
		// these out, but a fake/older server may still return them.)
		if notice.DismissedAt != "" {
			continue
		}
		current[key] = true
		if !servernotices.IsOpen(notice) {
			// Read info/success already shown: keep the toast alive until
			// it times out; only open rows become new toasts.
			continue
		}
		if !s.serverNoticesShown[key] {
			actionLabel := notice.ActionLabel
			actionURL := notice.ActionURL
			if actionLabel == "" && actionURL != "" {
				actionLabel = "Open"
			}
			buttonShown := notice.ActionLabel != "" || notice.ActionURL != ""
			nd := inputs.NoticeData{
				Title:       notice.Title,
				Body:        notice.Body,
				Severity:    serverNoticeSeverity(notice.Severity),
				Dismissible: true,
				Persistent:  notice.Severity == "warning" || notice.Severity == "error",
			}
			if buttonShown {
				nd.ActionLabel = actionLabel
				nd.ActionURL = actionURL
			}
			list.Put(key, nd)
			s.serverNoticesShown[key] = true
			if (notice.Severity == "info" || notice.Severity == "success") && !s.serverNoticesMarked[key] {
				s.serverNoticesMarked[key] = true
				id := notice.ID
				go func() {
					ctx := s.serverNoticesCtx
					if ctx == nil {
						ctx = context.Background()
					}
					src := s.serverNoticesSource
					if err := servernotices.MarkRead(ctx, src, id); err != nil {
						log.Printf("garnish: marking server notice %s read: %v", id, err)
					}
				}()
			}
		}
	}
	for key := range s.serverNoticesShown {
		if !current[key] {
			list.Remove(key)
			delete(s.serverNoticesShown, key)
			delete(s.serverNoticesMarked, key)
		}
	}
}

func serverNoticeSeverity(s string) inputs.NoticeSeverity {
	switch s {
	case "success":
		return inputs.NoticeSuccess
	case "warning":
		return inputs.NoticeWarning
	case "error":
		return inputs.NoticeError
	default:
		return inputs.NoticeInfo
	}
}

// Update polls the stored credential so a sign-in or sign-out performed
// outside this page (the SSO callback, the Settings page's sign-out) flips
// the gate without a restart. The embedded gate's own Update still drains
// the loopback result — the tree walk calls every child's Update.
func (s *MainPage) Update() {
	s.BaseWidget.Update()
	if s.Outdated() {
		return
	}
	s.drainVoiceUI()
	s.drainVoiceReqs()
	s.refreshBarBreakpoint()
	// The history popover retries its session bind while open: the panel's
	// presence probe lands asynchronously, and a refused bind re-offers
	// the moment the harness is offered.
	if s.voiceHistoryOpen {
		s.refreshVoiceHistory()
	}
	// Feed the controller the pointer's window position every frame while a
	// command may be recording, so a pointing word can be marked against
	// what the cursor was over as it was spoken.
	if s.voiceCtrl != nil {
		x, y := core.CursorPosition()
		s.voiceCtrl.AddPointer(x, y)
	}
	if s.serverNoticesSource != nil {
		s.serverNoticesSource.Poll()
	}
	if appsettings.Load().DataToken() != s.gateToken {
		s.refreshAuthGate()
	}
	if s.server != nil {
		s.server.frame()
	}
}

// runVoiceUI runs fn on the UI goroutine and returns once it has run — the
// controller's whole surface contract. A request rendezvouses with Update's
// drain; once the shell is unmounted (voiceStopped closed) the closure runs
// inline instead, so no controller goroutine is ever left waiting on a dead
// UI loop.
func (s *MainPage) runVoiceUI(fn func()) {
	if s.voiceReqs == nil {
		fn()
		return
	}
	done := make(chan struct{})
	wrapped := func() { defer close(done); fn() }
	select {
	case <-s.voiceStopped:
		wrapped()
		return
	default:
	}
	select {
	case s.voiceReqs <- wrapped:
		<-done
	case <-s.voiceStopped:
		wrapped()
		return
	}
}

// drainVoiceReqs runs the queued RunOnUI requests on the UI thread.
func (s *MainPage) drainVoiceReqs() {
	for {
		select {
		case fn := <-s.voiceReqs:
			fn()
		default:
			return
		}
	}
}

// stopVoiceController ends the registered controller: its events no longer
// reach the status line and a hold in flight dies with the hotkey. The UI
// bridge stays up until the shell itself is unmounted, so a command still
// finishing finds a home for its surface calls.
func (s *MainPage) stopVoiceController() {
	if s.voiceUnsub != nil {
		s.voiceUnsub()
		s.voiceUnsub = nil
	}
	s.voiceHeld = false
	s.voiceCtrl = nil
}

// stopVoiceBridge closes the bridge for good (shell unmount): RunOnUI runs
// inline from now on, and anything already queued or in flight completes so
// no caller hangs. Safe to call twice.
func (s *MainPage) stopVoiceBridge() {
	if s.voiceBridgeDone {
		return
	}
	s.voiceBridgeDone = true
	if s.voiceStopped != nil {
		close(s.voiceStopped)
	}
	if s.voiceReqs == nil {
		return
	}
	for {
		select {
		case fn := <-s.voiceReqs:
			fn()
		default:
			return
		}
	}
}

// voiceCmdSeams substitutes the controller's collaborators in tests, and
// the capture-support gate the controller is built behind. Every nil field
// falls back to the real one, resolved per call so a project switch is
// followed.
type voiceCmdSeams struct {
	Recorder   voicecmd.Recorder
	Transcribe voicecmd.TranscribeFunc
	Ask        voicecmd.AskFunc
	Chat       voicecmd.ChatLog
	Surface    func() voicecmd.Surface
	// Supported substitutes voice.Supported: whether this build can
	// capture a microphone at all.
	Supported func() bool
}

// newVoiceController builds the controller the hotkey drives: the recorder,
// the transcriber and the chat client over the app's current endpoint and
// credential (resolved per call), the designer's surface while the designer
// is the shell's active page, and the shell's UI bridge for every surface
// call and event.
func (s *MainPage) newVoiceController() *voicecmd.Controller {
	seams := s.voiceSeams
	cfg := voicecmd.Config{
		Recorder:   seams.Recorder,
		Transcribe: seams.Transcribe,
		Ask:        seams.Ask,
		Chat:       seams.Chat,
		Surface:    seams.Surface,
		RunOnUI:    s.runVoiceUI,
		StartCue:   voice.StartCue,
		StopCue:    voice.StopCue,
		Logf:       func(format string, args ...any) { log.Printf(format, args...) },
	}
	if cfg.Recorder == nil {
		cfg.Recorder = voice.NewRecorder()
	}
	if cfg.Transcribe == nil {
		cfg.Transcribe = s.voiceTranscribe
	}
	if cfg.Ask == nil {
		cfg.Ask = s.voiceAsk
	}
	if cfg.Chat == nil {
		cfg.Chat = &voiceChatLog{s: s}
	}
	if cfg.Surface == nil {
		cfg.Surface = s.voiceSurface
	}
	return voicecmd.NewController(cfg)
}

// voiceTranscribe is one recording through the real transcriber, over the
// endpoint and credential the open project resolves to right now.
func (s *MainPage) voiceTranscribe(ctx context.Context, wav []byte) (voice.Transcript, error) {
	g := gql.ClientFromAppSettings()
	tr, err := voice.NewTranscriber(g.Endpoint, g.APIKey)
	if err != nil {
		return voice.Transcript{}, err
	}
	return tr.Transcribe(ctx, wav)
}

// voiceAsk is one structured question through the real question engine; the
// answer object is what the controller decodes.
func (s *MainPage) voiceAsk(ctx context.Context, tool, system, prompt string, schema map[string]any) (json.RawMessage, error) {
	ans, err := chatclient.New(gql.ClientFromAppSettings()).AskForm(ctx, tool, system, prompt, schema)
	if err != nil {
		return nil, err
	}
	return ans.Form, nil
}

// voiceSurface offers the designer's surface only while the designer is the
// shell's active page; anywhere else a command has no surface and goes to
// the chat session.
func (s *MainPage) voiceSurface() voicecmd.Surface {
	if s.designer == nil || s.shell == nil {
		return nil
	}
	idx := ShellPageIndex(s.shell, func(w core.Widget) bool { return w == core.Widget(s.designer) })
	if idx < 0 || idx != s.shell.Active() {
		return nil
	}
	return s.designer.VoiceSurface()
}

// voiceChatLog is the mci chat session that keeps what voice commands said
// and did: one session per person and project, its ticket id remembered in the
// session state. Client, person and project are resolved per call, so a project
// switch and another sign-in are followed.
type voiceChatLog struct {
	s       *MainPage
	tickets map[voiceOwner]string // as the session state, which may not be stored
}

type voiceOwner struct{ person, project string }

// owner says whose session it is about.
//
// **On error:** the server does not say who is signed in.
func (v *voiceChatLog) owner() (voiceOwner, error) {
	cfg := appsettings.Load()
	id := v.s.person.ask(cfg.ServerURL, cfg.DataToken()).id
	if id == "" {
		return voiceOwner{}, errors.New("the server does not say who is signed in")
	}
	return voiceOwner{id, v.s.designer.ProjectRoot()}, nil
}

// TicketID is the session of the person in the project, opened on first need.
func (v *voiceChatLog) TicketID(ctx context.Context) (string, error) {
	o, err := v.owner()
	if err != nil {
		return "", err
	}
	if id := v.tickets[o]; id != "" {
		return id, nil
	}
	if id := session.Load().ForProject(o.project).VoiceChats[o.person]; id != "" {
		return id, nil
	}
	return v.open(ctx)
}

// Reopen opens a new session after the current one was refused.
func (v *voiceChatLog) Reopen(ctx context.Context) (string, error) {
	return v.open(ctx)
}

func (v *voiceChatLog) open(ctx context.Context) (string, error) {
	o, err := v.owner()
	if err != nil {
		return "", err
	}
	id, err := chatclient.New(gql.ClientFromAppSettings()).Open(ctx, "Voice commands", "", "")
	if err != nil {
		return "", err
	}
	if v.tickets == nil {
		v.tickets = map[voiceOwner]string{}
	}
	v.tickets[o] = id
	if err := session.SetVoiceChat(o.project, o.person, id); err != nil {
		log.Printf("voice: the chat session could not be saved: %v", err)
	}
	return id, nil
}

// Note appends history rows without running a turn.
func (v *voiceChatLog) Note(ctx context.Context, ticketID string, rows []chatclient.NoteRow) error {
	_, err := chatclient.New(gql.ClientFromAppSettings()).Note(ctx, ticketID, rows)
	return err
}

// Send posts one message to the session.
func (v *voiceChatLog) Send(ctx context.Context, ticketID, text string) error {
	_, err := chatclient.New(gql.ClientFromAppSettings()).Send(ctx, ticketID, text, nil, "", "")
	return err
}

// drainVoiceUI runs the queued presence deliveries on the UI thread.
func (s *MainPage) drainVoiceUI() {
	for {
		select {
		case fn := <-s.voiceUI:
			fn()
		default:
			return
		}
	}
}

// wireProjectMenu attaches the project dropdown to the shell's chrome (the
// rail's trailing action cell today; whatever the shell owns after a
// re-skin). Build() adds the action with a no-op click (a MenuItem's OnClick
// is a func, so it can't live in Build()'s round-trip); the items attach
// here against the freshly-registered command registry.
// voiceHotkey is the start/stop surface the shell drives for the global
// voice hotkey; *voice.Hotkey satisfies it, tests substitute a fake.
// The controller behind the callbacks turns speech into commands mci
// answers, so the hotkey registers only while mci is present.
type voiceHotkey interface {
	Start(onDown, onUp func()) error
	Stop()
	ActiveCombo() string
}

// defaultVoiceHotkey builds the real system-wide hotkey when this platform
// has one to register. System-wide hotkeys exist on Windows only; the
// browser build (and every other platform) has none, and that is not an
// error — the in-app F8 hold key drives the controller there. Microphone
// capture is gated separately, by voice.Supported.
func defaultVoiceHotkey() (voiceHotkey, bool) {
	if !voice.HotkeySupported() {
		return nil, false
	}
	return &voice.Hotkey{}, true
}

// postUI marshals fn back to the UI thread (run by Update via
// drainVoiceUI). Non-blocking: a stalled UI drops an advisory post rather
// than wedging the poster (the presence probe, the hotkey goroutine).
func (s *MainPage) postUI(fn func()) {
	select {
	case s.voiceUI <- fn:
	default:
	}
}

// attachPresence hands the watcher to the pages whose load paths it gates.
// Runs before any page wires its loads, so the first Update already sees
// the gate; the watcher itself starts probing in wirePresence.
func (s *MainPage) attachPresence(w *PresenceWatcher) {
	if tr := shellPageOf[*Training](s.shell); tr != nil {
		tr.SetPresenceWatcher(w)
	}
	if rv := shellPageOf[*Models](s.shell); rv != nil {
		rv.SetPresenceWatcher(w)
	}
	if gq := shellPageOf[*GpuQueue](s.shell); gq != nil {
		gq.SetPresenceWatcher(w)
	}
	// Objectives loads nothing (wireCards(nil) with no server call), so it
	// needs no gate: hiding its tab is the whole of its absence behavior.
}

// wirePresence subscribes the dev-only surfaces to mci's presence and
// starts the probe. Runs after session restore so the initial application
// can move the selection off a restored dev tab while mci is absent.
func (s *MainPage) wirePresence() {
	if s.presence == nil {
		s.presence = NewPresenceWatcher(shellPresenceCheck, s.postUI)
		s.attachPresence(s.presence)
	}
	s.presence.Subscribe(func(present bool) { s.applyPresence(present) })
	s.applyPresence(s.presence.Present())
	s.presence.Start()
	// The probe loop and the hotkey run off the UI goroutine and both hold
	// the shell, so a shell that is unmounted has to end them or it stays
	// reachable for the life of the process.
	s.AddUnmountCancel(s.stopBackground)
}

// stopBackground ends what the shell runs off the UI goroutine: the presence
// probe and the voice hotkey. Unmounting the shell calls it; it is safe to
// call twice and safe before either was started.
//
// **invariant:** an unmounted shell has no goroutine of its own left. A new
// background loop the shell starts is stopped here, or the shell (and every
// page under it) can never be freed.
func (s *MainPage) stopBackground() {
	if s.presence != nil {
		s.presence.Stop()
	}
	if s.hotkey != nil {
		s.hotkey.Stop()
		s.hotkey = nil
	}
	s.stopVoiceController()
	s.stopVoiceBridge()
	s.stopServerNotices()
}

// applyPresence shows or hides the dev-only surfaces for mci's presence.
// Runs on the UI goroutine (boot and the watcher's deliveries), so it
// mutates widgets directly.
func (s *MainPage) applyPresence(present bool) {
	s.updateDevTabs(present)
	s.updateVoiceHotkey(present)
	if present {
		s.presenceGained()
	}
}

// presenceGained reloads the guarded pages once mci is attached, so a tab
// first shown after mci appears paints data instead of an empty page. The
// guards make each of these a no-op while absent.
func (s *MainPage) presenceGained() {
	if tr := shellPageOf[*Training](s.shell); tr != nil {
		tr.PresenceGained()
	}
	if rv := shellPageOf[*Models](s.shell); rv != nil {
		rv.PresenceGained()
	}
}

// devTabIndices returns the page indices of the four mci-only tabs —
// Objectives, Models (the Training page), GPU and Review — matched by page
// type, never rail position, so a shell reorder stays correct.
func (s *MainPage) devTabIndices() []int {
	if s.shell == nil {
		return nil
	}
	var out []int
	for _, match := range []func(core.Widget) bool{
		func(w core.Widget) bool { _, ok := w.(*Objectives); return ok },
		func(w core.Widget) bool { _, ok := w.(*Training); return ok },
		func(w core.Widget) bool { _, ok := w.(*GpuQueue); return ok },
		func(w core.Widget) bool { _, ok := w.(*Models); return ok },
	} {
		if i := ShellPageIndex(s.shell, match); i >= 0 {
			out = append(out, i)
		}
	}
	return out
}

// updateDevTabs hides the four dev tabs while mci is absent and shows them
// when it attaches. Build() keeps declaring all four (the glimmer rule:
// what is conditional is hidden, never left out of Build()): hiding is the
// destination button's own visibility, which the ButtonGroup layout and
// paint already skip. If the selected tab becomes hidden, the selection
// moves to the first visible tab.
func (s *MainPage) updateDevTabs(present bool) {
	if s.shell == nil {
		return
	}
	hidden := map[int]bool{}
	for _, i := range s.devTabIndices() {
		if btn := shellDestButton(s.shell, i); btn != nil {
			btn.SetVisible(present)
		}
		if !present {
			hidden[i] = true
		}
	}
	if !present && hidden[s.shell.Active()] {
		for i := 0; i < s.shell.PageCount(); i++ {
			if hidden[i] {
				continue
			}
			if btn := shellDestButton(s.shell, i); btn != nil && !btn.IsVisible() {
				continue
			}
			s.shell.Select(i)
			break
		}
	}
}

// updateVoiceHotkey brings the voice-command surface up and down with
// mci's presence. While mci is present and the platform can capture a
// microphone, one voicecmd.Controller exists: the hold records, the
// release transcribes and speaks the command to the designer. The bar's
// mic lives and dies with that controller. The
// system-wide hotkey (Win+H, or Ctrl+Win+H when the OS reserves it)
// registers only where the platform has one; the browser has none and
// that is not an error — the in-app F8 hold key drives the same
// controller there. Without mci nothing answers a command, so the
// controller goes away with the presence.
func (s *MainPage) updateVoiceHotkey(present bool) {
	if !present {
		if s.hotkey == nil && s.voiceCtrl == nil {
			return
		}
		if s.hotkey != nil {
			s.hotkey.Stop()
			s.hotkey = nil
		}
		s.stopVoiceController()
		s.setVoiceMicShown(false)
		return
	}
	if s.voiceCtrl != nil {
		return
	}
	supported := voice.Supported
	if s.voiceSeams.Supported != nil {
		supported = s.voiceSeams.Supported
	}
	if !supported() {
		return
	}
	ctrl := s.newVoiceController()
	unsub := ctrl.Subscribe(s.voiceEvent)
	s.voiceCtrl = ctrl
	s.voiceUnsub = unsub
	s.setVoiceMicShown(true)
	newHK := s.newVoiceHotkey
	if newHK == nil {
		newHK = defaultVoiceHotkey
	}
	if hk, ok := newHK(); ok && hk != nil {
		if err := hk.Start(ctrl.KeyDown, ctrl.KeyUp); err != nil {
			log.Printf("voice hotkey unavailable: %v", err)
		} else {
			s.hotkey = hk
			log.Printf("voice hotkey active: hold %s to speak a command", hk.ActiveCombo())
			s.setVoiceTooltip(false)
			return
		}
	}
	log.Printf("voice: hold F8 to speak a command")
}

// wireVoiceHoldKey installs the in-app press-and-hold voice key: F8, with
// no modifiers, starts a recording on key-down and ends it on key-up — on
// every platform, whenever a controller exists. Key events bubble from
// the focused widget to the root and the handlers sit on the shell root,
// so the key works wherever focus is; a widget that handled F8 itself
// would win, and none does.
//
// The handlers run on the UI goroutine, but the controller's KeyDown and
// KeyUp block until their status publishes reach the UI thread — the same
// rendezvous the system hotkey's message-loop goroutine waits on — so the
// key events hand off to a worker that keeps their order: the UI thread
// never waits on the controller, and one hold's down always precedes its
// up. The worker ends with the shell.
func (s *MainPage) wireVoiceHoldKey() {
	hold := make(chan func(), 8)
	go func() {
		for {
			select {
			case fn := <-hold:
				fn()
			case <-s.voiceStopped:
				return
			}
		}
	}()
	s.OnKeyDown = func(ev *core.KeyEvent) {
		if ev.Key != core.KeyF8 || ev.Repeat || ev.Modifiers != 0 {
			return
		}
		ctrl := s.voiceCtrl
		if ctrl == nil {
			return
		}
		ev.Handled = true
		s.voiceHeld = true
		select {
		case hold <- func() { ctrl.KeyDown() }:
		default:
		}
	}
	s.OnKeyUp = func(ev *core.KeyEvent) {
		if ev.Key != core.KeyF8 || !s.voiceHeld {
			return
		}
		ev.Handled = true
		s.voiceHeld = false
		if ctrl := s.voiceCtrl; ctrl != nil {
			select {
			case hold <- func() { ctrl.KeyUp() }:
			default:
			}
		}
	}
}

// wireProjectMenu puts the project actions on the shell's Brand button,
// which always owns the menu; the rows resolve through the action registry.
func (s *MainPage) wireProjectMenu() {
	items := []menus.MenuItem{
		{ActionID: "page.new"},
		{ActionID: "project.open"},
		{ActionID: "project.new"},
	}
	if btn, ok := core.FindByID(s, topBarProjectID).(*inputs.Button); ok && btn != nil {
		btn.Menu = items
		btn.SetTooltip("Project menu")
		btn.SetVisible(true)
	}
	s.giveProjectMenuActions()
	dir := ""
	if s.designer != nil {
		dir = s.designer.ProjectRoot()
	}
	s.refreshTopBarProject(dir)
}

// giveProjectMenuActions forwards the action registry to the live tree's
// project-menu buttons, so ActionID rows resolve at open time. The bar's
// project button and a re-skinned shell's project button are both regular
// tree children, so one walk covers them.
func (s *MainPage) giveProjectMenuActions() {
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil {
			return
		}
		if b, ok := w.(*inputs.Button); ok && len(b.Menu) > 0 {
			for _, it := range b.Menu {
				if it.ActionID != "" {
					b.SetActions(s.commands)
					break
				}
			}
		}
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	walk(s)
}

func (s *MainPage) applyMainPageStyling() {
	bg := theme.Active().Tokens.SurfaceDim
	s.SetStyle(&render.Style{BackgroundColor: &bg})
}

// bindThemeUndoRedo scopes the Theme editor's own (non-document) history
// over the shared edit.undo/edit.redo verbs: focus inside the Theme page
// resolves to themestate, focus elsewhere to the canvas/document handlers.
func (s *MainPage) bindThemeUndoRedo() {
	tp, ok := core.FindByID(s, "theme-page").(*ThemePage)
	if !ok || tp == nil {
		return
	}
	notifyFn := s.env.Notify
	_, _ = s.commands.Handle(tp, "edit.undo", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
		ok, err := themestate.Undo()
		if ok {
			notifyFn.Clear(undoTopic)
		} else {
			notifyFn.Info(undoTopic, "Nothing to undo.")
		}
		reportThemeSaveErrorTo(notifyFn, err)
		return action.Result{}, nil
	}})
	_, _ = s.commands.Handle(tp, "edit.redo", action.Handler{Run: func(context.Context, action.Args) (action.Result, error) {
		ok, err := themestate.Redo()
		if ok {
			notifyFn.Clear(redoTopic)
		} else {
			notifyFn.Info(redoTopic, "Nothing to redo.")
		}
		reportThemeSaveErrorTo(notifyFn, err)
		return action.Result{}, nil
	}})
}

// installShortcuts binds the seven root chords to their action ids. The
// dispatcher offers unhandled key-downs to the registry from the focused
// widget (or the root when nothing is focused); a widget that handles the
// key first still wins, repeats never fire. Saving is on Cmd on a Mac, where the
// browser would save the web page otherwise.
func (s *MainPage) installShortcuts() {
	_ = s.commands.Bind(action.Chord{Key: core.KeyF5}, "view.preview")
	_ = s.commands.Bind(action.Chord{Key: core.KeyS, Mods: core.ModPrimary}, "file.save")
	_ = s.commands.Bind(action.Chord{Key: core.KeyS, Mods: core.ModPrimary | core.ModShift}, "file.saveAll")
	_ = s.commands.Bind(action.Chord{Key: core.KeyZ, Mods: core.ModCtrl}, "edit.undo")
	_ = s.commands.Bind(action.Chord{Key: core.KeyZ, Mods: core.ModCtrl | core.ModShift}, "edit.redo")
	_ = s.commands.Bind(action.Chord{Key: core.KeyY, Mods: core.ModCtrl}, "edit.redo")
	_ = s.commands.Bind(action.Chord{Key: core.KeyK, Mods: core.ModCtrl}, "palette.open")
}

// SetFonts wires the font environment into the page tree after the async
// catalog load completes. Installs render.CustomFaceResolver so richtext
// editors can paint custom typefaces.
func (s *MainPage) SetFonts(env *fontstore.Env) {
	s.Fonts = env
	s.env.Fonts = env
	if s.filesPage != nil {
		s.filesPage.docs.SetFonts(env)
	}
	// The Theme page's font cards need the store too, or a non-bundled family
	// pick saves its token but never loads the face (looks unsaved).
	if tp, ok := core.FindByID(s, "theme-page").(*ThemePage); ok {
		tp.SetFonts(env)
		tp.SetNotify(s.env.Notify)
	}
	render.CustomFaceResolver = env.Registry.Face
}
