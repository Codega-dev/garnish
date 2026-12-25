package wikifs

import (
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"

	"example.com/garnish/app/omnifs"
	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
)

// Compile-time interface assertions.
var (
	_ files.FS      = (*View)(nil)
	_ files.Ordered = (*View)(nil)
	_ files.Batcher = (*View)(nil)
)

// View is the wiki at one ref, as a files.FS: At("") is the published pages,
// where every write is refused with ErrNoDraft, and At of a draft lists, reads
// and writes that draft. It shares everything else with its WikiFS: remembered
// versions, the save queue, and Poll.
//
// **invariant:** a ref given to a call is ignored: a View never leaves its own.
// **invariant:** Changes reports only what changed at this ref.
type View struct {
	w       *WikiFS
	ref     files.Ref
	changes core.Publisher[files.FSChange]
}

// At returns the view of ref, the same one each time.
func (w *WikiFS) At(ref files.Ref) *View {
	w.mu.Lock()
	defer w.mu.Unlock()
	v := w.views[ref]
	if v == nil {
		if w.views == nil {
			w.views = map[files.Ref]*View{}
		}
		v = &View{w: w, ref: ref}
		w.views[ref] = v
	}
	return v
}

// Ref is the ref the view shows.
func (v *View) Ref() files.Ref { return v.ref }

// ReadDir implements files.FS.
func (v *View) ReadDir(p string, _ files.Ref, done func([]files.FileEntry, error)) {
	v.w.ReadDir(p, v.ref, done)
}

// ReadFile implements files.FS.
func (v *View) ReadFile(p string, _ files.Ref, done func([]byte, error)) {
	v.w.ReadFile(p, v.ref, done)
}

// WriteFile implements files.FS.
func (v *View) WriteFile(p string, data []byte, done func(error)) {
	v.single(files.BatchOp{Kind: files.BatchWrite, Path: p, Data: data}, done)
}

// Remove implements files.FS.
func (v *View) Remove(p string, done func(error)) {
	v.single(files.BatchOp{Kind: files.BatchRemove, Path: p}, done)
}

// Rename implements files.FS.
func (v *View) Rename(oldPath, newPath string, done func(error)) {
	v.single(files.BatchOp{Kind: files.BatchRename, Path: oldPath, NewPath: newPath}, done)
}

func (v *View) single(op files.BatchOp, done func(error)) {
	v.WriteBatch([]files.BatchOp{op}, func(r files.BatchResult) { done(r.Err) })
}

// WriteBatch implements files.Batcher; see WikiFS.WriteBatch.
func (v *View) WriteBatch(ops []files.BatchOp, done func(files.BatchResult)) {
	v.WriteBatchReviewed(ops, nil, func(r files.BatchResult, _ SaveResult) { done(r) })
}

// Mkdir implements files.FS; see WikiFS.Mkdir.
func (v *View) Mkdir(p string, done func(error)) { v.w.mkdir(v.ref, p, done) }

// Changes implements files.FS.
func (v *View) Changes() *core.Publisher[files.FSChange] { return &v.changes }

// Ordered implements files.Ordered.
func (v *View) Ordered(p string) bool { return v.w.Ordered(p) }

// Poll delivers finished calls, as WikiFS.Poll does.
func (v *View) Poll() { v.w.Poll() }

// maxImageBytes bounds one page image; the plugin refuses larger ones.
const maxImageBytes = 25 << 20

// imageReads is how many of a page's images are read at once.
const imageReads = 6

