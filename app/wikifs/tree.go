package wikifs

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// Page is one page of a tree, for a link picker.
type Page struct {
	Path   string // FS path, "/dir/page.md" or "/dir/deck.ss"
	Title  string
	Slug   string // "dir/page"
	URL    string // clean URL, "/dir/page/"
	Hidden bool
}

// treeNode mirrors the plugin's PageNode.
type treeNode struct {
	Slug     string     `json:"slug"`
	Title    string     `json:"title"`
	Hidden   bool       `json:"hidden"`
	Children []treeNode `json:"children"`
	Folder   string     `json:"folder"`        // a folder's path, absent from an older plugin
	Page     string     `json:"page"`          // a folder's own page, repo path
	Shadowed string     `json:"shadowed_page"` // its index.md, when _index.md wins
	Guide    string     `json:"guide"`         // the guide file it was made from
	Unlisted bool       `json:"unlisted"`      // it holds the pages no guide has
}

// dirListing is one folder: its rows in the plugin's order and its own page.
type dirListing struct {
	entries  []files.FileEntry
	page     string // FS path, "" when the folder has none
	shadowed string // FS path of a second folder page that shows nowhere, or ""
}

// wikiTree is one ref's parsed tree. It is immutable once built.
type wikiTree struct {
	dirs  map[string]*dirListing // by FS dir path
	pages []Page
	// complete says every folder page is named: dirs' page and shadowed are the
	// whole truth. An older plugin's tree is not.
	complete bool
	// lang is the language the tree is in and langs are all the wiki has, the default
	// first; none in a wiki with one language.
	lang  string
	langs []Language
	// rows are the pages of the guides' rows, and guides the guides each page is in
	// (guides.go).
	rows   map[string]string
	guides map[string][]Guide
	// data are the FS paths of a draft's data files, sorted, those of every language
	// (data.go).
	data []string
}

// home is the folder that "/" shows: the language's own in a wiki with languages.
func (t *wikiTree) home() string {
	for _, l := range t.langs {
		if l.Code == t.lang {
			return l.Folder
		}
	}
	return "/"
}

// dir is what t has of the folder at p. The language's own folder is "/".
func (t *wikiTree) dir(p string) *dirListing {
	if p == t.home() {
		p = "/"
	}
	return t.dirs[p]
}

// treeState caches one ref's tree and where its links lead.
//
// **invariant:** tree is the last one received; fresh says it may answer a
// read. gen advances with every invalidation, which forgets the links.
type treeState struct {
	tree   *wikiTree
	fresh  bool
	gen    int
	flight *flight
	links  map[linkKey]*linkAnswer
}

// flight is one shared fetch and the calls waiting on it.
type flight struct{ waiters []func(*wikiTree, error) }

// isIndex reports whether a slug names a folder page.
func isIndex(slug string) bool {
	b := fileName(slug)
	return b == "_index" || b == "index"
}

func newPage(slug, title string, hidden bool) Page {
	return Page{Path: SlugPath(slug), Title: title, Slug: slug, URL: CleanURL(slug), Hidden: hidden}
}

// add files the nodes into dir, the FS folder at depth path segments deep.
func (t *wikiTree) add(dir string, depth int, nodes []treeNode) {
	l := t.dirs[dir]
	for _, n := range nodes {
		if n.Guide != "" {
			t.addGuide(l, n)
			continue
		}
		if n.Unlisted {
			t.addUnlisted(l, n, depth)
			continue
		}
		folder := len(n.Children) > 0 || n.Slug == "" || isIndex(n.Slug)
		if !folder {
			p := SlugPath(n.Slug)
			l.entries = append(l.entries, files.FileEntry{Path: p, Name: path.Base(p), Label: n.Title, Dimmed: n.Hidden})
			t.pages = append(t.pages, newPage(n.Slug, n.Title, n.Hidden))
			continue
		}
		p := cleanPath(n.Folder)
		if n.Folder == "" {
			name := folderName(n, depth)
			if name == "" {
				continue
			}
			p = path.Join(dir, name)
		}
		sub := &dirListing{}
		if slug := n.pageSlug(); slug != "" {
			sub.page = SlugPath(slug)
			t.pages = append(t.pages, newPage(slug, n.Title, n.Hidden))
		}
		if n.Shadowed != "" {
			sub.shadowed = cleanPath(n.Shadowed)
		}
		t.dirs[p] = sub
		l.entries = append(l.entries, files.FileEntry{Path: p, Name: path.Base(p), IsDir: true, Label: n.Title, Dimmed: n.Hidden})
		t.add(p, depth+1, n.Children)
	}
}

