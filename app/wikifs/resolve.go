package wikifs

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// linkKey is a link as it is written in the page at from.
type linkKey struct{ from, href string }

// linkAnswer is where a link leads: path, or dead when nowhere. While waiting is
// not nil the server is being asked.
type linkAnswer struct {
	path    string
	dead    bool
	waiting []func(string, error)
}

func keyOfLink(from, href string) linkKey { return linkKey{cleanPath(from), hrefPath(href)} }

// LinkTarget is what the server last said about a link (ResolveLink), without
// asking it: the page it leads to, "" when to none. known is false when it has not
// been asked since the pages at ref last changed.
func (w *WikiFS) LinkTarget(ref files.Ref, from, href string) (page string, known bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	st := w.trees[ref]
	if st == nil {
		return "", false
	}
	a := st.links[keyOfLink(from, href)]
	if a == nil || a.waiting != nil {
		return "", false
	}
	return a.path, true
}

// ResolveLink asks the server which page a link leads to when it is written in the
// page at from (wiki.page with link). The server knows what a list of pages does
// not: a language's folders and file names. One link is asked about once until the
// pages at ref change. A heading in href is ignored.
//
// **On a link that leads to no page:** fs.ErrNotExist.
func (w *WikiFS) ResolveLink(ref files.Ref, from, href string, done func(page string, err error)) {
	key := keyOfLink(from, href)
	w.mu.Lock()
	defer w.mu.Unlock()
	st := w.treeLocked(ref)
	if a := st.links[key]; a != nil {
		if a.waiting != nil {
			a.waiting = append(a.waiting, done)
			return
		}
		w.queue = append(w.queue, func() { a.tell([]func(string, error){done}, nil) })
		return
	}
	a := &linkAnswer{waiting: []func(string, error){done}}
	if st.links == nil {
		st.links = map[linkKey]*linkAnswer{}
	}
	st.links[key] = a
	c := w.conn
	go func() {
		var out struct {
			Path string `json:"path"`
		}
		req := map[string]any{"link": key.href, "from": strings.TrimPrefix(key.from, "/"), "draft": string(ref)}
		err := w.call(c, "page", req, &out)
		if err == nil && !isPagePath(out.Path) {
			err = errors.New("wiki.page: the answer to a link names no page")
		}
		w.enqueue(func() {
			w.mu.Lock()
			if c.epoch != w.conn.epoch {
				err = ErrServerSwitched
			}
			waiting := a.waiting
			a.waiting, a.dead = nil, errors.Is(err, fs.ErrNotExist)
			if err == nil {
				a.path = cleanPath(out.Path)
			} else if !a.dead && st.links[key] == a {
				delete(st.links, key) // not an answer: the next one asks again
			}
			w.mu.Unlock()
			a.tell(waiting, err)
		})
	}()
}

// tell hands the answer to those who wait for it.
func (a *linkAnswer) tell(waiting []func(string, error), err error) {
	if err == nil && a.dead {
		err = fs.ErrNotExist
	}
	for _, done := range waiting {
		done(a.path, err)
	}
}
