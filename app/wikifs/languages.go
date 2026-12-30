package wikifs

import (
	"slices"
	"strings"

	"github.com/ricochet2200/glimmer/files"
)

// Language is one language of a wiki that has a folder for each. Folder is an FS path.
type Language struct {
	Code   string `json:"code"`
	Name   string `json:"name"` // in the language itself
	Folder string `json:"folder"`
}

// SetLanguage chooses the language the pages are listed in: a code of the wiki's
// (Languages), or several with commas between them, the best first. A wiki that has
// none of them lists its default language. Everything is listed again when it changes.
func (w *WikiFS) SetLanguage(want string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.lang == want {
		return
	}
	w.lang = want
	for ref := range w.trees {
		w.invalidateLocked(ref)
	}
	w.publishAllLocked()
}

// Languages are the wiki's languages, the default first, and the one the pages were
// last listed in. None in a wiki with one language, or before the first listing.
func (w *WikiFS) Languages() (list []Language, code string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.menu.langs), w.menu.lang
}

// HomeFolder is the folder that "/" lists: the language's own in a wiki with
// languages, where a page made at the top level goes.
func (w *WikiFS) HomeFolder() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.menu.home()
}

// languageOf is the language in whose folder the page at p is, nil for none.
func languageOf(langs []Language, p string) *Language {
	for i, l := range langs {
		if strings.HasPrefix(p, dirPrefix(l.Folder)) {
			return &langs[i]
		}
	}
	return nil
}

// LinkTo is the link to write in the page at from to the one at to. It leaves the
// language out where it leads there without: then a translation of the page needs no
// other link. A data file's is its path.
func (w *WikiFS) LinkTo(from, to string) string {
	if IsDataFile(to) {
		return linkEscaper.Replace(to)
	}
	langs, _ := w.Languages()
	l := languageOf(langs, to)
	url := CleanURL(Slug(to))
	if IsDeck(to) {
		w.mu.Lock()
		url = deckURL(cleanPath(to), w.menu.pages)
		w.mu.Unlock()
	}
	if l == nil {
		return url
	}
	if at := languageOf(langs, from); l != &langs[0] && (at == nil || at.Code != l.Code) {
		return url
	}
	if IsDeck(to) {
		return strings.TrimPrefix(url, l.Folder)
	}
	return strings.TrimPrefix(CleanURL(strings.TrimSuffix(Slug(to), "-"+l.Code)), l.Folder)
}

// SureLink reports whether the page to, found among the listed ones for a link in the
// page at from, is where that link leads. In a wiki with languages the link is looked
// for in the language of from before that.
func (w *WikiFS) SureLink(from, to string) bool {
	langs, _ := w.Languages()
	at := languageOf(langs, from)
	return at == nil || strings.HasPrefix(to, dirPrefix(at.Folder))
}

// PageLanguage is a page in one language. Older marks a translation that has not
// changed since the default language's page did.
type PageLanguage struct {
	Code  string `json:"code"`
	Path  string `json:"path"` // FS path
	Older bool   `json:"older"`
}

// PageLanguages says which languages a page is in: Lang is its own. Both are empty for
// a page that belongs to no one language.
type PageLanguages struct {
	Lang      string         `json:"lang"`
	Languages []PageLanguage `json:"languages"`
}

// In is the page in the language code.
func (l PageLanguages) In(code string) (PageLanguage, bool) {
	i := slices.IndexFunc(l.Languages, func(p PageLanguage) bool { return p.Code == code })
	if i < 0 {
		return PageLanguage{}, false
	}
	return l.Languages[i], true
}

// PageLanguages asks which languages the page at p is in (wiki.languages).
func (w *WikiFS) PageLanguages(ref files.Ref, p string, done func(PageLanguages, error)) {
	req := map[string]any{"path": strings.TrimPrefix(cleanPath(p), "/"), "draft": string(ref)}
	ask(w, "languages", nil, req, func(a PageLanguages, err error) {
		for i := range a.Languages {
			a.Languages[i].Path = cleanPath(a.Languages[i].Path)
		}
		done(a, err)
	})
}

// whole reports whether t has every page of the wiki.
func (t *wikiTree) whole() bool { return len(t.langs) == 0 && len(t.guides) == 0 }

// lists reports whether the page at p is a row of dir under its own path.
func (t *wikiTree) lists(dir, p string) bool {
	l := t.dirs[dir]
	return l != nil && slices.ContainsFunc(l.entries, func(e files.FileEntry) bool { return e.Path == p && !e.IsDir })
}
