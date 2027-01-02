package wikipage

import (
	"context"
	"encoding/json"
	"time"

	"example.com/garnish/app/server/gqlws"
	"example.com/garnish/app/wikifs"
)

// lostAfter is how long the connection may be gone before the bar says so: a
// short drop mends itself unseen.
const lostAfter = 3 * time.Second

// newsAfter is how long the event about a save made here may take. When it does
// not come, nobody else's will either.
var newsAfter = 5 * time.Second

// liveState is how hearing about changes by others is doing. Without it the page
// works as before and looks for changes itself: when a page comes to the front
// and after each save.
//
// **invariant:** on is true only while events are known to arrive or nothing yet
// says that they do not.
type liveState struct {
	refused bool // the server does not allow it, which is final until listen
	down    bool // no connection, for longer than a drop takes to mend
	was     bool // there has been one
	deaf    bool // connected, and the event about a save made here did not come
	heard   int  // events so far
}

func (l liveState) on() bool { return !l.refused && !l.down && !l.deaf }

func (l liveState) text() string {
	switch {
	case l.on():
		return ""
	case l.was && l.down && !l.refused:
		return "Connection lost, trying again"
	}
	return "Live updates are off: changes by others show when you open or save a page"
}

// listen follows the wiki's change events. An event that is missed while the
// connection is down is never sent again, so everything is read again when it
// is back. When the server refuses the subscription it is not asked again, until
// the page is bound to another server or person.
func (p *Page) listen() {
	if p.stopLive != nil {
		p.stopLive()
	}
	ctx, stop := context.WithCancel(context.Background())
	p.stopLive = stop
	p.live = liveState{}
	up := false
	// here runs fn on the UI goroutine, unless this connection was replaced.
	here := func(fn func()) {
		p.post(func() {
			if ctx.Err() == nil {
				fn()
			}
		})
	}
	// lost says so when the connection does not come in time.
	lost := func() {
		p.after(lostAfter, func() {
			if ctx.Err() == nil && !up && !p.live.down && !p.live.refused {
				p.live.down = true
				p.sync()
			}
		})
	}
	lost()
	url, token, doc := gqlws.Endpoint(p.bind.Endpoint), p.bind.Token, wikifs.ChangeSubscription
	if p.repoGroup() != "" {
		doc = wikifs.RepoChangeSubscription
	}
	go func() {
		err := gqlws.WatchChannel(ctx, url, token, doc,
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
					again := p.live.was || p.live.down
					up, p.live.down, p.live.was = true, false, true
					if again {
						p.refresh()
					}
					p.sync()
				})
			},
			func() { here(func() { up = false; lost() }) })
		if _, no := gqlws.Refusal(err); no {
			here(func() {
				p.live.refused = true
				p.sync()
			})
		}
	}()
}

// expectNews is called after a save made here, which the server announces like
// anybody's. heard is live.heard from before it was sent: the server announces a
// save first and answers it then, so its event is often here before the answer.
func (p *Page) expectNews(heard int) {
	if p.stopLive == nil || !p.live.on() || p.live.heard != heard {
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
	if c.Repo != p.repos.name {
		p.countSoon(c.Repo)
		return
	}
	p.wiki.ServerChanged(c)
	p.soonDrafts()
	p.tongues.changed(c.Draft)
	for _, heard := range p.servedPage.heard {
		heard()
	}
	if c.Draft != p.ref {
		return
	}
	p.loadPages()
	clear(p.langs) // a source that changed makes its translations older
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
