package pages

import (
	"regexp"
	"sort"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// Compile-time interface assertions: *Wiki is both a link source (page
// suggestions while typing a markdown link) and a link checker (target
// validation in the link dialog).
var (
	_ editors.LinkSource  = (*Wiki)(nil)
	_ editors.LinkChecker = (*Wiki)(nil)
)

// schemeRe matches a URI scheme at the start of a link target, per the
// link-checker rule ("^[A-Za-z][A-Za-z0-9+.-]*:").
var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// linkEntries collects one suggestion per in-memory page. nodeSlug is the Wiki's
// map of sidebar node -> slug, so iterating it gives every page the wiki knows
// about; this is the source LinkSource requires (no extra fetch).
func (w *Wiki) linkEntries() []editors.LinkSuggestion {
	out := make([]editors.LinkSuggestion, 0, len(w.nodeSlug))
	for node, slug := range w.nodeSlug {
		out = append(out, editors.LinkSuggestion{
			Target: wikiCleanURL(slug),
			Title:  node.Label,
		})
	}
	return out
}

// SuggestLinks returns at most limit wiki pages matching query. Matching is
// case-insensitive on the title and case-sensitive on the target (targets are
// already lowercase riki URLs). Entries whose Target starts with the query come
// first, then the rest, each group sorted by Target ascending. An empty query
// matches everything.
func (w *Wiki) SuggestLinks(query string, limit int) []editors.LinkSuggestion {
	q := strings.ToLower(strings.TrimSpace(query))

	entries := w.linkEntries()
	var starts, rest []editors.LinkSuggestion
	for _, e := range entries {
		titleLower := strings.ToLower(e.Title)
		if q == "" || strings.Contains(e.Target, q) || strings.Contains(titleLower, q) {
			if strings.HasPrefix(e.Target, q) {
				starts = append(starts, e)
			} else {
				rest = append(rest, e)
			}
		}
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i].Target < starts[j].Target })
	sort.Slice(rest, func(i, j int) bool { return rest[i].Target < rest[j].Target })

	out := append([]editors.LinkSuggestion{}, starts...)
	out = append(out, rest...)
	if limit >= 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// CheckLink reports whether target names a wiki page (or is otherwise fine).
// It returns "" when the target needs no notice, else one short sentence.
func (w *Wiki) CheckLink(target string) string {
	t := strings.TrimSpace(target)
	if t == "" {
		return ""
	}
	// Scheme-bearing targets (http(s), mailto, ...) are not wiki pages; only
	// mailto without an @ is flagged.
	if m := schemeRe.FindString(t); m != "" {
		scheme := strings.ToLower(strings.TrimSuffix(m, ":"))
		if scheme == "mailto" && !strings.Contains(t, "@") {
			return "That email address has no @."
		}
		return ""
	}
	// Same-page heading links are validated in a later Epic.
	if strings.HasPrefix(t, "#") {
		return ""
	}
	// Drop fragment and query for resolution, but keep the path as written for
	// the notice.
	pathPart := t
	if i := strings.IndexByte(pathPart, '#'); i >= 0 {
		pathPart = pathPart[:i]
	}
	if i := strings.IndexByte(pathPart, '?'); i >= 0 {
		pathPart = pathPart[:i]
	}
	pathPart = strings.TrimSpace(pathPart)
	if pathPart == "/" {
		return ""
	}
	slug := w.resolveSlug(wikiSlugFromHref(t))
	if w.nodeForSlug(slug) != nil {
		return ""
	}
	return "No page at " + pathPart + "."
}

// wikiAppURL turns a wiki page link into the app URL that opens that page in
// the Wiki: "#/wiki/<slug>" plus "#<heading>" when the href carries a
// fragment, "#/wiki/" for the root page "/", and "" for a target that is not
// a wiki page link.
func wikiAppURL(href string) string {
	pathPart := strings.TrimSpace(href)
	if i := strings.IndexByte(pathPart, '#'); i >= 0 {
		pathPart = pathPart[:i]
	}
	if i := strings.IndexByte(pathPart, '?'); i >= 0 {
		pathPart = pathPart[:i]
	}
	slug := wikiSlugFromHref(href)
	if slug == "" {
		if pathPart != "/" {
			return ""
		}
		return "#/wiki/"
	}
	url := "#/wiki/" + slug
	if anchor := wikiAnchorFromHref(href); anchor != "" {
		url += "#" + anchor
	}
	return url
}

// OpenHref opens an internal page link in the Wiki, resolving the tree and
// viewer and following the link through openWikiHref. It does nothing while
// the Wiki has no client (not yet wired).
func (w *Wiki) OpenHref(href string) {
	if w.client == nil {
		return
	}
	tree, _ := core.FindByID(w, "wikiTree").(*inputs.Tree)
	editor, _ := core.FindByID(w, "wiki-viewer").(*editors.Editor)
	if tree == nil || editor == nil {
		return
	}
	w.openWikiHref(tree, editor, href)
}
