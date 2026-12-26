package pages

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/collab/gqlrelay"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/omniblocks"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/viewer"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"example.com/garnish/wikipage"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/nav"
)

// Wiki is garnish's Wiki page: the wiki client of package wikipage, plus what
// garnish gives it. That is the server and the person signed in, co-editing, a
// chat panel, the plugin's own screens drawn from their glimmer source, and
// addresses under "#/wiki". Signing stays off: garnish has no way to have the
// person sign in again for it.
//
// **invariant:** page is the page Build mounted; Wiki keeps no wiki state of its
// own.
// **invariant:** the page is bound to a person only when the server has said who
// the token is, never to a guess.
type Wiki struct {
	*core.BaseWidget
	page *wikipage.Page
	reg  *catalog.Registry
	// openTicket raises a ticket the chat links to; the main page sets it.
	openTicket func(id, kind string)
	notify     notify.Func

	bound wikipage.Binding // what the page has
	want  wikiServer       // what it should have

	ctx    context.Context // ends when the page is unmounted
	mu     sync.Mutex
	posted []func()
}

// wikiServer is a server and the token for it.
type wikiServer struct{ endpoint, token string }

// wikiAskAgain is how long after a failed lookup of the person it is tried again.
var wikiAskAgain = 5 * time.Second

// newWikiPage is the wiki client as wiki.glimmer.go declares it.
func newWikiPage() *wikipage.Page { return wikipage.New(wikipage.Options{}) }

// NewWiki builds the Wiki page, not yet bound to a server.
func NewWiki() *Wiki {
	ctx, stop := context.WithCancel(context.Background())
	w := &Wiki{BaseWidget: core.NewBaseWidget("wiki"), ctx: ctx}
	w.AddUnmountCancel(stop)
	w.Build()
	for _, c := range w.Children() {
		if p, ok := c.(*wikipage.Page); ok {
			w.page = p
		}
	}
	// Table fences in a page show live rather than as code; registering again is
	// harmless (MainPage does it too).
	omniblocks.Register()
	return w
}

// Wire gives the page garnish's services and binds it to client's server. router
// answers "#/wiki" addresses, and raise brings the page forward for one; without a
// router pages have no address.
func (w *Wiki) Wire(client *gql.Client, router *nav.Router, raise func(), notifyFn notify.Func) {
	w.notify = notifyFn
	o := wikipage.Options{Notify: notifyFn, ChatPanel: w.chatPanel, ServedView: w.servedView}
	if router != nil {
		o.Routes = &wikipage.Routes{Prefix: "wiki", Router: router, Raise: raise}
	}
	w.page.SetOptions(o)
	w.want = wikiServer{client.Endpoint, client.APIKey}
	w.bound = w.binding(wikipage.Viewer{})
	w.page.Wire(w.bound)
	w.identify()
}

// Retarget binds the page to client's server and token, after a project switch, a
// sign-in or a sign-out. The same person on the same server keeps every tab;
// anyone or anywhere else starts afresh, so the main page calls Leave first.
func (w *Wiki) Retarget(client *gql.Client) {
	next := wikiServer{client.Endpoint, client.APIKey}
	if next == w.want {
		return
	}
	w.want = next
	switch {
	case next.token == "":
		w.bound.Token = ""
		w.page.Retarget(w.bound)
	case next.endpoint != w.bound.Endpoint || w.bound.Viewer.ID == "":
		w.rebind(wikipage.Viewer{})
		w.identify()
	default:
		// Another token for this server. Who it is decides whether the tabs stay.
		w.identify()
	}
}

func (w *Wiki) binding(v wikipage.Viewer) wikipage.Binding {
	client := gql.New(w.want.endpoint, w.want.token)
	return wikipage.Binding{Endpoint: w.want.endpoint, Token: w.want.token, Viewer: v,
		Relay: &gqlrelay.Relay{Exec: client, Endpoint: w.want.endpoint, APIKey: w.want.token}}
}

func (w *Wiki) rebind(v wikipage.Viewer) {
	w.bound = w.binding(v)
	w.page.Retarget(w.bound)
}

// identify asks the server who the token is, until it says.
func (w *Wiki) identify() {
	who := w.want
	if who.token == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(w.ctx, 30*time.Second)
		defer cancel()
		id, err := viewer.ID(ctx, gql.New(who.endpoint, who.token))
		if err != nil && !errors.Is(err, viewer.ErrNoViewer) {
			select {
			case <-w.ctx.Done():
			case <-time.After(wikiAskAgain):
			}
		}
		w.post(func() {
			if w.want != who || w.ctx.Err() != nil {
				return
			}
			v := wikipage.Viewer{ID: id}
			switch {
			case err != nil && !errors.Is(err, viewer.ErrNoViewer):
				w.identify()
			case w.bound.Token == who.token && w.bound.Viewer.ID == "":
				w.bound.Viewer = v // the page has shown this server from the start
				w.page.SetViewer(v)
			default:
				if w.bound.Viewer != v && w.page.HasUnsavedChanges() {
					w.notify.Warning("wiki-person", "Text in the Wiki that somebody else had not saved was dropped when you signed in.")
				}
				w.rebind(v)
			}
		})
	}()
}

// Update runs what the lookup left for the UI goroutine.
func (w *Wiki) Update() {
	w.mu.Lock()
	q := w.posted
	w.posted = nil
	w.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

func (w *Wiki) post(fn func()) {
	w.mu.Lock()
	w.posted = append(w.posted, fn)
	w.mu.Unlock()
}

// chatPanel builds the "Ask the wiki" panel: the Wiki chat profile, whose tabs are
// kept under the scope "wiki".
func (w *Wiki) chatPanel() core.Widget {
	chat := cards.NewChatTabsPanel("wiki-chat")
	chat.SetProfile(chatprofiles.Wiki)
	chat.SubscribeTicketOpenRequested(func(id, kind string) {
		if w.openTicket != nil {
			w.openTicket(id, kind)
		}
	})
	chat.SetScope("wiki")
	chat.Start()
	return chat
}

// servedView draws one of the plugin's screens from its glimmer source with
// cards.GlimmerView. The buttons in it reach the commands given and nothing else. A
// configured plugin folder wins over what the plugin serves, as on the other
// pages, so a screen can be worked on where it lives.
func (w *Wiki) servedView(kind, source string, commands map[string]func()) (wikipage.ServedView, error) {
	name := kind + ".glimmer.go"
	if dir := pluginDir("wiki"); dir != "" {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		source = string(raw)
	}
	doc, reasons := docFromViewSource(name, []byte(source))
	if len(reasons) == 0 {
		reasons = views.ValidateDoc(doc)
	}
	if len(reasons) > 0 {
		return nil, errors.New(strings.Join(reasons, "; "))
	}
	if w.reg == nil {
		w.reg = catalog.New()
		projectwidgets.RegisterAll(w.reg)
	}
	v := cards.NewGlimmerView("wiki-" + kind + "-served")
	v.FitContent() // it stands in a dialog, which has the height of what is in it
	scope := views.NewScope(viewCommands(w), v)
	for id, run := range commands {
		scope.Bind(id, func([]any) { run() })
	}
	v.SetViewDoc(doc, w.reg, scope)
	v.AddUnmountCancel(scope.Close)
	return v, nil
}