// FetchDocRelativeAsync reads the images a page shows, by the references the
// page uses, at this ref (wiki.image.read, then the file as the caller). done
// runs once, on a background goroutine, with the bytes of those that were
// found; an address that is no path (icon:, data:, https:) is not asked about. On
// a wiki that is only read (ErrReadOnlyStore) the pages are files of the Files
// store, and so are the images beside them.
func (v *View) FetchDocRelativeAsync(ctx context.Context, docPath string, refs []string, done func(map[string][]byte)) {
	c := v.w.current()
	slug := Slug(cleanPath(docPath))
	go func() {
		var mu sync.Mutex
		out := map[string][]byte{}
		var wg sync.WaitGroup
		beside := map[string]string{} // Files name → ref, on a store that is only read
		slots := make(chan struct{}, imageReads)
		for _, ref := range refs {
			if ref == "" || strings.HasPrefix(ref, "//") || strings.HasPrefix(ref, "#") || schemeRe.MatchString(ref) {
				continue
			}
			wg.Add(1)
			slots <- struct{}{}
			go func() {
				defer func() { <-slots; wg.Done() }()
				b, err := v.w.readImage(ctx, c, v.ref, slug, ref)
				mu.Lock()
				defer mu.Unlock()
				switch {
				case errors.Is(err, ErrReadOnlyStore):
					beside[path.Join(path.Dir(slug), ref)] = ref
				case err == nil && len(b) > 0:
					out[ref] = b
				}
			}()
		}
		wg.Wait()
		if len(beside) > 0 {
			store := omnifs.NewFilesFS(gql.New(c.base+"/query", c.token))
			for name, b := range store.FetchByNamePaths(ctx, slices.Collect(maps.Keys(beside))) {
				out[beside[name]] = b
			}
		}
		done(out)
	}()
}

// readImage reads one page image, nil when the page names a file that is not
// there.
func (w *WikiFS) readImage(ctx context.Context, c conn, ref files.Ref, slug, image string) ([]byte, error) {
	var at struct {
		FileID  string `json:"file_id"`
		Missing bool   `json:"missing"`
	}
	req := map[string]any{"slug": slug, "ref": image, "draft": string(ref)}
	if err := w.call(c, "image.read", req, &at); err != nil || at.Missing || at.FileID == "" {
		return nil, err
	}
	return w.readStored(ctx, c, at.FileID, maxImageBytes)
}

// Peeked is a page as Peek read it. Adopt makes Version the base of the next
// write, for a host that knows its copy holds what was read; it does nothing
// once a newer read or write of the page is known.
type Peeked struct {
	Data    []byte
	Version string
	Adopt   func()
}

// PeekFile is Peek without the version, as docpage asks for it.
func (v *View) PeekFile(p string, done func(data []byte, adopt func(), err error)) {
	v.Peek(p, func(pk Peeked, err error) { done(pk.Data, pk.Adopt, err) })
}

// Peek reads the page at p without making the version it read the base of the
// next write.
func (v *View) Peek(p string, done func(Peeked, error)) {
	w, key := v.w, pageKey{v.ref, cleanPath(p)}
	w.mu.Lock()
	c := w.conn
	w.seq++
	seq := w.seq
	w.mu.Unlock()
	go func() {
		pg, err := w.readPage(c, v.ref, strings.TrimPrefix(key.path, "/"))
		w.enqueue(func() {
			if err == nil && !w.bound(c) {
				err = ErrServerSwitched
			}
			if err != nil {
				done(Peeked{Adopt: func() {}}, err)
				return
			}
			done(Peeked{Data: []byte(pg.Source), Version: pg.Version, Adopt: func() {
				w.mu.Lock()
				defer w.mu.Unlock()
				if st := w.pages[key]; c.epoch == w.conn.epoch && (st == nil || st.seq < seq) {
					w.pages[key] = &pageState{seq: seq, data: []byte(pg.Source), version: pg.Version, head: pg.Head}
				}
			}}, nil)
		})
	}()
}

// BaseVersion is the version the next write of p is based on, and whether one
// is remembered.
func (v *View) BaseVersion(p string) (string, bool) { return v.w.BaseVersion(p, v.ref) }

// Forget drops what is remembered of p, so that the next write of it creates
// the page: for a page that was deleted while it was open here.
func (v *View) Forget(p string) {
	v.w.mu.Lock()
	defer v.w.mu.Unlock()
	delete(v.w.pages, pageKey{v.ref, cleanPath(p)})
}
