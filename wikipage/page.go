package wikipage

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// Page is the wiki client. Build one with New, give it its server with Wire,
// and mount it; it asks the server for nothing before it is first shown, or
// before an address opens a page of it. Every method runs on the UI goroutine.
//
// **invariant:** ref, view, the write target, the explorer, the editable switch
// and the co-editing channel change only in useRef, together.
// **invariant:** wiki, and with it everything known of its pages and drafts, is one
// repository's and changes only in useRepo.
// **invariant:** posted is the only state another goroutine touches.
type Page struct {
	*core.BaseWidget
	opts Options
	docs *docpage.Page
	bar  *DraftBar
	// modals are the dialogs Build declares, on their shelf.
	modals []*dialogs.Dialog

	bind    Binding
	wiki    *wikifs.WikiFS
	view    *wikifs.View
	store   *omnifs.UploadsFS // uploads
	ref     files.Ref         // the draft shown, "" for the published pages
	wired   bool
	started bool

	repos reposState // the wiki's repositories, and which one shows (repos.go)

	access    wikifs.Access
	accessErr error
	accessIn  bool // access, or accessErr, is the server's answer

	drafts     []wikifs.Draft
	draftsErr  error
	draftsIn   bool
	created    map[files.Ref]bool // made here, maybe not listed yet
	unsent     []string           // the topics of messages with a comment that was not sent
	draftsSoon bool
	// draftsAsked counts the lists asked for, and draftsGot is the latest in.
	draftsAsked, draftsGot int

	active   string             // the page in front
	problems map[string]*notice // by page, about saving it
	general  *notice            // about the draft or the wiki
	unread   *listFailure       // nil when the last list of pages came
	missing  *notice            // an address that leads nowhere
	saving   map[string]int     // saves out, by page
	settled  func()             // runs when no save is out
	checks   atomic.Bool        // validation as you type is on

	schema *editors.MetaSchema
	groups []string
	metas  map[string]*editors.MetaPanel
	heads  map[string][]heading      // headings of pages asked about
	langs  map[string]*pageLanguages // of pages asked about
	// langChanges counts the changes of the language; only the last one takes the page in front along.
	langChanges int
	// linkTyped is the link target to ask the server about when no other follows it.
	linkTyped string

	nav       navigator
	following bool   // an address is being opened
	atPath    string // the page and heading the current address stands for
	atAnchor  string
	newRef    bool            // the draft changed since the address was given
	opening   opening         // the page last asked for while it is read, and the heading wanted in it
	revealed  bool            // the explorer was opened down to the page in front
	pressed   string          // the page of the explorer row under the button that is down
	left      map[place]int   // how far down a page was when it was left
	returning bool            // an address led to the page in front, and not a link
	early     *place          // an address that came while nobody was signed in
	waiting   []func()        // texts to bring back once it is known what the person may do
	bringing  bool            // one of them is under way
	unlisted  []func()        // folders the explorer asked for before the page started
	reading   map[string]bool // pages asked for and not open yet
	wanted    string          // the page last asked for
	unroute   []func()
	pane      string // the id of what is in the place of the pages: draftsID, languagesID, searchID, "" for the pages
	search    *SearchView
	// fetching are the files on their way to the person, by path.
	fetching map[string]*wikifs.View

	servedPage servedPage // the plugin's page in a dialog
	servedList servedList // the plugin's list of drafts
	servedOut  map[*servedCall]bool
	closed     bool     // the page is unmounted
	onDrafts   []func() // to run when the drafts are there, see whenNamed

	ask     askState
	creates string // the folder the New dialog creates in
	newDeck bool   // it creates a presentation
	review  reviewDialogs
	aside   draftAside
	guides  guideDialogs
	printed wikifs.Printed // of the page that asks what of it to print
	chat    core.Widget
	assist  assist // dictation and the other help with writing
	phone   phone
	tongues *LanguagesPane
	jobs    translating

	people map[string]string // names by user id, "" for an account without one
	askMe  bool              // the person's own name is wanted
	moves  []*movedReview    // pages whose comments have yet to follow them
	// atSuggestion is the page to show the first suggestion of once it is open.
	atSuggestion string
	pictures     []*picture // being stored, or waiting to be tried again
	sending      *picture
	leftOut      []leftOut // pictures of other sites that could not be had, until told
	rowsSeen     int       // rows of the explorer, as last looked at
	errorsShown  int       // errors of the page in front, as the bar last said

	live     liveState
	stopLive context.CancelFunc
	timers   []timer

	refused core.Publisher[struct{}]

	mu     sync.Mutex
	posted []func()
}

type opening struct{ path, anchor string }

type timer struct {
	start time.Time
	wait  time.Duration
	fn    func()
}

