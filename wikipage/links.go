package wikipage

import (
	"errors"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
)

// linker offers and checks link targets for the page at path, from the page
// list the wiki holds in memory. What the list does not say is asked of the server.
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
		s := editors.LinkSuggestion{Target: l.p.wiki.LinkTo(l.path, pg.Path), Title: pg.Title}
		switch {
		case strings.HasPrefix(strings.ToLower(s.Target), q), strings.HasPrefix(strings.ToLower(pg.URL), q):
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
		var known bool
		if target, known = l.p.linkTarget(l.path, before); !known {
			l.p.wiki.ResolveLink(l.p.ref, l.path, before, func(string, error) {})
		}
		if target == "" {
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

// CheckLink says what is wrong with a link target, "" when nothing is known to be.
// A page that only the server can find is asked about when the target stays as it is
// for a moment, and the open dialog then says what came of it.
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
		if l.p.pages() == nil {
			return ""
		}
		var known bool
		if pagePath, known = l.p.linkTarget(l.path, before); pagePath == "" {
			if ext := path.Ext(strings.TrimSuffix(before, "/")); ext != "" && ext != ".md" && ext != ".ss" {
				return "" // a file, which the server's check knows about
			}
			if !known {
				l.askSoon(target)
				return ""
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

// linkPause is how long a link target must stay as it is before the server is asked
// about it.
const linkPause = 300 * time.Millisecond

// askSoon asks the server where target leads, unless another is typed first.
func (l linker) askSoon(target string) {
	p, view := l.p, l.p.view
	p.linkTyped = target
	p.after(linkPause, func() {
		if p.view != view || p.linkTyped != target {
			return
		}
		p.linkTyped = ""
		before, _, _ := strings.Cut(strings.TrimSpace(target), "#")
		p.wiki.ResolveLink(p.ref, l.path, before, func(_ string, err error) {
			if p.view == view && (err == nil || errors.Is(err, fs.ErrNotExist)) {
				l.sayInDialog(target)
			}
		})
	})
}

// sayInDialog puts what CheckLink now says of target into the link dialog that is
// open on it, which itself asks only when the target changes.
func (l linker) sayInDialog(target string) {
	msg := l.CheckLink(target)
	for _, w := range overlay.Widgets() {
		field, _ := core.FindByID(w, "link-dialog.target").(*inputs.ComboBox)
		n, _ := core.FindByID(w, "link-dialog.notice").(*inputs.Notice)
		if msg != "" && field != nil && n != nil && strings.TrimSpace(field.Trigger().Text()) == target {
			n.SetSeverity(inputs.NoticeWarning)
			n.SetBody(msg)
			n.SetVisible(true)
		}
	}
}

// heading is one heading of a page: its text and the fragment that names it.
type heading struct{ text, slug string }

// headingsOf lists the headings of a page: from its editor when it is open,
// else as last read. nil means not known yet; it is then being read.
func (p *Page) headingsOf(pagePath string) []heading {
	if ed := p.docs.EditorAt(pagePath); ed != nil {
		if wikifs.IsDeck(pagePath) {
			return slidesIn(ed.Source())
		}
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
		if wikifs.IsDeck(pagePath) {
			p.heads[pagePath] = slidesIn(string(pk.Data))
			return
		}
		p.heads[pagePath] = headingsIn(editors.MarkdownFlavor{FrontMatter: true}.Parse(string(pk.Data)))
	})
	return nil
}

// headingsIn lists the headings of a document that a link can lead to, with the
// fragments glimmer finds them by.
func headingsIn(doc editors.Node) []heading {
	out := []heading{}
	for _, h := range editors.Headings(doc) {
		if h.Anchor != "" {
			out = append(out, heading{h.Text, h.Anchor})
		}
	}
	return out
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

// listedTarget is resolveHref for a page the link surely leads to.
func (p *Page) listedTarget(from, href string, pages []wikifs.Page) (string, bool) {
	at, ok := resolveHref(from, href, pages)
	return at, ok && p.wiki.SureLink(from, at)
}

// linkTarget is the page a link written in the page at from leads to, as far as it is
// known here: from the list of pages, else from the server's earlier answer. known
// with "" is a link that leads nowhere.
func (p *Page) linkTarget(from, href string) (pagePath string, known bool) {
	if at, ok := p.listedTarget(from, href, p.pages()); ok {
		return at, true
	}
	return p.wiki.LinkTarget(p.ref, from, href)
}

// resolve finds the page a link written in the page at from leads to, asking the
// server when pages, the list of them, does not have it. done runs unless another draft
// is shown by then.
//
// **On a link that leads to no page:** fs.ErrNotExist.
func (p *Page) resolve(from, href string, pages []wikifs.Page, done func(pagePath string, err error)) {
	if at, ok := p.listedTarget(from, href, pages); ok {
		done(at, nil)
		return
	}
	if at := "/" + wikifs.SlugFromHref(href); wikifs.IsGuidePath(at) {
		done(at, nil) // only an address of the page names a guide file, and opening it says what is wrong
		return
	}
	view := p.view
	p.wiki.ResolveLink(p.ref, from, href, func(at string, err error) {
		if p.view == view {
			done(at, err)
		}
	})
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
	if wikifs.IsDataFile(h) || wikifs.IsAttachment(h) {
		if d, err := url.PathUnescape(h); err == nil {
			h = d
		}
		return path.Clean("/" + h)
	}
	slug := wikifs.SlugFromHref(h)
	if d, err := url.PathUnescape(slug); err == nil {
		slug = d
	}
	if slug == "" {
		return "/_index.md"
	}
	return wikifs.SlugPath(slug)
}

// linksTo is what rows of the menu become when they are dragged into the page at from:
// a link with the title for a page, and for a folder that has one, its page; the
// picture for a picture; a link for any other file. Several make a list. A folder
// without a page adds nothing.
func (p *Page) linksTo(from string, rows []files.FileEntry) string {
	var out []string
	for _, row := range rows {
		at := row.Path
		if row.IsDir {
			at = path.Join(at, "_index.md")
			if !slices.ContainsFunc(p.pages(), func(pg wikifs.Page) bool { return pg.Path == at }) {
				continue
			}
		}
		switch strings.ToLower(path.Ext(at)) {
		case ".md":
			out = append(out, markdownLink(p.PageTitle(at), p.wiki.LinkTo(from, at)))
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg", ".avif":
			name := strings.TrimSuffix(path.Base(at), path.Ext(at))
			out = append(out, "!"+markdownLink(name, "/"+strings.TrimPrefix(at, "/")))
		default:
			out = append(out, markdownLink(path.Base(at), "/"+strings.TrimPrefix(at, "/")))
		}
	}
	if len(out) > 1 {
		return "- " + strings.Join(out, "\n- ")
	}
	return strings.Join(out, "")
}

// markdownLink writes a link; text shows as it is.
func markdownLink(text, target string) string {
	text = strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`, "*", `\*`, "_", `\_`, "`", "\\`", "<", `\<`).Replace(text)
	return "[" + text + "](" + strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29").Replace(target) + ")"
}
