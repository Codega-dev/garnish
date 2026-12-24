package pages

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/action"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// savedViewsTable is the list field of omni's SavedViews table.
const savedViewsTable = "savedViews"

// savedViewsEmpty is the line shown when the group has no saved view.
const savedViewsEmpty = "No saved views yet. Ask an AI client connected to omni to write one: " +
	"a saved view is a .glimmer.go file published with mutate createSavedViews " +
	"(the omni://docs/saved-views guide describes the format)."

// savedViewsReg is the registry a saved view parses and mounts against: the
// glimmer catalog plus garnish project widgets and nothing else. It never
// gets the staging slots views.RegisterStagedHosts adds (Evidence, BeforeAfter,
// LiveWidget) — those belong to ticket hosts — so a saved view naming one is
// rejected with a reason.
func savedViewsReg() *catalog.Registry {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	return reg
}

// savedViewsScope binds a saved view's sealed scope: the bare "refresh"
// command and nothing else. It deliberately installs no proxy fallback,
// which would forward dotted ids to plugin handlers — a saved view is
// written by anyone in a group, so a button must not be able to invoke a
// handler as the viewer. Every other command id is a no-op.
func (p *SavedViewsPage) savedViewsScope(refresh func()) *views.Scope {
	cmds := p.commands
	if cmds == nil {
		cmds = viewCommands(p)
	}
	scope := views.NewScope(cmds, p.view)
	scope.Bind("refresh", func([]any) {
		if refresh != nil {
			refresh()
		}
	})
	return scope
}

// SavedViewsPage is the Views tab of the Data destination: the group's saved
// views listed (title, name, updated — never the source) beside a GlimmerView
// that mounts the selected one. Layout is authored in saved_views.glimmer.go;
// this file supplies the list binding, the one-row source fetch and the mount.
//
// **invariant:** nothing is fetched until the page first appears (OnAppear),
// and the list never selects the source column; selecting a row fetches that
// one row's source.
// **invariant:** a saved view gains no power from being opened — it runs with
// the viewer's token, mounts under savedViewsScope (bare refresh only,
// never the plugin proxy), parses against savedViewsReg (no staging slots),
// and the page installs no Mutator, so a view cannot change a row.
// **invariant:** a source that fails to fetch or parse shows its reasons
// through the view's notice and mounts nothing.
type SavedViewsPage struct {
	*core.BaseWidget

	// endpoint reports the GraphQL URL and data token; tests replace it.
	endpoint func() (url, token string)
	// async runs blocking work off the UI thread; tests run it inline.
	async func(func())
	// post hands fn to the UI thread (enqueue, drained in OnUpdate); tests run it inline.
	post func(func())
	// watch starts the live-update subscription for the list.
	watch bool
	// rowKey overrides how a tree row maps to its server id; nil asks the tree.
	rowKey func(*inputs.TreeNode) string

	tree  *inputs.Tree
	list  *inputs.Container
	empty *inputs.Label
	view  *cards.GlimmerView
	reg   *catalog.Registry
	// commands is the application action registry a mounted view's scope
	// seals onto. Nil (tests, standalone embeds) resolves through the
	// MainPage ancestor or falls back to a private registry.
	commands *action.Registry
	// viewScope is the mounted view's sealed command scope, rebuilt on
	// every mount and closed on replace so unmounting the view removes
	// its handlers from the registry.
	viewScope *views.Scope

	loaded  bool
	src     *gqlsource.Source
	stop    context.CancelFunc
	mu      sync.Mutex
	pending []func()
	// seq numbers selections so a slow fetch never overwrites a newer one.
	seq int
}

// NewSavedViewsPage builds the Views tab and wires its first-appear load.
func NewSavedViewsPage() *SavedViewsPage {
	p := &SavedViewsPage{
		BaseWidget: core.NewBaseWidget("saved-views"),
		endpoint: func() (string, string) {
			cfg := appsettings.Load()
			return cfg.ServerURL, cfg.DataToken()
		},
		async: func(f func()) { go f() },
		watch: true,
		reg:   savedViewsReg(),
	}
	p.post = p.enqueue
	p.Hints.StretchH, p.Hints.StretchV = 1, 1
	p.Build()
	p.Wire()
	return p
}

// Wire looks up the authored widgets and defers the first load to the first
// time the page is shown.
func (p *SavedViewsPage) Wire() {
	p.tree, _ = core.FindByID(p, "saved-views-tree").(*inputs.Tree)
	p.list, _ = core.FindByID(p, "saved-views-list").(*inputs.Container)
	p.empty, _ = core.FindByID(p, "saved-views-empty").(*inputs.Label)
	p.view, _ = core.FindByID(p, "saved-views-view").(*cards.GlimmerView)
	if p.tree != nil {
		p.tree.SetColumns([]inputs.TreeColumn{
			{Title: "Title", Resizable: true},
			{Title: "Name", Resizable: true},
			{Title: "Updated", Resizable: true},
		})
		p.tree.SubscribeSelectionChanged(func(n *inputs.TreeNode) { p.selectNode(n) })
	}
	p.OnUpdate = p.drain
	p.OnAppear = func() {
		if p.loaded {
			return
		}
		p.load()
	}
	// conformance:ignore hand-wiring -- appsettings key-change is a non-widget event source; no wire can express it
	p.AddUnmountCancel(appsettings.SubscribeKeyChanged(func() {
		p.post(p.loadAfterKeyChange)
	}))
}

