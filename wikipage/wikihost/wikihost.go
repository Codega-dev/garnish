package wikihost

import (
	"context"
	"errors"
	"sync"
	"time"

	"example.com/garnish/app/collab/gqlrelay"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/viewer"
	"example.com/garnish/wikipage"
)

// Host binds one page. Its methods run on the UI goroutine.
//
// **invariant:** posted is the only state another goroutine touches.
type Host struct {
	page *wikipage.Page
	opts Options

	bound wikipage.Binding // what the page has
	want  server           // what it should have
	asked server           // whom the lookup under way is about

	ctx    context.Context // ends with Close
	stop   context.CancelFunc
	mu     sync.Mutex
	posted []func()
}

// Options are what an application may add. Every field is optional.
type Options struct {
	// Notify shows the host's messages.
	Notify notify.Func
	// Refused runs when the server takes the token no more: it is over, or was
	// revoked. The application forgets it, has the person sign in, and gives the
	// host the next one with Retarget. The tabs stay for them.
	Refused func()
}

// server is a server and the token for it.
type server struct{ endpoint, token string }

// AskAgain is how long after a failed lookup of the person it is tried again. A
// variable for tests.
var AskAgain = 5 * time.Second

// Wire binds page, whose options are set and which is not wired yet, to client's
// server. The page is shown the server at once, and is told who the person is when
// the server has said so.
func Wire(page *wikipage.Page, client *gql.Client, o Options) *Host {
	h := &Host{page: page, opts: o, want: server{client.Endpoint, client.APIKey}}
	h.ctx, h.stop = context.WithCancel(context.Background())
	h.bound = h.binding(wikipage.Viewer{})
	page.Refused().Subscribe(func(struct{}) { h.identify() })
	page.Wire(h.bound)
	h.identify()
	return h
}

// Close ends what the host has under way.
func (h *Host) Close() { h.stop() }

// Bound is the binding the page has.
func (h *Host) Bound() wikipage.Binding { return h.bound }

// Retarget binds the page to client's server and token, after a sign-in, a sign-out
// or a change of server. The same person on the same server keeps every tab; anyone
// or anywhere else starts afresh, so the application calls the page's Leave first.
func (h *Host) Retarget(client *gql.Client) {
	next := server{client.Endpoint, client.APIKey}
	if next == h.want {
		return
	}
	h.want = next
	switch {
	case next.token == "":
		h.bound.Token = ""
		h.page.Retarget(h.bound)
	case next.endpoint != h.bound.Endpoint || h.bound.Viewer.ID == "":
		h.rebind(wikipage.Viewer{})
		h.identify()
	default:
		// Another token for this server. Who it is decides whether the tabs stay.
		h.identify()
	}
}

func (h *Host) binding(v wikipage.Viewer) wikipage.Binding {
	client := gql.New(h.want.endpoint, h.want.token)
	return wikipage.Binding{Endpoint: h.want.endpoint, Token: h.want.token, Viewer: v,
		Relay: &gqlrelay.Relay{Exec: client, Endpoint: h.want.endpoint, APIKey: h.want.token}}
}

func (h *Host) rebind(v wikipage.Viewer) {
	h.bound = h.binding(v)
	h.page.Retarget(h.bound)
}

// identify asks the server who the token is, until it says.
func (h *Host) identify() {
	who := h.want
	if who.token == "" || who == h.asked {
		return
	}
	h.asked = who
	go func() {
		ctx, cancel := context.WithTimeout(h.ctx, 30*time.Second)
		defer cancel()
		id, err := viewer.ID(ctx, gql.New(who.endpoint, who.token))
		var refused gql.AuthError
		again := err != nil && !errors.Is(err, viewer.ErrNoViewer) && !errors.As(err, &refused)
		if again {
			select {
			case <-h.ctx.Done():
			case <-time.After(AskAgain):
			}
		}
		h.Post(func() {
			if h.asked == who {
				h.asked = server{}
			}
			if h.want != who || h.ctx.Err() != nil {
				return
			}
			v := wikipage.Viewer{ID: id}
			switch {
			case again:
				h.identify()
			case refused != "":
				if h.opts.Refused != nil {
					h.opts.Refused()
				}
			case h.bound.Token == who.token && h.bound.Viewer == v:
			case h.bound.Token == who.token && h.bound.Viewer.ID == "":
				h.bound.Viewer = v // the page has shown this server from the start
				h.page.SetViewer(v)
			default:
				if h.bound.Viewer != v && h.page.HasUnsavedChanges() {
					h.opts.Notify.Warning("wiki-person", "Text in the Wiki that somebody else had not saved was dropped when you signed in.")
				}
				h.rebind(v)
			}
		})
	}()
}

// Update runs what the lookup left for the UI goroutine. The application calls it
// each frame.
func (h *Host) Update() {
	h.mu.Lock()
	q := h.posted
	h.posted = nil
	h.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

// Post runs fn on the UI goroutine with the next Update. Safe from any goroutine.
func (h *Host) Post(fn func()) {
	h.mu.Lock()
	h.posted = append(h.posted, fn)
	h.mu.Unlock()
}
