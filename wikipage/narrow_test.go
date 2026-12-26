package wikipage

import (
	"strings"
	"testing"

	"example.com/garnish/docpage"
	"github.com/ricochet2200/glimmer/core"
)

// On a phone the document, the pages and the comments have the whole width in turn,
// and the buttons for it are there only then.
func TestNarrow(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	wide := core.FindByID(r.p, "files-page-explorer").Bounds()
	if r.visible("wiki-show-pages") || r.visible("files-explorer-close") {
		t.Error("a wide page offers to turn to its parts")
	}

	r.w = 390
	r.frame()
	r.frame()
	r.until("the narrow bar", func() bool { return r.visible("wiki-show-pages") })
	r.frame()
	for _, id := range []string{"wiki-draft-pick", "wiki-show-comments", "wiki-more"} {
		if b := r.widget(id).Bounds(); b.W <= 0 || b.X < 0 || b.X+b.W > r.w {
			t.Errorf("%s is at %v", id, b)
		}
	}
	if got := r.text("wiki-status-below"); got == "" || !r.visible("wiki-status-below") {
		t.Errorf("no status below the bar: %q", got)
	}
	if w := r.ed().Bounds().W; w < 330 {
		t.Errorf("the document is %d wide", w)
	}

	r.press("wiki-show-pages")
	r.frame()
	if b := core.FindByID(r.p, "files-page-explorer").Bounds(); b.W != r.w || r.visible("wiki-more") {
		t.Errorf("the pages are %v", b)
	}
	r.press("files-explorer-close")
	r.press("wiki-show-pages")
	r.row(r.p.docs.Explorer().Tree, "About us")
	r.showing("/about.md")
	if r.p.docs.Shown() != docpage.PartDocument {
		t.Error("choosing a page does not show it")
	}

	comments := core.FindByID(r.p, "editor-/about.md-comments")
	r.press("wiki-show-comments")
	r.frame()
	if b := comments.Bounds(); b.W != r.w || !comments.Base().IsVisible() {
		t.Errorf("the comments are %v", b)
	}
	r.press("wiki-show-comments")

	r.w = 1280
	r.frame()
	r.frame()
	if now := core.FindByID(r.p, "files-page-explorer").Bounds(); now != wide {
		t.Errorf("wide again, the pages are %v and were %v", now, wide)
	}
	if strings.TrimSpace(r.text("wiki-status")) == "" || r.visible("wiki-show-pages") || comments.Bounds().W != 320 {
		t.Errorf("the bar or the comments (%v) are still a phone's", comments.Bounds())
	}
}