// loadAfterKeyChange retries a load that has not succeeded yet once a key is
// saved.
func (p *SavedViewsPage) loadAfterKeyChange() {
	if p.loaded {
		return
	}
	p.load()
}

// load binds the list. The columns are title, name and updated only: source
// is fetched per selected row, never for the whole list.
func (p *SavedViewsPage) load() {
	if p.tree == nil {
		p.loaded = false
		return
	}
	url, token := p.endpoint()
	if strings.TrimSpace(token) == "" {
		p.loaded = false
		p.say("Sign in to see saved views.")
		p.showList()
		return
	}
	p.loaded = true
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
	p.say("")
	cols := []string{"title", "name", "updatedAt"}
	bindings := make([]models.ColumnBinding, len(cols))
	for i, c := range cols {
		bindings[i] = models.ColumnBinding{Field: c}
	}
	ds := models.Dataset{
		Name:    "savedViews",
		Target:  "saved-views-tree",
		Op:      ops.TableQuery{Field: savedViewsTable},
		Columns: bindings,
	}
	src := gqlsource.NewFromDataset(url, token, ds, gqlsource.FieldsFromColumns(p.tree.Columns(), ds.Fields()))
	src.SetAPIKeyFn(func() string {
		_, t := p.endpoint()
		return t
	})
	src.SetAuthFailFn(func() {
		p.post(func() { p.loaded = false })
		authstate.Fail()
	})
	p.src = src
	p.tree.SetSource(src)
	p.tree.SetVisible(true)
	p.showList()
	binding := databinding.Bind(databinding.Config{Source: src})
	p.tree.SubscribeReload(binding.Refresh)
	p.tree.SubscribeUpdate(binding.Poll)
	src.Activate()
	if p.watch {
		ctx, cancel := context.WithCancel(context.Background())
		p.stop = cancel
		go src.Watch(ctx)
	}
}

// say shows the empty-state line (or a sign-in line); "" hides it.
func (p *SavedViewsPage) say(msg string) {
	if p.empty == nil {
		return
	}
	p.empty.SetText(msg)
	p.empty.Base().SetVisible(strings.TrimSpace(msg) != "")
}

// showList reveals the list once it has content (a sign-in line or a bound
// tree); it stays hidden until the page first loads.
func (p *SavedViewsPage) showList() {
	if p.list != nil {
		p.list.Base().SetVisible(true)
	}
}

// selectNode fetches the chosen row's source and mounts it.
func (p *SavedViewsPage) selectNode(n *inputs.TreeNode) {
	if n == nil {
		return
	}
	id := p.rowID(n)
	if id == "" {
		return
	}
	p.seq++
	seq := p.seq
	p.async(func() {
		src, err := p.fetchSource(id)
		p.post(func() {
			if seq != p.seq {
				return
			}
			if err != nil {
				p.showReasons([]string{"Couldn't load this view: " + err.Error()})
				return
			}
			p.Mount(src)
		})
	})
}

func (p *SavedViewsPage) rowID(n *inputs.TreeNode) string {
	if p.rowKey != nil {
		return p.rowKey(n)
	}
	return string(p.tree.RowKeyOf(n))
}

// fetchSource reads one saved view's source with the viewer's token.
func (p *SavedViewsPage) fetchSource(id string) (string, error) {
	url, token := p.endpoint()
	idLit, _ := json.Marshal(id)
	q := fmt.Sprintf("query One { %s(filter: {id: {eq: %s}}, limit: 1) { source } }", savedViewsTable, idLit)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	raw, err := gql.New(url, token).Execute(ctx, q, nil)
	if err != nil {
		return "", err
	}
	var resp map[string][]struct {
		Source string `json:"source"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", err
	}
	rows := resp[savedViewsTable]
	if len(rows) == 0 {
		return "", fmt.Errorf("the view is no longer available")
	}
	return rows[0].Source, nil
}

// Mount parses source and mounts it, or shows why it cannot. Parsing never
// executes the source; a rejected source mounts nothing.
func (p *SavedViewsPage) Mount(source string) {
	if p.view == nil {
		return
	}
	doc, reasons := views.DocFromGoSource("saved_view.glimmer.go", []byte(source), p.reg)
	if len(reasons) > 0 {
		p.showReasons(reasons)
		return
	}
	p.view.SetNotice("")
	if p.viewScope != nil {
		p.viewScope.Close()
	}
	p.viewScope = p.savedViewsScope(p.view.Refresh)
	p.view.SetViewDoc(doc, p.reg, p.viewScope)
}

// showReasons clears the mounted view and tells the author what to fix.
func (p *SavedViewsPage) showReasons(reasons []string) {
	if p.viewScope != nil {
		p.viewScope.Close()
		p.viewScope = nil
	}
	p.view.SetViewDoc(nil, p.reg, nil)
	p.view.SetNotice("This view can't be shown:\n" + strings.Join(reasons, "\n"))
}

// enqueue queues fn for the UI goroutine.
func (p *SavedViewsPage) enqueue(fn func()) {
	p.mu.Lock()
	p.pending = append(p.pending, fn)
	p.mu.Unlock()
}

// drain runs queued results on the UI goroutine.
func (p *SavedViewsPage) drain() {
	p.mu.Lock()
	q := p.pending
	p.pending = nil
	p.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}
