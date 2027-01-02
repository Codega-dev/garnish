package wikifs

import (
	"bytes"
	"io/fs"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// pageAnswer is what this package reads of wiki.page.
type pageAnswer struct {
	Title   string `json:"title"`
	Source  string `json:"source"`
	Version string `json:"version"`
	Head    string `json:"head"`
	Hidden  bool   `json:"hidden"`
}

// readPage reads the repo path p at ref, a page or a guide file.
func (w *WikiFS) readPage(c conn, ref files.Ref, p string) (pageAnswer, error) {
	if IsGuidePath(p) {
		return w.readGuide(c, ref, p)
	}
	var out pageAnswer
	err := w.call(c, "page", map[string]any{"path": p, "draft": string(ref)}, &out)
	return out, err
}

// ReadFile implements files.FS. It answers the page's whole source, byte for
// byte, and remembers its version as the base of the next write of it at ref.
// An answer overtaken by a newer read or write of the same page yields that
// newer content, so what the host holds always matches the remembered base.
func (w *WikiFS) ReadFile(p string, ref files.Ref, done func([]byte, error)) {
	key := pageKey{ref, cleanPath(p)}
	w.mu.Lock()
	c := w.conn
	w.seq++
	seq := w.seq
	w.mu.Unlock()
	go func() {
		pg, err := w.readPage(c, ref, strings.TrimPrefix(key.path, "/"))
		w.enqueue(func() { w.deliverRead(c, key, seq, pg, err, done) })
	}()
}

// deliverRead runs on the UI goroutine: the version is remembered only as the
// bytes reach the host.
func (w *WikiFS) deliverRead(c conn, key pageKey, seq uint64, pg pageAnswer, err error, done func([]byte, error)) {
	w.mu.Lock()
	if c.epoch != w.conn.epoch {
		w.mu.Unlock()
		w.ReadFile(key.path, key.ref, done)
		return
	}
	var data []byte
	st := w.pages[key]
	switch {
	case st != nil && st.seq > seq && !st.removed:
		data, err = bytes.Clone(st.data), nil
	case st != nil && st.seq > seq:
		err = &fs.PathError{Op: "read", Path: key.path, Err: fs.ErrNotExist}
	case err == nil:
		data = []byte(pg.Source)
		w.titles[key] = pg.Title
		w.pages[key] = &pageState{seq: seq, data: bytes.Clone(data), version: pg.Version, head: pg.Head}
	}
	w.mu.Unlock()
	if err != nil {
		w.errs.Publish(err)
		done(nil, err)
		return
	}
	done(data, nil)
}

// ReadTitle is the title the page at p had when ReadFile last read it at ref, "" when
// it was not read: for a page the tree does not list, as one of another language.
func (w *WikiFS) ReadTitle(p string, ref files.Ref) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.titles[pageKey{ref, cleanPath(p)}]
}