// New builds the page, not yet bound to a server.
func New(opts Options) *Page {
	p := &Page{
		BaseWidget: core.NewBaseWidget("wikipage"),
		opts:       opts,
		problems:   map[string]*notice{},
		saving:     map[string]int{},
		created:    map[files.Ref]bool{},
		metas:      map[string]*editors.MetaPanel{},
		heads:      map[string][]heading{},
		langs:      map[string]*pageLanguages{},
		left:       map[place]int{},
		people:     map[string]string{},
		jobs:       translating{mine: map[string]bool{}},
	}
	p.SetSelf(p)
	p.assist.init(p)
	p.OnKeyDown = p.assist.fieldKey
	p.Build()
	for _, c := range p.Children() {
		if d, ok := c.(*docpage.Page); ok {
			p.docs = d
		}
	}
	own := core.FindByID(p, "wiki-guide-dialogs").(*GuideDialogs)
	own.page = p
	for _, c := range append(slices.Clone(core.FindByID(p, "wiki-dialogs").Children()), own.Children()...) {
		if d, ok := c.(*dialogs.Dialog); ok {
			p.modals = append(p.modals, d)
		}
	}
	p.search = core.FindByID(p, "wiki-search").(*SearchView)
	p.search.page = p
	p.listLanguages()
	p.bar = newDraftBar(p)
	p.repos.picker = newRepoPicker(p)
	stamp(p.docs.ExplorerHeader(), p.repos.picker)
	stamp(p.docs.Header(), p.bar)
	p.docs.Header().SetVisible(true)
	p.AddUnmountCancel(p.close)
	p.sync()
	return p
}

// SetOptions replaces the options given to New, for a host whose layout builds
// the page before the host knows them. Call it before Wire.
func (p *Page) SetOptions(o Options) {
	p.opts = o
	p.sync()
}

// OfferChat gives the page its "Ask the wiki" panel, or takes it away with nil, for a
// host that learns only from the server whether there is one: Options.ChatPanel, later.
func (p *Page) OfferChat(build func() core.Widget) {
	if build == nil {
		p.dropChat()
	}
	p.opts.ChatPanel = build
	p.sync()
}

// newWikiDocs is the document page as page.glimmer.go declares it.
func newWikiDocs() *docpage.Page { return docpage.New() }

// dialogShelf holds the dialogs Build declares. It takes no room and is never
// shown. An open dialog has its place on the screen, which a parent that laid
// out its children would take from it, so the shelf lays out none.
//
// **invariant:** Layout never reaches a child.
type dialogShelf struct{ *core.BaseWidget }

func newDialogShelf() *dialogShelf {
	s := &dialogShelf{core.NewBaseWidget("wiki-dialogs")}
	s.SetSelf(s)
	s.SetVisible(false)
	return s
}

// Measure implements core.Widget.
func (s *dialogShelf) Measure(render.Constraints) render.Size { return render.Size{} }

// Layout implements core.Widget.
func (s *dialogShelf) Layout(r render.Rect) { s.SetBounds(r) }

// stamp shows w, which is built at run time, as the one item of c.
func stamp(c *inputs.Container, w core.Widget) {
	c.SetSource(data.NewStringsRows(data.NewStrings(w.ID())), func() (core.Widget, func(data.Row)) {
		return w, func(data.Row) {}
	})
}

// lookup finds a widget of the page or of one of its dialogs.
func (p *Page) lookup(id string) core.Widget {
	for _, d := range p.modals {
		if w := core.FindByID(d, id); w != nil {
			return w
		}
	}
	return core.FindByID(p, id)
}

func (p *Page) find(id string) *core.BaseWidget {
	w := p.lookup(id)
	if w == nil {
		return core.NewBaseWidget(id)
	}
	return w.Base()
}

// Wire binds the page to its server. Call it once, before the page is shown. While
// the binding has no token nobody is signed in: the page asks the server for
// nothing, and an address waits until Retarget brings one.
func (p *Page) Wire(b Binding) {
	words := p.opts.Labels
	p.docs.Options = docpage.Options{
		CollabChannel:     p.channel,
		ConfigureMarkdown: p.configureEditor,
		OnLink:            p.followLink,
		ConfigureDeck:     p.configureDeck,
		OnNewSlides:       func() { p.openNewDeck(p.folderInFront(), "") },
		ConfigureExplorer: p.configureExplorer,
		OnActivePath:      p.activeChanged,
		OnOpenError:       p.openFailed,
		OnExplorerError:   p.explorerFailed,
		RowFile:           func(e files.FileEntry) string { page, _ := p.wiki.RowPage(e, p.ref); return page },
		Author:            func() string { return p.bind.Viewer.ID },
		AuthorName:        p.personName,
		Mentions:          p.mentions,
		OnReviewStatus:    p.sync,
		OnDirty:           func(string) { p.sync() }, // errorsText
		Openers:           p.openers(),
		BeforeSave:        p.beforeSave,
		TabTitle:          p.PageTitle,
		Labels: docpage.Labels{
			Explorer: cmp.Or(words.Explorer, "Pages"),
			Root:     cmp.Or(words.Root, "Home"),
			Prompt:   cmp.Or(words.Prompt, "Choose a page to open it."),
		},
	}
	p.docs.SetEditable(false)
	p.connect(b)
	p.docs.Wire(p.opts.Notify)
	p.wired = true
	fe := p.docs.Explorer()
	press := fe.OnMouseDown
	fe.OnMouseDown = func(ev *core.MouseEvent) {
		p.explorerPressed(ev) // before the rows move
		press(ev)
	}
	fe.OnClick = p.explorerClicked
	p.wireRoutes()
	p.sync()
}

