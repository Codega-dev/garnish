package wikifs

import (
	"context"
	"net/url"
	"path"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// In a wiki with guide files wiki.tree answers guides: sections and pages in an order of
// their own. A page may be in several, and a section is no folder, so their rows have
// paths that are no page's: under guideRows, the guide's file, then the sections, then
// the page. They stay the same while the guide does, so that open sections stay open.
//
// **invariant:** a path under guideRows is only ever a row of the page list. RowPage says
// which page it opens; no such path reaches the server or a save.

// guideRows is the folder of the rows. No page can be in it: the server's file names have
// no ":" at their start.
const guideRows = "/:guides"

// unlistedRow is the row of the pages that no guide has.
const unlistedRow = guideRows + "/:unlisted"

// Guide is a guide file of the wiki, by its FS path, with the title it has in the menu.
type Guide struct{ File, Title string }

// IsGuideRow reports whether p is a row that a guide made, or the one of the pages that
// no guide has.
func IsGuideRow(p string) bool { return strings.HasPrefix(cleanPath(p), guideRows) }

// addGuide adds the node of a guide to l.
func (t *wikiTree) addGuide(l *dirListing, n treeNode) {
	t.addSection(l, path.Join(guideRows, url.PathEscape(n.Guide)), n, Guide{cleanPath(n.Guide), n.Title})
}

// addUnlisted adds the node of the pages that no guide has to l. What is in it are
// folders and pages like any.
func (t *wikiTree) addUnlisted(l *dirListing, n treeNode, depth int) {
	p := unlistedRow
	t.dirs[p] = &dirListing{}
	l.entries = append(l.entries, files.FileEntry{Path: p, Name: n.Title, IsDir: true, Label: n.Title, Dimmed: n.Hidden})
	t.add(p, depth+1, n.Children)
}

// addSection adds a section of g, or g itself, to l as the row p.
func (t *wikiTree) addSection(l *dirListing, p string, n treeNode, g Guide) {
	sub := &dirListing{}
	t.dirs[p] = sub
	l.entries = append(l.entries, files.FileEntry{Path: p, Name: n.Title, IsDir: true, Label: n.Title, Dimmed: n.Hidden})
	if n.Slug != "" {
		sub.page = "/" + n.Slug + ".md"
		t.inGuide(n, g)
	}
	seen := map[string]int{}
	row := func(name string) string {
		name = url.PathEscape(name)
		if seen[name]++; seen[name] > 1 {
			name += "~" + strings.Repeat("~", seen[name]-2)
		}
		return path.Join(p, name)
	}
	for _, c := range n.Children {
		if len(c.Children) > 0 || c.Page != "" || c.Slug == "" {
			t.addSection(sub, row("#"+c.Title), c, g)
			continue
		}
		at, page := row(c.Slug), "/"+c.Slug+".md"
		sub.entries = append(sub.entries, files.FileEntry{Path: at, Name: path.Base(page), Label: c.Title, Dimmed: c.Hidden})
		t.rows[at] = page
		t.inGuide(c, g)
	}
}

// inGuide lists the page of n, once, and that g has it.
func (t *wikiTree) inGuide(n treeNode, g Guide) {
	page := "/" + n.Slug + ".md"
	if t.guides[page] == nil {
		t.pages = append(t.pages, newPage(n.Slug, n.Title, n.Hidden))
	}
	for _, have := range t.guides[page] {
		if have == g {
			return
		}
	}
	t.guides[page] = append(t.guides[page], g)
}

// RowPage is the page that a row of ref's page list opens: a page itself, or a folder's
// or section's own page. false when it opens none, or that list is not loaded.
func (w *WikiFS) RowPage(e files.FileEntry, ref files.Ref) (string, bool) {
	if e.IsDir {
		return w.FolderPageAt(e.Path, ref)
	}
	if !IsGuideRow(e.Path) {
		return e.Path, true
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if st := w.trees[ref]; st != nil && st.tree != nil {
		page, ok := st.tree.rows[cleanPath(e.Path)]
		return page, ok
	}
	return "", false
}

// RowsTo are the folders and sections of ref's page list that must be open for a row of
// the page p to show, from the top down. Where several rows open p it is the first of
// them. Nil when none does, or that list is not loaded.
func (w *WikiFS) RowsTo(p string, ref files.Ref) []string {
	p = cleanPath(p)
	w.mu.Lock()
	defer w.mu.Unlock()
	st := w.trees[ref]
	if st == nil || st.tree == nil {
		return nil
	}
	t := st.tree
	var find func(dir string) []string
	find = func(dir string) []string {
		entries := t.shown(dir)
		if l := t.dirs[dir]; l != nil && ref != "" {
			entries = l.entries
		}
		for _, e := range entries {
			if sub := t.dirs[e.Path]; e.Path == p || t.rows[e.Path] == p || e.IsDir && sub != nil && sub.page == p {
				return []string{dir}
			}
			if rows := find(e.Path); rows != nil {
				return append([]string{dir}, rows...)
			}
		}
		return nil
	}
	return find("/")
}

// RowFolder is the folder where a page made in the row dir of ref's page list goes: dir,
// the language's folder for "/", and for a section of a guide the folder of its first
// page.
func (w *WikiFS) RowFolder(dir string, ref files.Ref) string {
	dir = cleanPath(dir)
	w.mu.Lock()
	defer w.mu.Unlock()
	if dir == "/" {
		return w.menu.home()
	}
	if !IsGuideRow(dir) {
		return dir
	}
	if st := w.trees[ref]; st != nil && st.tree != nil {
		if page := st.tree.firstPage(dir); page != "" {
			return path.Dir(page)
		}
	}
	return w.menu.home()
}

// firstPage is the first page of the guide rows at and under dir, "" for none.
func (t *wikiTree) firstPage(dir string) string {
	l := t.dirs[dir]
	if l == nil || l.page != "" {
		if l != nil {
			return l.page
		}
		return ""
	}
	for _, e := range l.entries {
		page := t.rows[e.Path]
		if e.IsDir && IsGuideRow(e.Path) {
			page = t.firstPage(e.Path)
		}
		if page != "" {
			return page
		}
	}
	return ""
}

// GuidesOf are the guides that have the page p in the language ref's pages were last
// listed in. HasGuides reports whether the wiki has any.
func (w *WikiFS) GuidesOf(p string, ref files.Ref) []Guide {
	w.mu.Lock()
	defer w.mu.Unlock()
	if st := w.trees[ref]; st != nil && st.tree != nil {
		return st.tree.guides[cleanPath(p)]
	}
	return nil
}

// HasGuides reports whether guides make ref's page list.
func (w *WikiFS) HasGuides(ref files.Ref) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	st := w.trees[ref]
	return st != nil && st.tree != nil && len(st.tree.guides) > 0
}

// GuidePDF is PDF for a whole guide, in the language the pages are listed in.
func (v *View) GuidePDF(g Guide, done func(name string, data []byte, err error)) {
	_, lang := v.w.Languages()
	target := map[string]any{"guide": strings.TrimPrefix(g.File, "/"), "draft": string(v.ref)}
	if lang != "" {
		target["lang"] = lang
	}
	v.pdf(target, done)
}

func (v *View) pdf(target map[string]any, done func(name string, data []byte, err error)) {
	w, c := v.w, v.w.current()
	go func() {
		name, data, err := w.readPDF(context.Background(), c, target)
		w.enqueue(func() {
			if err == nil && !w.bound(c) {
				err = ErrServerSwitched
			}
			done(name, data, err)
		})
	}()
}
