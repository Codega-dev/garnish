package pages

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/chatprofiles"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/omniblocks"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	"example.com/garnish/wikipage"
	"example.com/garnish/wikipage/wikihost"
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
type Wiki struct {
	*core.BaseWidget
	page *wikipage.Page
	reg  *catalog.Registry
	// openTicket raises a ticket the chat links to; the main page sets it.
	openTicket func(id, kind string)

	host *wikihost.Host // from Wire on
}

// newWikiPage is the wiki client as wiki.glimmer.go declares it.
func newWikiPage() *wikipage.Page { return wikipage.New(wikipage.Options{}) }

// NewWiki builds the Wiki page, not yet bound to a server.
func NewWiki() *Wiki {
	w := &Wiki{BaseWidget: core.NewBaseWidget("wiki")}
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
	o := wikipage.Options{Notify: notifyFn, ChatPanel: w.chatPanel, ServedView: w.servedView}
	if router != nil {
		o.Routes = &wikipage.Routes{Prefix: "wiki", Router: router, Raise: raise}
	}
	w.page.SetOptions(o)
	w.host = wikihost.Wire(w.page, client, wikihost.Options{Notify: notifyFn})
	w.AddUnmountCancel(w.host.Close)
}

// Retarget binds the page to client's server and token, after a project switch, a
// sign-in or a sign-out. The same person on the same server keeps every tab;
// anyone or anywhere else starts afresh, so the main page calls Leave first.
func (w *Wiki) Retarget(client *gql.Client) { w.host.Retarget(client) }

// Update runs what the host has for the UI goroutine.
func (w *Wiki) Update() {
	if w.host != nil {
		w.host.Update()
	}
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