// pageSlug is the slug of a folder node's own page, or "".
func (n treeNode) pageSlug() string {
	if n.Page != "" {
		return Slug(n.Page)
	}
	return n.Slug
}

// namesPages reports whether any node carries the fields that name folder
// pages, and whether any has a folder page and lacks them.
func namesPages(nodes []treeNode) (yes, no bool) {
	for _, n := range nodes {
		if n.Guide != "" { // only a plugin that names them has guides, and any page may be in one
			yes = true
			continue
		}
		y, o := namesPages(n.Children)
		yes = yes || y || n.Page != ""
		no = no || o || (n.Page == "" && isIndex(n.Slug))
	}
	return yes, no
}

// folderName is the path segment of a folder node: from its own slug, else from
// any page beneath it (the node carries only a title).
func folderName(n treeNode, depth int) string {
	if parts := strings.Split(n.pageSlug(), "/"); n.pageSlug() != "" && len(parts) > depth {
		return parts[depth]
	}
	for _, c := range n.Children {
		if s := folderName(c, depth); s != "" {
			return s
		}
	}
	return ""
}

// fetchTree reads ref's tree from the server, hidden pages included: the language's
// that is chosen, or with whole every folder as it is.
//
// The root folder page is in the answer. When it is not, there is none, or the
// plugin is an older one that leaves it out: nothing in such an answer names a
// folder page, so the two possible names are asked for.
func (w *WikiFS) fetchTree(c conn, ref files.Ref, lang string, whole bool) (*wikiTree, error) {
	var out struct {
		Nodes     []treeNode `json:"nodes"`
		Root      *treeNode  `json:"root"`
		Lang      string     `json:"lang"`
		Languages []Language `json:"languages"`
		Data      []string   `json:"data"`
	}
	req := map[string]any{"draft": string(ref), "include_hidden": true}
	if lang != "" {
		req["lang"] = lang
	}
	if whole {
		req["files"] = true
	}
	if ref != "" {
		req["data"] = true // they are listed where they can be edited
	}
	if err := w.call(c, "tree", req, &out); err != nil {
		return nil, err
	}
	root := &dirListing{}
	t := &wikiTree{dirs: map[string]*dirListing{"/": root}, rows: map[string]string{}, guides: map[string][]Guide{}}
	if !whole {
		t.lang, t.langs = out.Lang, out.Languages
		for i := range t.langs {
			t.langs[i].Folder = cleanPath(t.langs[i].Folder)
		}
	}
	yes, no := namesPages(out.Nodes)
	t.complete = w.isModern(c, (yes || out.Root != nil || len(out.Languages) > 0) && !no)
	if out.Root != nil {
		if slug := out.Root.pageSlug(); slug != "" {
			root.page = SlugPath(slug)
			t.pages = append(t.pages, newPage(slug, out.Root.Title, out.Root.Hidden))
		}
		if out.Root.Shadowed != "" {
			root.shadowed = cleanPath(out.Root.Shadowed)
		}
	}
	names := []string{"_index", "index"}
	if t.complete {
		names = nil
	}
	for _, name := range names {
		pg, err := w.readPage(c, ref, name+".md")
		if pageMissing(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		root.page = "/" + name + ".md"
		t.pages = append(t.pages, newPage(name, pg.Title, pg.Hidden))
		break
	}
	t.add("/", 0, out.Nodes)
	for _, p := range out.Data {
		t.data = append(t.data, cleanPath(p))
	}
	t.addData()
	t.nameDecks()
	return t, nil
}

// isModern remembers that the server on c names folder pages: once one of its
// trees has, an answer that shows none has none.
func (w *WikiFS) isModern(c conn, seen bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if c.epoch != w.conn.epoch {
		return seen
	}
	w.modern = w.modern || seen
	return w.modern
}

// pageMissing reports whether err says that a page probed by name does not
// exist. Only a plugin old enough to need the probe says so without a code.
func pageMissing(err error) bool {
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	var pe *PluginError
	return errors.As(err, &pe) && pe.Code != codeNotAllowed && strings.Contains(pe.Message, "page not found")
}

// loadTree hands ref's tree to deliver from Poll, fetching it at most once at a
// time.
func (w *WikiFS) loadTree(ref files.Ref, deliver func(*wikiTree, error)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	st := w.treeLocked(ref)
	switch {
	case st.fresh:
		w.queueTreeLocked(ref, st, []func(*wikiTree, error){deliver}, st.tree, nil)
	case st.flight != nil:
		st.flight.waiters = append(st.flight.waiters, deliver)
	default:
		st.flight = &flight{waiters: []func(*wikiTree, error){deliver}}
		w.startFlightLocked(ref, st.flight)
	}
}

// treeLocked is ref's state, made when there is none. **Requires:** mu held.
func (w *WikiFS) treeLocked(ref files.Ref) *treeState {
	st := w.trees[ref]
	if st == nil {
		st = &treeState{}
		w.trees[ref] = st
	}
	return st
}

// startFlightLocked fetches for f. An answer for a flight that was replaced is
// dropped. **Requires:** mu held.
func (w *WikiFS) startFlightLocked(ref files.Ref, f *flight) {
	c, lang := w.conn, w.lang
	go func() {
		t, err := w.fetchTree(c, ref, lang, false)
		w.mu.Lock()
		defer w.mu.Unlock()
		st := w.trees[ref]
		if st.flight != f {
			return
		}
		st.flight = nil
		if err == nil {
			st.tree, st.fresh, w.menu = t, true, *t
		}
		w.queueTreeLocked(ref, st, f.waiters, t, err)
	}()
}

// queueTreeLocked queues the delivery of an answer. If the tree was invalidated
// before Poll ran it, the waiters ask again. **Requires:** mu held.
func (w *WikiFS) queueTreeLocked(ref files.Ref, st *treeState, waiters []func(*wikiTree, error), t *wikiTree, err error) {
	gen := st.gen
	w.queue = append(w.queue, func() {
		w.mu.Lock()
		outdated := st.gen != gen
		w.mu.Unlock()
		if outdated {
			for _, d := range waiters {
				w.loadTree(ref, d)
			}
			return
		}
		if err != nil {
			w.errs.Publish(err)
		}
		for _, d := range waiters {
			d(t, err)
		}
	})
}

// invalidateLocked marks ref's tree out of date and replaces any fetch in
// flight, which may have read the old state. **Requires:** mu held.
func (w *WikiFS) invalidateLocked(ref files.Ref) {
	st := w.trees[ref]
	if st == nil {
		return
	}
	st.gen++
	st.fresh = false
	st.links = nil
	if st.flight != nil {
		st.flight = &flight{waiters: st.flight.waiters}
		w.startFlightLocked(ref, st.flight)
	}
}

// ReadDir implements files.FS. Folders are listed with their page's title; the
// folder page itself is left out (see FolderPage), and in the published pages
// hidden ones are too. A file's Size is not known.
func (w *WikiFS) ReadDir(p string, ref files.Ref, done func([]files.FileEntry, error)) {
	dir := cleanPath(p)
	w.mu.Lock()
	w.listed = ref
	w.mu.Unlock()
	w.loadTree(ref, func(t *wikiTree, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		entries, ok := w.listing(t, ref, dir)
		if !ok {
			err = &fs.PathError{Op: "readdir", Path: dir, Err: fs.ErrNotExist}
			w.errs.Publish(err)
			done(nil, err)
			return
		}
		done(entries, nil)
	})
}

// shown is dir's rows as a reader of the published pages gets them: without
// hidden pages, folders whose own page is hidden, and folders with no page of
// their own and nothing to show. It is what wiki.tree answers without
// include_hidden. The tree itself keeps them all, since a link to a hidden page
// opens it.
func (t *wikiTree) shown(dir string) []files.FileEntry {
	l := t.dirs[dir]
	if l == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(l.entries), func(e files.FileEntry) bool {
		sub := t.dirs[e.Path]
		return e.Dimmed || e.IsDir && (sub == nil || sub.page == "") && len(t.shown(e.Path)) == 0
	})
}

