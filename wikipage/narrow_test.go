package wikipage

import (
	"strings"
	"testing"
	"time"

	"example.com/garnish/docpage"
	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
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
	if strings.TrimSpace(r.text("wiki-status")) == "" || r.visible("wiki-show-pages") || r.visible("wiki-show-comments") {
		t.Error("the bar is still a phone's")
	}
	if comments.Base().IsVisible() {
		t.Error("a page without comments shows their margin")
	}
	r.press("editor-/about.md-show-comments")
	r.frame()
	if comments.Bounds().W != 320 {
		t.Errorf("the comments beside the document are %v", comments.Bounds())
	}
}

// Whoever publishes from a phone has the draft's name, Publish and the menu in the
// bar, and the problems of the page below it.
func TestNarrowWithProblems(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	r.ed().SetSource(doc("About us", "See [tools](/guides/tols/)."))
	r.until("the finding", func() bool { return r.p.bar.pill.Errors() == 1 })
	wide := r.p.bar.pill
	r.w = 390
	r.frame()
	r.until("the narrow bar", func() bool { return r.visible("wiki-show-pages") })
	r.frame()
	end := 0
	for _, id := range []string{"wiki-draft-pick", "wiki-publish", "wiki-show-comments", "wiki-more"} {
		b := r.widget(id).Bounds()
		if b.X < end || b.X+b.W > r.w {
			t.Errorf("%s is at %v", id, b)
		}
		end = b.X + b.W
	}
	if w := r.widget("wiki-draft-pick").Bounds().W; w < 100 {
		t.Errorf("%d is no room for the draft's name", w)
	}
	pill := r.p.bar.pill
	if b := pill.Bounds(); pill == wide || wide.IsVisible() || pill.Errors() != 1 || !pill.IsVisible() || b.X+b.W > r.w {
		t.Errorf("the problems: %d at %v", pill.Errors(), b)
	}
	r.w = 1280
	r.frame()
	r.frame()
	if r.p.bar.pill != wide || wide.Errors() != 1 || !wide.IsVisible() || pill.IsVisible() {
		t.Error("wide again, the problems are not in the bar")
	}
}

// On a phone the chat covers the page: its button is in the menu, it can be closed, and
// following a link to a page shows the page.
func TestNarrowChat(t *testing.T) {
	r := open(t, setup{opts: Options{ChatPanel: func() core.Widget { return inputs.NewLabel("the-chat", "Ask me") }}})
	r.showing("/_index.md")
	covered := func() bool {
		b := r.widget("wiki-chat-sheet").Bounds()
		return b.X == 0 && b.W == r.w && !r.p.docs.IsVisible() && r.p.docs.Narrow()
	}
	r.w = 390
	r.until("the narrow bar", func() bool { return r.visible("wiki-show-pages") })
	if r.visible("wiki-ask") {
		t.Error("the button takes the draft picker's room")
	}
	r.menu("Ask the wiki")
	r.until("the chat", covered)
	r.press("wiki-chat-close")
	r.until("the page again", func() bool { return !covered() && r.p.docs.IsVisible() && r.ed().Bounds().W > 300 })
	r.menu("Ask the wiki")
	r.until("the chat again", covered)
	r.p.OpenHref("/about/")
	r.showing("/about.md")
	r.until("the page it leads to", func() bool { return !covered() && r.p.docs.IsVisible() })

	r.menu("Ask the wiki")
	r.until("the chat once more", covered)
	r.w = 1280
	r.until("both, side by side", func() bool {
		return r.p.docs.IsVisible() && r.widget("wiki-chat-sheet").Bounds().W == 420 && r.visible("wiki-ask") && !r.visible("wiki-chat-close")
	})
}

// A phone's dialogs are inside the window with all they hold, those of the plugin's pages
// too, and a wide page's are as they were built.
func TestNarrowDialogs(t *testing.T) {
	source := pluginPage(t, "page_history")
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Views = []map[string]string{{"kind": "page_history", "source": source}}
	}})
	r.draft("d1")
	type look struct{ list, side render.Rect }
	past := func() look {
		r.p.openHistory()
		r.until("the page", r.servedOpen)
		r.quiet(300 * time.Millisecond)
		defer r.press("wiki-past-close")
		for _, part := range []string{"list", "side", "close"} {
			if b := r.widget("wiki-past-" + part).Bounds(); b.W <= 0 || b.H <= 0 || b.X < 0 || b.Y < 0 || b.X+b.W > r.w || b.Y+b.H > r.h {
				t.Errorf("in %dx%d the %s is at %+v", r.w, r.h, part, b)
			}
		}
		return look{r.widget("wiki-past-list").Bounds(), r.widget("wiki-past-side").Bounds()}
	}
	r.w, r.h = 1280, 800
	r.quiet(100 * time.Millisecond)
	wide := past()
	r.w, r.h = 390, 844
	r.quiet(100 * time.Millisecond)
	if l := past(); l.list.W < 300 || l.side.W != l.list.W || l.side.Y < l.list.Y+l.list.H {
		t.Errorf("the list is at %+v and the rest at %+v", l.list, l.side)
	}
	r.p.Find("setup")
	r.quiet(100 * time.Millisecond)
	if b := r.widget("wiki-find-query").Bounds(); b.W < 300 || b.X+b.W > r.w {
		t.Errorf("the search field is at %+v", b)
	}
	r.press("wiki-find-close")
	r.w, r.h = 1280, 800
	r.quiet(100 * time.Millisecond)
	if l := past(); l != wide {
		t.Errorf("wide again, it is %+v and was %+v", l, wide)
	}
}

// A host with a button of its own for the chat gets no second one from the page.
func TestAHostsOwnChatButton(t *testing.T) {
	r := open(t, setup{opts: Options{OwnChatButton: true, ChatPanel: func() core.Widget { return inputs.NewLabel("the-chat", "Ask me") }}})
	r.showing("/_index.md")
	for _, it := range r.p.menuItems() {
		if it.Label == "Ask the wiki" {
			t.Error("the menu offers it")
		}
	}
	if r.visible("wiki-ask") || r.p.ChatShown() {
		t.Error("the page has a button, or shows the chat")
	}
	r.p.ToggleChat()
	r.until("the chat", func() bool { return r.p.ChatShown() && r.visible("the-chat") })
	r.p.ToggleChat()
	r.until("the chat to be gone", func() bool { return !r.p.ChatShown() })
}
