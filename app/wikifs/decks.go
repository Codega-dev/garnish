package wikifs

import (
	"path"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// A deck of slides is a page in a file of its own kind. Its slug is its whole path,
// "talks/tour.ss", which is how to know one; its address is that of any page,
// "/talks/tour/", as long as no other page has that.

const (
	pageExt = ".md"
	deckExt = ".ss"
)

// IsDeck reports whether p, a path or a slug, is that of a deck of slides.
func IsDeck(p string) bool { return strings.HasSuffix(p, deckExt) }

// Ext is the ending of the file of a page: ".md", or ".ss" for a deck of slides.
func Ext(p string) string {
	if IsDeck(p) {
		return deckExt
	}
	return pageExt
}

// IsFolderPage reports whether the page at p is the page of its folder.
func IsFolderPage(p string) bool { return isIndex(Slug(p)) }

// PageURL is the clean URL of the page at p, a link that leads to it at ref. A deck
// whose own is another page's too, or the list of pages is not known, is named with its
// ending: that always leads to it.
func (w *WikiFS) PageURL(ref files.Ref, p string) string {
	if !IsDeck(p) {
		return CleanURL(Slug(p))
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if st := w.trees[ref]; st != nil && st.tree != nil {
		return deckURL(cleanPath(p), st.tree.pages)
	}
	return deckURL(cleanPath(p), nil)
}

// deckURL is the shortest link to the deck at p among pages, which may be about to come
// there; nil is not to know them.
func deckURL(p string, pages []Page) string {
	url := CleanURL(Slug(p))
	if pg, ok := PageForHref(url, pages); pages != nil && (!ok || pg.Path == p) {
		return url
	}
	return p
}

// nameDecks gives the decks of t their URLs, which hang on the other pages.
func (t *wikiTree) nameDecks() {
	for i, pg := range t.pages {
		if IsDeck(pg.Path) {
			t.pages[i].URL = deckURL(pg.Path, t.pages)
		}
	}
}

// NewDeckPath is NewPagePath for a deck of slides.
func (w *WikiFS) NewDeckPath(ref files.Ref, folder, title string, done func(string, error)) {
	w.newPath(ref, folder, title, map[string]any{"deck": true}, done)
}

// fileName is the name of the file at p without the ending of a page.
func fileName(p string) string { return strings.TrimSuffix(path.Base(p), Ext(p)) }