// Retarget binds the page to another server, person or token. A new token for
// the same person on the same server keeps every tab. Anything else starts
// afresh: the tabs close, so a host calls Leave first. Without a token the person
// has signed out: everything stops and the tabs stay for when they are back.
func (p *Page) Retarget(b Binding) {
	old := p.bind
	if b.Token == "" && old.Token != "" {
		p.bind.Token, p.bind.Relay = "", nil
		p.wiki.SetToken("")
		if p.stopLive != nil {
			p.stopLive()
			p.stopLive = nil
		}
		return
	}
	if b.Endpoint == old.Endpoint && b.Viewer.ID == old.Viewer.ID && old.Viewer.ID != "" {
		p.bind = b
		p.wiki.SetToken(b.Token)
		p.store = omnifs.NewUploadsFS(gql.New(b.Endpoint, b.Token))
		p.applyMode() // the next documents co-edit with the new token
		if p.started {
			p.listen()
			p.refresh()
			p.followEarly()
		}
		return
	}
	p.connect(b)
	if p.started && b.Token != "" {
		p.load()
		if !p.followEarly() {
			p.openHome()
		}
	}
}

// followEarly opens the address that came while nobody was signed in.
func (p *Page) followEarly() bool {
	pl := p.early
	p.early = nil
	if pl != nil {
		p.follow(*pl)
	}
	return pl != nil
}

// Leave runs next once nothing unsaved would be lost by leaving the wiki: at
// once, after a save that succeeded, or after the person chose to discard what is
// not saved. cancel, which may be nil, runs when they stay. The questions show in
// the page, so a host raises it first.
func (p *Page) Leave(next, cancel func()) { p.guard(next, cancel) }

// SetViewer names the signed-in person, for a host that learns who it is after
// Wire.
func (p *Page) SetViewer(v Viewer) {
	p.bind.Viewer = v
	p.docs.AuthorChanged()
}

// Refused tells of a call that the server refused because it does not take the
// binding's token: it is over, or was revoked. Package wikihost makes sure and tells
// the application.
func (p *Page) Refused() *core.Publisher[struct{}] { return &p.refused }

// Find asks for a page by its title or address, starting from query.
func (p *Page) Find(query string) { p.openFind(query) }

// connect binds a server and shows its published pages.
func (p *Page) connect(b Binding) {
	p.dropChat()                     // it shows what the person before asked
	for _, topic := range p.unsent { // and these what they wrote
		p.opts.Notify.Clear(topic)
	}
	p.unsent = nil
	p.assist.forget(b)
	p.bind = b
	p.store = omnifs.NewUploadsFS(gql.New(b.Endpoint, b.Token))
	p.people, p.askMe = map[string]string{}, false
	p.left = map[place]int{}
	p.forgetRepos()
	p.useRepo("")
}

// useRepo shows the published pages of one of the server's repositories: the one place
// where the wiki changes. Open tabs close without a question, as in useRef.
func (p *Page) useRepo(name string) {
	p.dropSigning()
	p.repos.name, p.repos.lost, p.general = name, nil, nil
	p.wiki = wikifs.New(p.bind.Endpoint, p.bind.Token)
	p.leaveServed()
	p.wiki.SetRepo(name)
	p.wiki.SetLanguage(p.wantedLanguage())
	p.wiki.Refused().Subscribe(p.refused.Publish)
	p.access, p.accessErr, p.accessIn = wikifs.Access{}, nil, false
	p.drafts, p.draftsErr, p.draftsIn, p.draftsSoon = nil, nil, false, false
	p.created = map[files.Ref]bool{}
	p.schema, p.groups = nil, nil
	p.settled, p.saving = nil, map[string]int{}
	p.timers, p.moves, p.waiting, p.bringing = nil, nil, nil, false
	p.jobs = translating{mine: map[string]bool{}}
	p.tongues.forget()
	p.docs.DropReviews()
	p.closeReviews()
	p.closeQuestions()
	p.guides = guideDialogs{}
	p.syncDrafts()
	p.search.connected()
	p.useRef("")
	p.syncRepos()
}

// start asks the server for everything the page shows, the first time it is
// needed.
func (p *Page) start() {
	if p.started || !p.wired || p.bind.Token == "" {
		return
	}
	p.started = true
	for _, list := range p.unlisted {
		list()
	}
	p.unlisted = nil
	p.load()
	if !p.followEarly() && !p.routeAtStart() {
		p.openHome()
	}
}

