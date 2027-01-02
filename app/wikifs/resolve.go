package wikifs

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// linkKey is a link as it is written in the page at from.
type linkKey struct{ from, href string }

// ElsewhereError is the answer to a link that the wiki's redirects lead out of the pages
// at hand: Address is an address of the application, such as "#/runbooks/night/".
type ElsewhereError struct{ Address string }

func (e *ElsewhereError) Error() string { return "wikifs: the page is at " + e.Address }

// linkAnswer is where a link leads: path, moved (an address of the application), or
// dead when nowhere. While waiting is not nil the server is being asked.
type linkAnswer struct {
	path    string
	moved   string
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
	return a.path, a.moved == ""
}

// ResolveLink asks the server which page a link leads to when it is written in the
// page at from (wiki.page with link). The server knows what a list of pages does
// not: a language's folders and file names. One link is asked about once until the
// pages at ref change. A heading in href is ignored.
//
// **On a link that leads to no page:** fs.ErrNotExist.
// **On one that leads to a page elsewhere in the application:** a *ElsewhereError.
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
			Path  string `json:"path"`
			Moved string `json:"moved"`
		}
		req := map[string]any{"link": key.href, "from": strings.TrimPrefix(key.from, "/"), "draft": string(ref)}
		err := w.call(c, "page", req, &out)
		moved := err == nil && strings.HasPrefix(out.Moved, "#/")
		if err == nil && !moved && !isPagePath(out.Path) && !IsDataFile(out.Path) {
			err = errors.New("wiki.page: the answer to a link names no page or data file")
		}
		w.enqueue(func() {
			w.mu.Lock()
			if c.epoch != w.conn.epoch {
				err = ErrServerSwitched
			}
			waiting := a.waiting
			a.waiting, a.dead = nil, errors.Is(err, fs.ErrNotExist)
			if err == nil && moved {
				a.moved = out.Moved
			} else if err == nil {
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
	if err == nil && a.moved != "" {
		err = &ElsewhereError{a.moved}
	}
	for _, done := range waiting {
		done(a.path, err)
	}
}
