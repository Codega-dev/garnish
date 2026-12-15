package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// An app URL in a wiki page ("#/tickets/<id>") is opened by the editor
// through the router; the Wiki page's link handler leaves it alone: the
// current page stays and no browser opens.
func TestWikiIgnoresAppLink(t *testing.T) {
	var opened []string
	browser.SetOpener(func(url string) error { opened = append(opened, url); return nil })
	t.Cleanup(func() { browser.SetOpener(nil) })

	w := NewWiki()
	tree, _ := core.FindByID(w, "wikiTree").(*inputs.Tree)
	editor, _ := core.FindByID(w, "wiki-viewer").(*editors.Editor)
	if tree == nil || editor == nil {
		t.Fatal("wiki page has no wikiTree or wiki-viewer")
	}
	w.curSlug = "guide"

	for _, href := range []string{"#/tickets/t-1", "#/tickets/b-1/comments/c2"} {
		target := core.ClassifyLink(href)
		if target.Kind != core.LinkApp {
			t.Fatalf("ClassifyLink(%q).Kind = %v, want LinkApp", href, target.Kind)
		}
		w.followLink(tree, editor, target)
		if w.curSlug != "guide" {
			t.Errorf("%s: current wiki page = %q, want guide unchanged", href, w.curSlug)
		}
	}
	if len(opened) != 0 {
		t.Errorf("app links opened the browser: %v", opened)
	}
}
