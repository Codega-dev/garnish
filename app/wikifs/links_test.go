package wikifs

import "testing"

func TestSlugFromHref(t *testing.T) {
	cases := map[string]string{
		"other-page":          "other-page",
		"./notes/intro":       "notes/intro",
		"/getting-started":    "getting-started",
		"page.md":             "page",
		"wiki://deep/slug":    "deep/slug",
		"guide#section":       "guide",
		"guide?ref=nav":       "guide",
		"wiki://x.md#frag":    "x",
		"omni://dataset/rows": "",
		"git://repo/file":     "",
		"   ":                 "",
		"/guides/setup/":      "guides/setup",
		"/guides/":            "guides",
		"/":                   "",
	}
	for in, want := range cases {
		if got := SlugFromHref(in); got != want {
			t.Errorf("SlugFromHref(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanURLAndPaths(t *testing.T) {
	cases := map[string]string{
		"guides/setup":  "/guides/setup/",
		"guides/_index": "/guides/",
		"guides/index":  "/guides/",
		"_index":        "/",
		"faq":           "/faq/",
	}
	for in, want := range cases {
		if got := CleanURL(in); got != want {
			t.Errorf("CleanURL(%q) = %q, want %q", in, got, want)
		}
	}
	if Slug("/dir/pågé.md") != "dir/pågé" || SlugPath("dir/pågé") != "/dir/pågé.md" {
		t.Error("slug and path do not round trip")
	}
	if AnchorFromHref("/a#b c ") != "b c" || AnchorFromHref("/a") != "" {
		t.Error("anchor")
	}
}

func TestPageForHref(t *testing.T) {
	pages := []Page{{Slug: "_index"}, {Slug: "guides/_index"}, {Slug: "guides/setup"}}
	cases := map[string]string{"/": "_index", "/guides/": "guides/_index", "guides/setup.md#x": "guides/setup", "/nope/": "", "git://x": "", "": ""}
	for in, want := range cases {
		p, ok := PageForHref(in, pages)
		if p.Slug != want || ok != (want != "") {
			t.Errorf("PageForHref(%q) = %q %v", in, p.Slug, ok)
		}
	}
}