// listing is dir's rows plus its pending folders; false when there is no such
// folder. A pending folder the tree now has is no longer pending.
func (w *WikiFS) listing(t *wikiTree, ref files.Ref, dir string) ([]files.FileEntry, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.folders[ref] = slices.DeleteFunc(w.folders[ref], func(f string) bool { return t.dirs[f] != nil })
	if dir == t.home() {
		dir = "/"
	}
	l := t.dirs[dir]
	entries := []files.FileEntry{}
	if l != nil && ref != "" {
		entries = append(entries, l.entries...)
	} else if l != nil {
		entries = append(entries, t.shown(dir)...)
	}
	for i, e := range entries {
		sub := t.dirs[e.Path]
		made := slices.ContainsFunc(w.folders[ref], func(f string) bool { return strings.HasPrefix(f, dirPrefix(e.Path)) })
		if e.IsDir && sub != nil && !made {
			entries[i].Empty = len(sub.entries) == 0 || ref == "" && len(t.shown(e.Path)) == 0
		}
	}
	if dir == "/" {
		dir = t.home() // where what is made in it goes
	}
	known := l != nil
	seen := map[string]bool{}
	for _, f := range w.folders[ref] {
		known = known || f == dir || strings.HasPrefix(f, dirPrefix(dir))
		rest, under := strings.CutPrefix(f, dirPrefix(dir))
		if !under {
			continue
		}
		name, _, _ := strings.Cut(rest, "/")
		child := path.Join(dir, name)
		if !seen[name] && t.dirs[child] == nil {
			seen[name] = true
			entries = append(entries, files.FileEntry{Path: child, Name: name, IsDir: true})
		}
	}
	return entries, known
}

