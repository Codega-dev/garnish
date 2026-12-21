package pages

import (
	"reflect"
	"testing"

	"example.com/garnish/app/server/gql"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

func seedWikiLinks(w *Wiki) {
	w.nodeSlug = map[*inputs.TreeNode]string{}
	root := &inputs.TreeNode{Label: "root", Expanded: true}
	w.appendTreeNodes(root, wikiPageNode{Slug: "guides/_index", Title: "Guides", Children: []wikiPageNode{{Slug: "guides/setup", Title: "Setup"}}})
	w.appendTreeNodes(root, wikiPageNode{Slug: "faq", Title: "FAQ"})
}

func TestWikiLinkSuggestions(t *testing.T) {
	w := NewWiki()
	seedWikiLinks(w)

	got := w.SuggestLinks("set", 20)
	want := []editors.LinkSuggestion{{Target: "/guides/setup/", Title: "Setup"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SuggestLinks(set) = %#v, want %#v", got, want)
	}

	got = w.SuggestLinks("/g", 20)
	want = []editors.LinkSuggestion{
		{Target: "/guides/", Title: "Guides"},
		{Target: "/guides/setup/", Title: "Setup"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SuggestLinks(/g) = %#v, want %#v", got, want)
	}

	got = w.SuggestLinks("", 2)
	want = []editors.LinkSuggestion{
		{Target: "/faq/", Title: "FAQ"},
		{Target: "/guides/", Title: "Guides"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SuggestLinks(\"\") = %#v, want %#v", got, want)
	}
}

func TestWikiCheckLink(t *testing.T) {
	w := NewWiki()
	seedWikiLinks(w)

	cases := []struct {
		target string
		want   string
	}{
		{"/guides/setup/", ""},
		{"/guides/", ""},
		{"/guides/setup/#x", ""},
		{"#anything", ""},
		{"https://x.test", ""},
		{"mailto:a@b.test", ""},
		{"/", ""},
		{"/nope/", "No page at /nope/."},
		{"mailto:ab", "That email address has no @."},
	}
	for _, c := range cases {
		if got := w.CheckLink(c.target); got != c.want {
			t.Errorf("CheckLink(%q) = %q, want %q", c.target, got, c.want)
		}
	}
}

func TestWikiAppURL(t *testing.T) {
	cases := []struct {
		href string
		want string
	}{
		{"/setup/install/", "#/wiki/setup/install"},
		{"/setup/install#steps", "#/wiki/setup/install#steps"},
		{"install.md", "#/wiki/install"},
		{"/", "#/wiki/"},
		{"git://repo/x", ""},
	}
	for _, c := range cases {
		if got := wikiAppURL(c.href); got != c.want {
			t.Errorf("wikiAppURL(%q) = %q, want %q", c.href, got, c.want)
		}
	}
}

func TestWikiViewerHasLinkSource(t *testing.T) {
	w := NewWiki()
	w.Wire(gql.New("http://example.com/query", "k"))
	editor, _ := core.FindByID(w, "wiki-viewer").(*editors.Editor)
	if editor == nil {
		t.Fatal("wiki page has no wiki-viewer")
	}
	flavor, ok := editor.Flavor.(editors.MarkdownFlavor)
	if !ok {
		t.Fatalf("flavor is %T, want editors.MarkdownFlavor", editor.Flavor)
	}
	if flavor.Links != w {
		t.Errorf("viewer flavor Links = %v, want %v", flavor.Links, w)
	}
}