func (p *Page) load() {
	p.loadRepos() // which listens for changes, once it is known where
	p.loadAccess()
	p.loadDrafts()
	p.loadSchema()
	p.loadPages()
	p.sync() // it says that it loads
}

func (p *Page) close() {
	p.closed = true
	p.leaveServed()
	p.dropSigning()
	p.assist.drop()
	if p.stopLive != nil {
		p.stopLive()
		p.stopLive = nil
	}
	for _, fn := range p.unroute {
		fn()
	}
	p.unroute = nil
	for _, d := range p.modals {
		d.Close()
		core.FireUnmount(d)
	}
}

// useRef shows ref: the one place where the explorer, the reads, the write
// target and the channel change. Open tabs close without a question, so callers
// go through guard.
func (p *Page) useRef(ref files.Ref) {
	p.assist.drop()
	p.docs.CloseAllEditors()
	p.ref, p.view = ref, p.wiki.At(ref)
	p.wiki.SetDraft(ref)
	p.problems, p.missing, p.general, p.unread = map[string]*notice{}, nil, nil, nil
	p.newRef, p.opening = true, opening{}
	p.reading, p.wanted = map[string]bool{}, ""
	p.pictures, p.sending = nil, nil
	p.metas, p.heads, p.langs = map[string]*editors.MetaPanel{}, map[string][]heading{}, map[string]*pageLanguages{}
	p.applyMode()
	p.unlisted = nil
	backend := &pageFS{View: p.view, p: p}
	if p.wired {
		p.docs.Rebind(backend, "/")
	} else {
		p.docs.UseFS(backend, "/")
	}
	if p.started {
		p.loadPages()
	}
	p.sync()
}

// canEdit reports whether pages may be edited here and now.
func (p *Page) canEdit() bool { return p.ref != "" && p.access.Edit }

// applyMode turns editing, the checks and co-editing on or off for the draft
// and the person.
func (p *Page) applyMode() {
	on := p.canEdit()
	p.checks.Store(on)
	if on {
		p.docs.UseCollab(p.relay(), gql.New(p.bind.Endpoint, p.bind.Token))
	} else {
		p.docs.UseCollab(nil, nil)
	}
	p.docs.SetEditable(on)
	p.docs.SetTabs(!p.reads())
	p.docs.SetCommenting(p.ref != "" && p.accessIn && p.accessErr == nil)
}

// channel is the co-editing channel of a page: the draft, escaped so that it
// holds no "/", then the page's path, which starts with one.
func (p *Page) channel(pagePath string) string {
	if group := p.repoGroup(); group != "" {
		return repoChannelFor(group, p.repos.name, p.ref, pagePath)
	}
	return channelFor(p.ref, pagePath)
}

func channelFor(ref files.Ref, pagePath string) string {
	return "doc.wiki." + escapeSegment(string(ref)) + pagePath
}

// loadAccess asks what the person may do. Until the answer, and after a
// failure, they may only read.
func (p *Page) loadAccess() {
	w := p.wiki
	w.Access(func(a wikifs.Access, err error) {
		could := p.canEdit()
		p.access, p.accessErr, p.accessIn = a, err, true
		p.aside.nobody = nil // they may be told who there is by now
		if errors.Is(err, wikifs.ErrServerSwitched) {
			return
		}
		p.applyMode()
		p.assist.look()
		if !could && p.canEdit() {
			// The tabs opened for reading, without settings or co-editing.
			active, open := p.active, p.docs.OpenPaths()
			p.docs.CloseAllEditors()
			for _, o := range open {
				p.docs.OpenPath(o)
			}
			if active != "" {
				p.docs.OpenPath(active)
			}
		}
		p.bringWaiting()
		p.firstJobs()
		p.syncDrafts()
		p.sync()
	})
}

// loadPages reads the page list of the draft shown, for titles and links.
func (p *Page) loadPages() {
	ref, w := p.ref, p.wiki
	w.LoadPages(ref, func(_ []wikifs.Page, err error) {
		if p.ref != ref || p.wiki != w {
			return
		}
		if err != nil {
			p.listFailed(err)
		} else {
			p.unread = nil
			p.docs.RefreshTitles()
			p.markRow()
			p.firstJobs()
		}
		p.sync()
	})
}

// listFailure is why the list of pages could not be read.
type listFailure struct {
	err   error
	after int // it shows once this list of drafts is in, as Page.draftsGot counts them
}

// listFailed takes a list of pages that could not be read. In a draft it may be that the
// draft is gone, which the server does not say: the list of drafts does, and then
// the bar says that alone.
func (p *Page) listFailed(err error) {
	if p.unread != nil {
		p.unread.err = err
		return
	}
	p.unread = &listFailure{err: err}
	if p.ref != "" {
		p.unread.after = p.draftsAsked + 1
		p.soonDrafts()
	}
}

