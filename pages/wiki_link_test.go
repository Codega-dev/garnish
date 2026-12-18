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
		"/guides/setup/":      "guides/setup",
		"/guides/":            "guides",
		"/":                   "",
	}
	for in, want := range cases {
		if got := wikiSlugFromHref(in); got != want {
			t.Errorf("wikiSlugFromHref(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWikiCleanURL(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"guides/setup":  "/guides/setup/",
		"guides/_index": "/guides/",
		"guides/index":  "/guides/",
		"_index":        "/",
		"faq":           "/faq/",
	}
	for in, want := range cases {
		if got := wikiCleanURL(in); got != want {
			t.Errorf("wikiCleanURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWikiFollowsCleanURLs(t *testing.T) {
	pages := map[string]string{
		"guides/_index": "# Guides",
		"guides/setup":  "# Setup",
		"_index":        "# Home",
	}
	f := newAnchorFixture(t, pages, nil)
	f.seedNodes("_index", "guides/_index", "guides/setup")

	f.follow("/guides/")
	f.waitBody(t, "# Guides")

	f.follow("/guides/setup/")
	f.waitBody(t, "# Setup")

	f.follow("/")
	f.waitBody(t, "# Home")
}
