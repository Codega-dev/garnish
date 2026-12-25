package wikipage

import (
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/editors"
)

// linker offers and checks link targets for the page at path, from the page
// list the wiki holds in memory.
type linker struct {
	p    *Page
	path string
}

var (
	_ editors.LinkSource  = linker{}
	_ editors.LinkChecker = linker{}
)

// schemeRe matches a URI scheme at the start of a link target.
var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// SuggestLinks offers pages by title or clean URL, those whose URL starts with
// the query first, and after a "#" the headings of the page before it. The
// headings of a page that is not open are read then, and offered from the next
// key on.
func (l linker) SuggestLinks(query string, limit int) []editors.LinkSuggestion {
	if before, frag, ok := strings.Cut(query, "#"); ok {
		return l.headings(before, frag, limit)
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var starts, rest []editors.LinkSuggestion
	for _, pg := range l.p.pages() {
		s := editors.LinkSuggestion{Target: pg.URL, Title: pg.Title}
		switch {
		case strings.HasPrefix(strings.ToLower(pg.URL), q):
			starts = append(starts, s)
		case strings.Contains(strings.ToLower(pg.URL), q), strings.Contains(strings.ToLower(pg.Title), q):
			rest = append(rest, s)
		}
	}
	for _, g := range [][]editors.LinkSuggestion{starts, rest} {
		sort.Slice(g, func(i, j int) bool { return g[i].Target < g[j].Target })
	}
	return cut(append(starts, rest...), limit)
}

func cut(list []editors.LinkSuggestion, limit int) []editors.LinkSuggestion {
	if limit >= 0 && len(list) > limit {
		return list[:limit]
	}
	return list
}

func (l linker) headings(before, frag string, limit int) []editors.LinkSuggestion {
	target := l.path
	if strings.TrimSpace(before) != "" {
		var ok bool
		if target, ok = resolveHref(l.path, before, l.p.pages()); !ok {
			return nil
		}
	}
	frag = strings.ToLower(frag)
	var out []editors.LinkSuggestion
	for _, h := range l.p.headingsOf(target) {
		if strings.Contains(h.slug, frag) || strings.Contains(strings.ToLower(h.text), frag) {
			out = append(out, editors.LinkSuggestion{Target: before + "#" + h.slug, Title: h.text})
		}
	}
	return cut(out, limit)
}

// CheckLink says what is wrong with a link target, "" when nothing is.
func (l linker) CheckLink(target string) string {
	t := strings.TrimSpace(target)
	if t == "" {
		return ""
	}
	if m := schemeRe.FindString(t); m != "" && !strings.EqualFold(m, "wiki:") {
		if strings.EqualFold(m, "mailto:") && !strings.Contains(t, "@") {
			return "That email address has no @."
		}
		return ""
	}
	if strings.HasPrefix(t, "#/") || strings.HasPrefix(t, "//") {
		return ""
	}
	before, frag, _ := strings.Cut(t, "#")
	pagePath := l.path
	if before != "" {
		pages := l.p.pages()
		if pages == nil {
			return ""
		}
		var ok bool
		if pagePath, ok = resolveHref(l.path, before, pages); !ok {
			if ext := path.Ext(strings.TrimSuffix(before, "/")); ext != "" && ext != ".md" {
				return "" // a file, which the server's check knows about
			}
			return "No page at " + before + "."
		}
	}
	heads := l.p.headingsOf(pagePath)
	if frag == "" || heads == nil {
		return ""
	}
	if d, err := url.PathUnescape(frag); err == nil {
		frag = d
	}
	for _, h := range heads {
		if h.slug == frag {
			return ""
		}
	}
	return "No heading #" + frag + " on that page."
}

// heading is one heading of a page: its text and the fragment that names it.
type heading struct{ text, slug string }

// headingsOf lists the headings of a page: from its editor when it is open,
// else as last read. nil means not known yet; it is then being read.
func (p *Page) headingsOf(pagePath string) []heading {
	if ed := p.docs.EditorAt(pagePath); ed != nil {
		return headingsIn(ed.Doc)
	}
	if h, ok := p.heads[pagePath]; ok {
		return h
	}
	p.heads[pagePath] = nil
	view := p.view
	view.Peek(pagePath, func(pk wikifs.Peeked, err error) {
		if p.view != view {
			return
		}
		if err != nil {
			delete(p.heads, pagePath)
			return
		}
		p.heads[pagePath] = headingsIn(editors.MarkdownFlavor{FrontMatter: true}.Parse(string(pk.Data)))
	})
	return nil
}

// headingsIn lists the headings of a document with the fragments glimmer gives
// them (GitHub's rule: a repeated heading is numbered from its second on).
func headingsIn(doc editors.Node) []heading {
	out := []heading{}
	counts := map[string]int{}
	var walk func(n editors.Node)
	walk = func(n editors.Node) {
		if lvl, _ := n.Attr("headerLevel").(int); lvl > 0 {
			var b strings.Builder
			for _, l := range editors.LeavesInOrder(n) {
				b.WriteString(l.Text())
			}
			text := strings.TrimSpace(b.String())
			slug := headingSlug(text)
			if c := counts[slug]; c > 0 {
				counts[slug]++
				slug += "-" + itoa(c)
			} else {
				counts[slug] = 1
			}
			out = append(out, heading{text, slug})
			return
		}
		for _, k := range n.Children() {
			walk(k)
		}
	}
	walk(doc)
	return out
}

func headingSlug(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
			return r
		}
		return -1
	}, strings.ToLower(s))
}

// resolveHref finds the page a link written in the page at from leads to. A
// link that starts with "/" is from the root; any other is tried from the
// page's folder and then, as older pages write them, from the root.
func resolveHref(from, href string, pages []wikifs.Page) (string, bool) {
	for _, h := range hrefCandidates(from, href) {
		if pg, ok := wikifs.PageForHref(h, pages); ok {
			return pg.Path, true
		}
	}
	return "", false
}

func hrefCandidates(from, href string) []string {
	h := strings.TrimSpace(href)
	if i := strings.IndexAny(h, "#?"); i >= 0 {
		h = h[:i]
	}
	if h == "" || strings.HasPrefix(h, "/") || strings.Contains(h, "://") {
		return []string{h}
	}
	return []string{path.Join(path.Dir(from), h), "/" + strings.TrimPrefix(h, "./")}
}

// guessPath is where the page a link names would be.
func guessPath(from, href string) string {
	h := hrefCandidates(from, href)[0]
	slug := wikifs.SlugFromHref(h)
	if d, err := url.PathUnescape(slug); err == nil {
		slug = d
	}
	if slug == "" {
		return "/_index.md"
	}
	return wikifs.SlugPath(slug)
}
