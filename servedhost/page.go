package servedhost

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"time"

	"example.com/garnish/app/notify"
	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/clipboard"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
)

// Options say which page it is, and give what it needs of the application.
type Options struct {
	// Owner serves the page Kind: a plugin's name, or servedpage.Core.
	Owner, Kind string
	// Words is what pages may be made of.
	Words *servedpage.Vocabulary
	// Client is the connection as the person signed in, nil while nobody is.
	Client func() *gql.Client
	// Post runs a function on the UI's goroutine.
	Post func(func())
	// Notify shows a passing message.
	Notify notify.Func
	// Commands are the application's beside copy, message and save, such as open and close.
	Commands servedpage.Commands
	// Params and Slots are as in servedpage.Options. Lists that follow a parameter do so when
	// it changes in the map.
	Params map[string]any
	Slots  map[string]func(servedpage.Args) core.Widget
	// Subscribe has heard run after a message on a channel of the server, until stop, for the
	// lists that are asked again then (servedpage.List.On). heard has to run in the UI's
	// goroutine: hand it to Post where messages come in on another. Nil leaves such a list to
	// the person, and is a gap of the page.
	Subscribe func(channel string, heard func()) (stop func())
	// Fit has the page be as high as what is in it, for a part of a longer screen
	// (Sections). Without it the page fills its place.
	Fit bool
}

// callTimeout is as long as a handler may take that writes or builds something at once.
const callTimeout = 2 * time.Minute

// Page is a served page, empty until it is here. Where the owner has no such page, or it
// cannot be shown, the Page says so (servedpage.Open). Its shape is declared in
// page.glimmer.go.
//
// **invariant:** an answer to somebody who has signed out since shows nothing until they are
// signed in again with the same key, and is dropped for anybody else. One that comes once
// the Page is unmounted reaches no widget (servedpage.View), and what was typed after that
// call is sent.
type Page struct {
	*core.BaseWidget
	o    Options
	key  string // of the person whose page it is
	view *servedpage.View
	yes  func() // to the question that is open

	shown func()   // after an answer, nil for nobody: see Sections
	held  []func() // the answers that came while nobody was signed in, see resume

	ctx  context.Context // ends with the page
	stop context.CancelFunc
}

// New makes the page and asks its owner for it.
func New(id string, o Options) *Page {
	p := &Page{BaseWidget: core.NewBaseWidget(id), o: o}
	p.SetSelf(p)
	p.ctx, p.stop = context.WithCancel(context.Background())
	p.AddUnmountCancel(p.stop)
	p.OnUpdate = p.resume
	p.Build()
	if o.Fit {
		p.SetStretch(1, 0)
		core.FindByID(p, "served-page").Base().SetStretch(1, 0)
	}
	client := o.Client()
	if client == nil {
		return p
	}
	p.key = client.APIKey
	p.read()
	return p
}

// read asks the owner for the page.
func (p *Page) read() {
	servedpage.Open(p.o.Kind, servedpage.Options{Owner: p.o.Owner, Words: p.o.Words, Call: p.call,
		Commands: p.commands(), Params: p.o.Params, Slots: p.o.Slots, Confirm: p.ask,
		Subscribe: p.o.Subscribe, PickFile: PickFile(p, p.o.Post)}, p.show)
}

// View is the page once it is here, or what says that there is none, nil before.
func (p *Page) View() *servedpage.View { return p.view }

// Missing reports whether the owner answered and there is no page to show.
func (p *Page) Missing() bool { return p.view != nil && p.view.Missing() }

func (p *Page) show(view *servedpage.View) {
	if p.view != nil {
		p.view.Close()
	}
	p.view = view
	view.SetStretch(1, 1)
	if p.o.Fit {
		view.SetStretch(1, 0)
	}
	stamp(core.FindByID(p, "served-page").(*inputs.Container), view)
	if p.shown != nil {
		p.shown()
	}
}

// call is servedpage.Call as the person whose page it is.
func (p *Page) call(handler string, args map[string]any, done func(json.RawMessage, error)) {
	client := p.o.Client()
	if client == nil {
		p.held = append(p.held, func() { done(nil, errors.New("This was not sent, as you were signed out.")) })
		return
	}
	if client.APIKey != p.key {
		return
	}
	go func() {
		// Not p.ctx: what is sent as the page closes, such as what was typed last, is carried out.
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		raw, err := client.PluginCall(ctx, handler, args)
		p.o.Post(func() {
			if p.ctx.Err() != nil && (p.view == nil || p.Missing()) {
				return
			}
			if err != nil {
				err = errors.New(plain(err))
			}
			if now := p.o.Client(); now == nil {
				p.held = append(p.held, func() { done(raw, err) })
			} else if now.APIKey == p.key {
				done(raw, err)
			}
		})
	}()
}

// resume gives the page the answers that came while nobody was signed in, once the person is
// again: what they do next may wait for them. It drops them for anybody else.
func (p *Page) resume() {
	client := p.o.Client()
	if len(p.held) == 0 || client == nil {
		return
	}
	held := p.held
	p.held = nil
	for _, give := range held {
		if client.APIKey == p.key {
			give()
		}
	}
}

// plain is an error in the server's own words, without how it got here.
func plain(err error) string {
	var refused gql.AuthError
	var answered *gql.PluginStatusError
	switch {
	case errors.As(err, &refused):
		return "You may not do this, or you are signed in no more."
	case errors.As(err, &answered) && answered.Message != "":
		return answered.Message
	}
	return err.Error()
}

func (p *Page) commands() servedpage.Commands {
	out := servedpage.Commands{
		"save": p.save,
		// copy puts "text" on the clipboard.
		"copy": func(a servedpage.Args) {
			if err := clipboard.SetClipboard(a.Text("text")); err != nil {
				p.o.Notify.Error(p.topic(), "It could not be copied: "+err.Error())
				return
			}
			p.o.Notify.Success(p.topic(), "Copied.")
		},
		"message": func(a servedpage.Args) {
			if failed, _ := a["error"].(bool); failed {
				p.o.Notify.Error(p.topic(), a.Text("text"))
				return
			}
			p.o.Notify.Success(p.topic(), a.Text("text"))
		},
	}
	maps.Copy(out, p.o.Commands)
	return out
}

func (p *Page) topic() string { return p.o.Owner + "/" + p.o.Kind }

// --- the question before a command -------------------------------------------------------

func (p *Page) dialog() *dialogs.Dialog { return core.FindByID(p, "served-ask").(*dialogs.Dialog) }

func (p *Page) ask(q servedpage.Question, yes func()) {
	d := p.dialog()
	d.Title = q.Title
	core.FindByID(d, "served-ask-text").(*inputs.Label).SetText(q.Body)
	core.FindByID(d, "served-ask-ok").(*inputs.Button).SetText(cmp.Or(q.OK, "OK"))
	p.yes = yes
	d.OpenIn(p)
}

func (p *Page) agree() {
	yes := p.yes
	p.refuse()
	if yes != nil {
		yes()
	}
}

func (p *Page) refuse() {
	p.yes = nil
	p.dialog().Close()
}
