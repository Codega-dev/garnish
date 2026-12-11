package pages

import "testing"

func TestWikiSlugFromHref(t *testing.T) {
	t.Parallel() // pure string logic; no shared state
	cases := map[string]string{
		"other-page":          "other-page",
		"./notes/intro":       "notes/intro",
		"/getting-started":    "getting-started",
		"page.md":             "page",
		"wiki://deep/slug":    "deep/slug",
		"guide#section":       "guide",
		"guide?ref=nav":       "guide",
		"wiki://x.md#frag":    "x",
		"omni://dataset/rows": "", // non-wiki scheme is out of the wiki page's scope
		"git://repo/file":     "",
		"   ":                 "",
	}
	for in, want := range cases {
		if got := wikiSlugFromHref(in); got != want {
			t.Errorf("wikiSlugFromHref(%q) = %q, want %q", in, got, want)
		}
	}
}