func (p *Page) unreadNotice() *notice {
	if p.unread == nil || p.draftsGot < p.unread.after {
		return nil
	}
	return &notice{severity: inputs.NoticeError, text: "The list of pages could not be loaded: " + plain(p.unread.err),
		actions: []noticeAction{{"Try again", func() { p.unread = nil; p.refresh() }}}}
}

// explorerFailed takes a folder that the explorer could not list: the bar says that.
func (p *Page) explorerFailed(err error) bool {
	var f listError
	if !errors.As(err, &f) {
		return false
	}
	if f.view == p.view { // else it is about a draft that was left meanwhile
		p.listFailed(f.error)
		p.sync()
	}
	return true
}

// markRow selects the row of the page in front in the explorer, when it has one
// there. A choice of several rows is the person's and stays.
func (p *Page) markRow() {
	fe := p.docs.Explorer()
	if p.active == "" || fe == nil || len(fe.SelectedNodes()) > 1 {
		return
	}
	n := p.pageRow()
	if n != nil && fe.IsSelected(n) {
		return
	}
	fe.ClearSelection()
	if n != nil {
		fe.Tree.Select(n)
	}
}

// pageRow is a row that shows and opens the page in front, nil when none does. A page in
// several guides has several rows: the one that was clicked comes first.
func (p *Page) pageRow() *inputs.TreeNode {
	fe := p.docs.Explorer()
	for _, n := range append(slices.Clone(fe.SelectedNodes()), fe.VisibleNodes()...) {
		if e, ok := fe.EntryForNode(n); ok {
			if page, ok := p.wiki.RowPage(e, p.ref); ok && page == p.active {
				return n
			}
		}
	}
	return nil
}

// refresh reads everything again: after a reconnect, and on request.
func (p *Page) refresh() {
	p.wiki.Refresh()
	p.loadRepos()
	p.loadAccess()
	p.loadDrafts()
	if p.schema == nil {
		p.loadSchema()
	}
	p.loadPages()
	p.checkOpen(p.docs.OpenPaths())
}

// pages are the pages of the draft shown, as last listed.
func (p *Page) pages() []wikifs.Page {
	list, _ := p.wiki.CachedPages(p.ref)
	return list
}

// PageTitle is a page's title, or for a page neither listed nor read its name.
func (p *Page) PageTitle(pagePath string) string {
	if wikifs.IsGuidePath(pagePath) {
		return p.guideTitle(pagePath)
	}
	for _, pg := range p.pages() {
		if pg.Path == pagePath && pg.Title != "" {
			return pg.Title
		}
	}
	if t := p.wiki.ReadTitle(pagePath, p.ref); t != "" {
		return t
	}
	base := strings.TrimSuffix(path.Base(pagePath), wikifs.Ext(pagePath))
	if base == "_index" || base == "index" {
		if dir := path.Dir(pagePath); dir != "/" {
			return path.Base(dir)
		}
		return "Home"
	}
	return base
}

// Docs is the document page inside, for a host that binds its commands to it
// (docpage.Page.FocusedEditor, SaveAll).
func (p *Page) Docs() *docpage.Page { return p.docs }

// HasUnsavedChanges reports whether a tab holds text that is not saved, or a
// comment or suggestion is not stored.
func (p *Page) HasUnsavedChanges() bool { return p.docs.HasUnsavedChanges() || len(p.moves) > 0 }

// unsavedText reports whether a tab holds text that is not saved.
func (p *Page) unsavedText() bool { return len(p.docs.DirtyEditorPaths()) > 0 }

// BringBack opens the draft and in it the document of u with u's edits, not saved, see
// docpage.Page.BringBack. The page need not show yet.
//
// **On error:** done gets it, also when another draft has unsaved text or the person may
// not edit. The edits are in no tab.
func (p *Page) BringBack(draft files.Ref, u docpage.UnsavedText, done func(error)) {
	wiki, answer := p.wiki, done
	done = func(err error) {
		answer(err)
		if p.wiki == wiki {
			p.bringing = false
			p.bringWaiting()
		}
	}
	p.waiting = append(p.waiting, func() {
		switch {
		case p.accessErr != nil:
			done(p.accessErr)
			return
		case draft != p.ref && p.HasUnsavedChanges():
			done(errors.New("another draft of the wiki has text that is not saved"))
			return
		}
		p.OpenDraft(draft)
		if p.ref != draft || !p.canEdit() {
			done(errors.New("you may not edit that draft of the wiki"))
			return
		}
		p.docs.BringBack(u, done)
	})
	p.start()
	p.bringWaiting()
}

// bringWaiting brings back one text after the other: each may need another draft.
func (p *Page) bringWaiting() {
	if !p.accessIn || p.bringing || len(p.waiting) == 0 {
		return
	}
	next := p.waiting[0]
	p.waiting, p.bringing = p.waiting[1:], true
	next()
}

// Draft is the draft shown, "" for the published pages.
func (p *Page) Draft() files.Ref { return p.ref }

