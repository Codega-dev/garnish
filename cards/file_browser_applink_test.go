package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
)

// An app URL in a document ("#/tickets/<id>") is opened by the editor
// through the router; the file browser's link handler resolves it as no
// file and opens no browser.
func TestFileBrowserIgnoresAppLink(t *testing.T) {
	var opened []string
	browser.SetOpener(func(url string) error { opened = append(opened, url); return nil })
	t.Cleanup(func() { browser.SetOpener(nil) })

	fb := newFileBrowser()
	m := files.NewMemFS()
	m.Seed(map[string]string{"/doc.md": "x", "/tickets/t-1": "not a ticket"})
	fb.SetFS(m)

	for _, href := range []string{"#/tickets/t-1", "#/tickets/b-1/comments/c2"} {
		target := core.ClassifyLink(href)
		if target.Kind != core.LinkApp {
			t.Fatalf("ClassifyLink(%q).Kind = %v, want LinkApp", href, target.Kind)
		}
		fb.followLink("/doc.md", target)
	}
	if len(fb.tabPaths) != 0 {
		t.Errorf("app links opened tabs: %v", fb.tabPaths)
	}
	if len(opened) != 0 {
		t.Errorf("app links opened the browser: %v", opened)
	}
}
