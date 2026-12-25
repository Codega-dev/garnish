package wikipage

import (
	"context"
	"encoding/json"
	"time"

	"example.com/garnish/app/server/gqlws"
	"example.com/garnish/app/wikifs"
)

const (
	// lostAfter is how long the connection may be gone before the bar says so: a
	// short drop mends itself unseen.
	lostAfter = 3 * time.Second
	// steadyAfter is how long a connection has to last to count. A server that
	// refuses the subscription closes it at once, and is asked again and again.
	steadyAfter = time.Second
	// newsAfter is how long the event about a save made here may take. When it
	// does not come, nobody else's will either.
	newsAfter = 5 * time.Second
)

// liveState is how hearing about changes by others is doing. Without it the page
// works as before and looks for changes itself: when a page comes to the front
// and after each save.
//
// **invariant:** on is true only while events are known to arrive or nothing yet
// says that they do not.
type liveState struct {
	down  bool // no connection that lasts
	was   bool // there has been one
	deaf  bool // connected, and the event about a save made here did not come
	heard int  // events so far
}

func (l liveState) on() bool { return !l.down && !l.deaf }

func (l liveState) text() string {
	switch {
	case l.on():
		return ""
	case l.was && l.down:
		return "Connection lost, trying again"
	}
	return "Live updates are off: changes by others show when you open or save a page"
}

// listen follows the wiki's change events. An event that is missed while the
// connection is down is never sent again, so everything is read again when it
// is back.
func (p *Page) listen() {
	if p.stopLive != nil {
		p.stopLive()
	}
	ctx, stop := context.WithCancel(context.Background())
	p.stopLive = stop
	p.live = liveState{}
	up, conns := false, 0
	// here runs fn on the UI goroutine, unless this connection was replaced.
	here := func(fn func()) {
		p.post(func() {
			if ctx.Err() == nil {
				fn()
			}
		})
	}
	// lost says so when the connection does not come back in time.
	lost := func() {
		at := conns
		p.after(lostAfter, func() {
			if ctx.Err() == nil && !p.live.down && (!up || at != conns && !p.live.was) {
				p.live.down = true
				p.sync()
			}
		})
	}
	lost()
	go gqlws.WatchPayload(ctx, gqlws.Endpoint(p.bind.Endpoint), p.bind.Token, wikifs.ChangeSubscription,
		func(raw json.RawMessage) {
			if c, ok := wikifs.DecodeChange(raw); ok {
				here(func() {
					p.live.heard++
					if p.live.deaf {
						p.live.deaf = false
						p.sync()
					}
					p.serverChanged(c)
				})
			}
		},
		func() {
			here(func() {
				up = true
				conns++
				this := conns
				p.after(steadyAfter, func() {
					if ctx.Err() != nil || !up || this != conns {
						return
					}
					again := p.live.was || p.live.down
					p.live.down, p.live.was = false, true
					if again {
						p.refresh()
					}
					p.sync()
				})
			})
		},
		func() {
			here(func() {
				up = false
				lost()
			})
		})
}

// expectNews is called after a save made here, which the server announces like
// anybody's.
func (p *Page) expectNews() {
	ctx, heard := p.stopLive, p.live.heard
	if ctx == nil || !p.live.on() {
		return
	}
	w := p.wiki
	p.after(newsAfter, func() {
		if p.wiki == w && p.live.on() && p.live.heard == heard {
			p.live.deaf = true
			p.checkOpen(p.docs.OpenPaths())
			p.sync()
		}
	})
}

// lookAgain checks a page that comes to the front for changes by others, when
// nothing else would tell of them.
func (p *Page) lookAgain(file string) {
	if !p.live.on() {
		p.checkPage(file, true)
	}
}

// serverChanged takes one change event.
func (p *Page) serverChanged(c wikifs.Change) {
	p.wiki.ServerChanged(c)
	p.soonDrafts()
	if c.Draft != p.ref {
		return
	}
	p.loadPages()
	paths := c.Paths
	if paths == nil {
		paths = p.docs.OpenPaths()
		clear(p.heads)
	}
	for _, file := range paths {
		delete(p.heads, file)
	}
	p.checkOpen(paths)
}