// openHome opens the wiki's front page, if it has one, without giving it an
// address of its own.
func (p *Page) openHome() {
	ref := p.ref
	p.wiki.LoadPages(ref, func([]wikifs.Page, error) {
		if p.ref != ref || p.active != "" || p.missing != nil || p.opening.path != "" {
			return
		}
		if home, ok := p.wiki.FolderPageAt("/", ref); ok {
			p.atPath, p.atAnchor, p.newRef = home, "", false
			p.openPath(home, "")
		}
	})
}

// OpenHome goes to the wiki's front page, in the draft shown if there is one.
func (p *Page) OpenHome() {
	p.start()
	p.uncover()
	p.openHrefFrom("", "/")
}

// openPath opens a page in a tab, at a heading when anchor names one.
func (p *Page) openPath(pagePath, anchor string) {
	p.leavePage()
	p.returning = false
	p.show(pagePath, anchor)
}

func (p *Page) show(pagePath, anchor string) {
	p.missing = nil
	if p.docs.EditorAt(pagePath) == nil {
		p.opening = opening{pagePath, anchor}
		p.reading[pagePath], p.wanted = true, pagePath
		p.docs.OpenPath(pagePath)
		return
	}
	p.wanted = pagePath
	p.docs.OpenPath(pagePath)
	p.scrollTo(anchor)
	p.addressChanged(pagePath, anchor)
	p.sync()
}

// activeChanged follows the tab in front.
func (p *Page) activeChanged(pagePath string) {
	if late := p.reading[pagePath]; late {
		delete(p.reading, pagePath)
		if pagePath != p.wanted && p.docs.EditorAt(p.wanted) != nil {
			p.docs.OpenPath(p.wanted) // it was asked for later, and came first
			return
		}
	}
	p.leavePage()
	p.active, p.revealed = pagePath, false
	p.markRow()
	ed := p.docs.EditorAt(pagePath)
	p.bar.follow(ed, p.schema)
	if ed != nil {
		p.missing = nil
		anchor := ""
		if p.opening.path == pagePath {
			anchor = p.opening.anchor
			p.opening = opening{}
		}
		p.scrollTo(anchor)
		p.addressChanged(pagePath, anchor)
		p.goToSuggestion()
		p.lookAgain(pagePath)
	}
	p.sync()
}

// openFailed takes a page that could not be opened.
func (p *Page) openFailed(pagePath string, err error) bool {
	p.opening = opening{}
	delete(p.reading, pagePath)
	if errors.Is(err, fs.ErrNotExist) {
		p.showMissing(pagePath)
		return true
	}
	p.missing = &notice{severity: inputs.NoticeError, text: "This page could not be opened: " + plain(err),
		actions: []noticeAction{{"Try again", func() { p.openPath(pagePath, "") }}}}
	p.sync()
	return true
}

// showMissing says that nothing is at pagePath, and offers what to do.
func (p *Page) showMissing(pagePath string) {
	where := "among the published pages"
	if p.ref != "" {
		where = "in the draft “" + p.draftName(p.ref) + "”"
	}
	if wikifs.IsDataFile(pagePath) || wikifs.IsAttachment(pagePath) {
		p.missing = &notice{severity: inputs.NoticeWarning, text: "There is no file at " + pagePath + " " + where + "."}
		p.sync()
		return
	}
	n := &notice{severity: inputs.NoticeWarning, text: "There is no page at " + wikifs.CleanURL(wikifs.Slug(pagePath)) + " " + where + "."}
	n.actions = append(n.actions, noticeAction{"Find a page", func() { p.openFind(lastWords(pagePath)) }})
	if p.canEdit() {
		n.actions = append(n.actions, noticeAction{"Create it", func() {
			dir := path.Dir(pagePath)
			if isFolderPage(pagePath) && dir != "/" {
				p.openNew(path.Dir(dir), lastWords(pagePath), true)
				return
			}
			if wikifs.IsDeck(pagePath) {
				p.openNewDeck(dir, lastWords(pagePath))
				return
			}
			p.openNew(dir, lastWords(pagePath), false)
		}})
	} else if p.access.Edit {
		n.actions = append(n.actions, noticeAction{"Create it in a draft", p.openEdit})
	}
	if p.active == "" {
		n.actions = append(n.actions, noticeAction{"Open the front page", p.OpenHome})
	}
	p.missing = n
	p.sync()
	p.sayDeleted(pagePath)
}