// Mkdir implements files.FS. git has no empty folders, so the folder is held in
// memory, listed for the current draft until a page is written in it.
func (w *WikiFS) Mkdir(p string, done func(error)) { w.mkdir(w.Draft(), p, done) }

func (w *WikiFS) mkdir(ref files.Ref, p string, done func(error)) {
	dir := cleanPath(p)
	w.mu.Lock()
	defer w.mu.Unlock()
	if name, ok := strings.CutPrefix(dir, unlistedRow+"/"); ok {
		dir = path.Join(w.menu.home(), name)
	}
	var err error
	switch st := w.trees[ref]; {
	case IsGuideRow(dir):
		err = ErrGuideRow
	case ref == "":
		err = ErrNoDraft
	case slices.Contains(w.folders[ref], dir), st != nil && st.fresh && st.tree.dir(dir) != nil:
		err = &fs.PathError{Op: "mkdir", Path: dir, Err: fs.ErrExist}
	default:
		w.folders[ref] = append(w.folders[ref], dir)
	}
	w.queue = append(w.queue, func() {
		if err != nil {
			w.errs.Publish(err)
		}
		done(err)
	})
	if err == nil {
		w.publishLocked(ref, files.FSChange{Kind: files.FSChangeReload})
	}
}

// FolderPage returns the path of a folder's own page in the ref last listed.
// false when it has none, or that tree is not loaded.
func (w *WikiFS) FolderPage(p string) (string, bool) {
	w.mu.Lock()
	ref := w.listed
	w.mu.Unlock()
	return w.FolderPageAt(p, ref)
}

// FolderPageAt is FolderPage for one ref.
func (w *WikiFS) FolderPageAt(p string, ref files.Ref) (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if st := w.trees[ref]; st != nil && st.tree != nil {
		if l := st.tree.dir(cleanPath(p)); l != nil && l.page != "" {
			return l.page, true
		}
	}
	return "", false
}

// CachedPages returns the pages of ref's last received tree, folder pages and
// the root page included, without any request. false when none was received.
func (w *WikiFS) CachedPages(ref files.Ref) ([]Page, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if st := w.trees[ref]; st != nil && st.tree != nil {
		return slices.Clone(st.tree.pages), true
	}
	return nil, false
}

// OnlyInDraft reports whether the page at p is new in the draft ref: it is not published, and
// was not moved there either. It asks nothing of the server, and is false when that is not
// known: while one of the two lists is not loaded or out of date, and while a published page
// is gone from the draft, which may be at p now.
func (w *WikiFS) OnlyInDraft(ref files.Ref, p string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	published, draft := w.trees[""], w.trees[ref]
	if published == nil || !published.fresh || draft == nil || !draft.fresh {
		return false
	}
	in := make(map[string]bool, len(draft.tree.pages))
	for _, pg := range draft.tree.pages {
		in[pg.Path] = true
	}
	p = cleanPath(p)
	return in[p] && !slices.ContainsFunc(published.tree.pages, func(pg Page) bool { return pg.Path == p || !in[pg.Path] })
}

// LoadPages is CachedPages after fetching the tree if it is out of date.
func (w *WikiFS) LoadPages(ref files.Ref, done func([]Page, error)) {
	w.loadTree(ref, func(t *wikiTree, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		done(slices.Clone(t.pages), nil)
	})
}

// cleanPath normalises an FS path to "/a/b".
func cleanPath(p string) string { return path.Clean("/" + p) }

// dirPrefix is what every path inside FS folder dir starts with.
func dirPrefix(dir string) string {
	if dir == "/" {
		return "/"
	}
	return dir + "/"
}
