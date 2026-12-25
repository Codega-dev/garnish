package wikifs

import (
	"net/url"
	"strings"
)

// Slug is a page path without its leading slash and .md: "dir/page".
func Slug(p string) string {
	return strings.TrimSuffix(strings.TrimPrefix(p, "/"), ".md")
}

// SlugPath is the FS path of the page a slug names.
func SlugPath(slug string) string { return "/" + strings.Trim(slug, "/") + ".md" }

// CleanURL turns a slug into its clean URL: "/dir/page/" for a page, "/dir/"
// for a folder page (_index or index) and "/" for the root.
func CleanURL(slug string) string {
	slug = strings.TrimSpace(slug)
	switch {
	case slug == "_index" || slug == "index":
		return "/"
	case strings.HasSuffix(slug, "/_index"):
		return "/" + strings.TrimSuffix(slug, "/_index") + "/"
	case strings.HasSuffix(slug, "/index"):
		return "/" + strings.TrimSuffix(slug, "/index") + "/"
	default:
		return "/" + slug + "/"
	}
}

// SlugFromHref reduces an internal link to a slug: fragment, query, a "wiki://"
// scheme, a leading "./" or "/", a trailing "/" and ".md" are dropped. It is ""
// for the root and for any other custom scheme.
func SlugFromHref(href string) string {
	s := hrefPath(href)
	switch {
	case strings.HasPrefix(s, "wiki://"):
		s = strings.TrimPrefix(s, "wiki://")
	case strings.Contains(s, "://"):
		return ""
	}
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimPrefix(s, "/")
	s = strings.TrimSuffix(s, ".md")
	s = strings.TrimSuffix(s, "/")
	return strings.TrimSpace(s)
}

// AnchorFromHref is the part of a link after its first "#", or "".
func AnchorFromHref(href string) string {
	_, a, _ := strings.Cut(strings.TrimSpace(href), "#")
	return strings.TrimSpace(a)
}

// hrefPath is a link without its fragment and query.
func hrefPath(href string) string {
	s := strings.TrimSpace(href)
	if i := strings.IndexAny(s, "#?"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// PageForHref finds the page an internal link leads to among pages: the page
// itself, else its folder page (_index, then index); "/" is the root page. A
// percent-encoded link is also tried decoded.
func PageForHref(href string, pages []Page) (Page, bool) {
	slug := SlugFromHref(href)
	var candidates []string
	switch {
	case hrefPath(href) == "/":
		candidates = []string{"_index", "index"}
	case slug == "":
		return Page{}, false
	default:
		names := []string{slug}
		if d, err := url.PathUnescape(slug); err == nil && d != slug {
			names = append(names, d)
		}
		for _, n := range names {
			candidates = append(candidates, n, n+"/_index", n+"/index")
		}
	}
	for _, c := range candidates {
		for _, p := range pages {
			if p.Slug == c {
				return p, true
			}
		}
	}
	return Page{}, false
}
