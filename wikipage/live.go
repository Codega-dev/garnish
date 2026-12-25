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

// listen follows the wiki's change events. An event that is missed while the
// connection is down is never sent again, so everything is read again when it
// is back.
func (p *Page) listen() {
	if p.stopLive != nil {
		p.stopLive()
	}
	ctx, stop := context.WithCancel(context.Background())
	p.stopLive = stop
	p.offline = false
	up, times := false, 0
	// here runs fn on the UI goroutine, unless this connection was replaced.
	here := func(fn func()) {
		p.post(func() {
			if ctx.Err() == nil {
				fn()
			}
		})
	}
	go gqlws.WatchPayload(ctx, gqlws.Endpoint(p.bind.Endpoint), p.bind.Token, wikifs.ChangeSubscription,
		func(raw json.RawMessage) {
			if c, ok := wikifs.DecodeChange(raw); ok {
				here(func() { p.serverChanged(c) })
			}
		},
		func() {
			here(func() {
				up, p.offline = true, false
				if times++; times > 1 {
					p.refresh()
				}
				p.sync()
			})
		},
		func() {
			here(func() {
				up = false
				p.after(lostAfter, func() {
					if ctx.Err() == nil && !up {
						p.offline = true
						p.sync()
					}
				})
			})
		})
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