// sayDeleted says, in the place of what the page says now, that the draft shown deletes
// the published page at pagePath, and offers it back; or, for a page that only moved, leads
// to it. A link can leave the folder of the language out of the path. It does nothing for
// another path, and when the person went elsewhere before the answer.
func (p *Page) sayDeleted(pagePath string) {
	ref, view, active, said := p.ref, p.view, p.active, p.missing
	if !p.canEdit() {
		return
	}
	here := func() bool { return p.view == view && p.active == active && p.missing == said }
	p.wiki.LoadPages("", func(pages []wikifs.Page, err error) {
		in := path.Join(p.wiki.HomeFolder(), pagePath)
		at := slices.IndexFunc(pages, func(pg wikifs.Page) bool { return pg.Path == pagePath || pg.Path == in })
		if err != nil || at < 0 || !here() {
			return
		}
		p.wiki.DraftDetail(ref, func(d wikifs.DraftDetail, err error) {
			i := slices.IndexFunc(d.Changes, func(c wikifs.DraftChange) bool {
				return c.Status == "D" && c.Path == pages[at].Path
			})
			if err != nil || i < 0 || !here() {
				return
			}
			name := "“" + pages[at].Title + "”"
			p.missing = &notice{severity: inputs.NoticeInfo}
			if to := slices.IndexFunc(d.Changes, func(c wikifs.DraftChange) bool {
				return c.Status == "A" && c.Version != "" && c.Version == d.Changes[i].OldVersion
			}); to >= 0 { // the same text at another path
				p.missing.text = name + " has moved in this draft. Readers have it here until the draft is published."
				p.missing.actions = []noticeAction{{"Open it", func() { p.openPath(d.Changes[to].Path, "") }}}
			} else {
				p.missing.text = name + " is deleted in this draft. Readers have it until the draft is published."
				p.missing.actions = []noticeAction{{"Restore", p.restoreDeleted(ref, d.Changes[i], name)}}
			}
			if p.active == "" {
				p.missing.actions = append(p.missing.actions, noticeAction{"Open the front page", p.OpenHome})
			}
			p.sync()
		})
	})
}

// restoreDeleted brings the page called name back, which the draft deletes, and opens it. One that
// somebody else brought back meanwhile is only opened.
func (p *Page) restoreDeleted(ref files.Ref, deleted wikifs.DraftChange, name string) func() {
	busy := false
	return func() {
		show := func() { p.openPath(deleted.Path, "") }
		switch {
		case busy:
		case slices.ContainsFunc(p.pages(), func(pg wikifs.Page) bool { return pg.Path == deleted.Path }):
			show()
		default:
			busy = true
			p.sendRevert(ref, deleted, name+" is back", func(back bool) {
				if busy = false; back && p.ref == ref {
					show()
				}
			})
		}
	}
}

func isFolderPage(pagePath string) bool {
	return wikifs.IsFolderPage(pagePath)
}

