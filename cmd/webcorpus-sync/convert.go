package main

import (
	"net/url"
	"strings"

	readability "codeberg.org/readeck/go-readability/v2"
	md "github.com/JohannesKaufmann/html-to-markdown"
	"github.com/JohannesKaufmann/html-to-markdown/plugin"
	"github.com/PuerkitoBio/goquery"
	xhtml "golang.org/x/net/html"
)

// mdConverter renders cleaned HTML as markdown: headings, fences, lists
// survive by default; GitHubFlavored adds tables, strikethrough, and task
// lists — the structures docs pages actually use. One shared converter —
// rules are deterministic, nothing per-page is configured.
var mdConverter = md.NewConverter("", true, nil).Use(plugin.GitHubFlavored()) //nolint:gochecknoglobals

// pageToMarkdown extracts a page's usable content and renders it as
// markdown. Readability finds the article body on prose pages; index and
// catalog pages are not articles, so a readability miss falls back to the
// <main>/<article> element (then body minus chrome). Either way the result
// is real markdown — headings, code fences, tables — never tag-stripped
// flat text, which would starve the splitter of structure.
func pageToMarkdown(pageURL, html string) (title, out string, err error) {
	u, perr := url.Parse(pageURL)
	if perr != nil {
		u = &url.URL{}
	}
	var clean string
	if art, rerr := readability.FromReader(strings.NewReader(html), u); rerr == nil && art.Node != nil {
		if inner, ierr := stripChrome(art.Node); ierr == nil && strings.TrimSpace(inner) != "" {
			clean = inner
			title = strings.TrimSpace(art.Title())
		}
		if clean != "" && tablesLost(html, clean) {
			// Readability unwraps every table as layout, even real data
			// tables — and the table-heavy pages (NNG data-tables!) are
			// exactly where structure matters. Fall back to main-element
			// extraction, which keeps table tags for the converter.
			clean = ""
		}
	}
	if clean == "" {
		clean, title = fallbackMain(html)
	}
	converted, cerr := mdConverter.ConvertString(clean)
	if cerr != nil {
		return "", "", cerr
	}
	mdText := strings.TrimSpace(converted)
	if mdText == "" {
		return "", "", errEmptyContent
	}
	if title != "" && !strings.HasPrefix(mdText, "# ") {
		mdText = "# " + title + "\n\n" + mdText
	}
	return title, mdText, nil
}

// errEmptyContent reports a page that yielded no convertible text.
var errEmptyContent = errorString("no convertible content")

type errorString string

func (e errorString) Error() string { return string(e) }

// chrome lists elements that never carry article content, on either path.
const chrome = "script, style, nav, header, footer, aside, form, " +
	"[role=navigation], [role=banner], [role=contentinfo], [role=complementary], [role=search]"

// stripChrome removes chrome elements from a readability node and renders
// its inner HTML. Readability unwraps most chrome itself, but nav text and
// friends survive often enough to pollute the index, so both paths strip.
func stripChrome(node *xhtml.Node) (string, error) {
	doc := goquery.NewDocumentFromNode(node)
	doc.Find(chrome).Remove()
	inner, err := doc.Html()
	if err != nil || strings.TrimSpace(stripTags(inner)) == "" {
		var b strings.Builder
		if rerr := xhtml.Render(&b, node); rerr != nil {
			return "", rerr
		}
		return b.String(), nil
	}
	return inner, nil
}

// tablesLost reports whether table elements present in the raw page are
// gone from the cleaned HTML: readability unwraps tables it deems layout,
// which is fatal for data-table pages.
func tablesLost(raw, clean string) bool {
	return strings.Count(strings.ToLower(raw), "<table") >
		strings.Count(strings.ToLower(clean), "<table")
}

// fallbackMain extracts the main element for pages readability rejects
// (catalogs, indexes): it scores main, article, role=main, and body by
// text yield and takes the richest, always minus chrome (see chrome above).
// Richest-wins matters because component docs (MUI) keep card grids outside
// <main>: first-nonempty would take a 1.5K stub over 4.7K of content.
func fallbackMain(html string) (clean, title string) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return "", ""
	}
	title = strings.TrimSpace(doc.Find("title").First().Text())
	doc.Find(chrome).Remove()
	best, bestLen := "", 0
	for _, sel := range []string{"main", "article", "[role=main]", "body"} {
		s := doc.Find(sel).First()
		if s.Length() == 0 {
			continue
		}
		if h, herr := s.Html(); herr == nil {
			if n := len(strings.TrimSpace(stripTags(h))); n > bestLen {
				best, bestLen = h, n
			}
		}
	}
	return best, title
}

// stripTags is a emptiness probe only, never a converter.
func stripTags(h string) string {
	var b strings.Builder
	inTag := false
	for _, r := range h {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	return b.String()
}