// lastWords guesses a title from a path: "/guides/set-up.md" is "Set up".
func lastWords(pagePath string) string {
	s := strings.TrimSuffix(path.Base(pagePath), wikifs.Ext(pagePath))
	if isFolderPage(pagePath) {
		s = path.Base(path.Dir(pagePath))
	}
	s = strings.TrimSpace(strings.ReplaceAll(s, "-", " "))
	if s == "" || s == "/" {
		return ""
	}
	r := []rune(s)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

// explorerPressed notes the page of the explorer row that is pressed: a file, or a
// folder's own page. The explorer opens and closes the folder itself, on the press,
// which can put another row under the pointer before the click is done. A click that
// selects several rows opens none, nor does one on a caret that only folds.
func (p *Page) explorerPressed(ev *core.MouseEvent) {
	p.pressed = ""
	fe := p.docs.Explorer()
	i, rows := fe.RowAt(ev.Pos), fe.VisibleNodes()
	if ev.Button != core.MouseButtonLeft || ev.Modifiers != 0 || i < 0 || i >= len(rows) ||
		fe.CaretFolds && fe.CaretAt(ev.Pos) != nil {
		return
	}
	if e, ok := fe.EntryForNode(rows[i]); ok {
		p.pressed, _ = p.wiki.RowPage(e, p.ref)
	}
}

// explorerClicked opens the page of the row that was pressed.
func (p *Page) explorerClicked(*core.MouseEvent) {
	if page := p.pressed; page != "" {
		p.pressed = ""
		p.openPath(page, "")
	}
}

// configureExplorer replaces the explorer's editing commands, which know files
// and not pages.
func (p *Page) configureExplorer(fe *files.FileExplorer) {
	fe.OnNewFileRequested = func(parent string) bool {
		p.openNew(parent, "", false)
		return true
	}
	fe.OnNewFolder = nil // the New page dialog makes folders too
	if b, ok := core.FindByID(p.docs, "files-explorer-new-file").(*inputs.Button); ok {
		b.SetTooltip("New page")
	}
	fe.IconFor = rowIcon
	fe.OnRename = p.renameEntry
	fe.OnMove = p.moveEntries
	fe.OnDelete = p.deleteEntries
	fe.DeleteQuestion, fe.DeleteWarnings = p.deleteQuestion, p.deleteWarnings
	if p.opts.ConfigureExplorer != nil {
		p.opts.ConfigureExplorer(fe)
	}
}

// followLink opens a link followed in the page at from: another page in a tab,
// anything else in the browser. App addresses and headings of the same page
// are the editor's own business.
func (p *Page) followLink(from string, target core.LinkTarget) {
	switch target.Kind {
	case core.LinkExternal:
		if err := browser.OpenURL(target.Href); err != nil {
			p.opts.Notify.Error("link:"+target.Href, "The link could not be opened: "+err.Error())
		}
	case core.LinkInternal:
		p.openHrefFrom(from, target.Href)
	case core.LinkApp:
		if solo, ok := p.nav.(*soloRouter); ok { // else the application's router opens it
			solo.visit(target.Href)
		}
	}
}

// OpenHref opens the page an internal link names, written from the root: a
// clean URL, a slug or a path, with a heading after "#". Before that "?draft=<id>" names
// the draft to open it in; it asks about unsaved text first. In a wiki of several
// repositories the link to a page of any but the first begins with the repository's
// name, as the wiki's own tools and search write it.
func (p *Page) OpenHref(href string) {
	p.start()
	if p.openInRepo(href) {
		return
	}
	p.uncover()
	if pl := parsePlace(href, false); pl.ref != "" {
		if p.draftRow(pl.ref) == nil {
			p.created[pl.ref] = true // newer than the list, until that is read
			p.loadDrafts()
		}
		p.follow(pl)
		return
	}
	p.openHrefFrom("", href)
}

// openHrefFrom opens the page a link leads to when it is written in the page at from,
// "" for the front page. A data file opens for who may edit it, and is downloaded for
// others; an attachment is downloaded for everybody.
func (p *Page) openHrefFrom(from, href string) {
	if wikifs.IsAttachmentLink(href) || wikifs.IsDataLink(href) && !p.canEdit() {
		p.fetch(from, href, func() { p.openLinked(from, href) }, nil)
		return
	}
	p.openLinked(from, href)
}

// openLinked opens what a link leads to in a tab.
func (p *Page) openLinked(from, href string) {
	ref := p.ref
	p.wiki.LoadPages(ref, func(pages []wikifs.Page, err error) {
		if p.ref != ref {
			return
		}
		if from == "" {
			from = p.frontPage()
		}
		anchor := wikifs.AnchorFromHref(href)
		if err != nil {
			p.openPath(guessPath(from, href), anchor)
			return
		}
		p.resolve(from, href, pages, func(pagePath string, err error) {
			var moved *wikifs.ElsewhereError
			switch {
			case err == nil:
				p.openPath(pagePath, anchor)
			case errors.As(err, &moved):
				p.visit(moved.Address)
			case errors.Is(err, fs.ErrNotExist):
				p.showMissing(guessPath(from, href))
			default: // reading it says what is wrong
				p.openPath(guessPath(from, href), anchor)
			}
		})
	})
}

// Update runs what background work left for the UI goroutine.
func (p *Page) Update() {
	p.closed = false // it is on the screen, perhaps again
	p.start()
	p.poll()
}

func (p *Page) poll() {
	if p.wiki == nil {
		return
	}
	p.mu.Lock()
	q := p.posted
	p.posted = nil
	p.mu.Unlock()
	for _, fn := range q {
		fn()
	}
	p.wiki.Poll()
	p.pollRepos()
	p.lookUpMe()
	if n, c := p.docs.Narrow(), p.docs.HasComments(); p.bar != nil && (n != p.bar.narrow || c != p.bar.comments) {
		if p.bar.comments = c; n != p.bar.narrow {
			p.bar.arrange(n)
		}
		p.sync()
	}
	// A folder that opens can bring the row of the page in front into view. A row
	// somebody has gone to with the keyboard stays theirs.
	if fe := p.docs.Explorer(); fe != nil {
		if n := len(fe.VisibleNodes()); n != p.rowsSeen {
			p.rowsSeen = n
			if len(fe.SelectedNodes()) == 0 {
				p.markRow()
			}
		}
	}
	p.reveal()
	if p.ref != "" && p.bar != nil && p.bar.pill.Errors() != p.errorsShown {
		p.sync() // errorsText
	}
	now := time.Now()
	var due []func()
	p.timers = slices.DeleteFunc(p.timers, func(t timer) bool {
		if now.Sub(t.start) < t.wait {
			return false
		}
		due = append(due, t.fn)
		return true
	})
	for _, fn := range due {
		fn()
	}
	if p.settled != nil && len(p.saving) == 0 && !p.docs.ReviewStatus().Busy {
		fn := p.settled
		p.settled = nil
		fn()
	}
	// An open dialog has no parent to lay it out again, and does so itself only
	// when its height changes: rows that arrive in a list of fixed height would
	// stay without a place.
	for _, d := range p.modals {
		if d.IsOpen() {
			d.Update() // first, since it finds a new height by the last layout
			d.Layout(d.Bounds())
		}
	}
}

// post queues fn for the next frame. Safe from any goroutine.
func (p *Page) post(fn func()) {
	p.mu.Lock()
	p.posted = append(p.posted, fn)
	p.mu.Unlock()
}

// after runs fn on the UI goroutine once d has passed.
func (p *Page) after(d time.Duration, fn func()) {
	p.timers = append(p.timers, timer{start: time.Now(), wait: d, fn: fn})
}
