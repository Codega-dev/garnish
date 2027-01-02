//go:build wikireal

package wikipage

import (
	"strings"

	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// restores follows the published page back: Rita reads what it was, Eli puts it into a
// draft of his own, and nothing published changes.
func (s *story) restores() {
	const page, file = "/guides/watch.md", "guides/watch.md"
	now := s.srv.Published(file)
	past := func(r *rig) {
		r.Helper()
		r.page(page)
		r.pick("Page history…")
		r.until("the versions", func() bool { return r.p.lookup("wiki-past-list") != nil && len(r.rows("wiki-past-list")) == 2 })
		r.row(r.widget("wiki-past-list").(*inputs.Tree), r.rows("wiki-past-list")[1])
		r.press("wiki-past-open")
		r.until("the old page", func() bool { return r.p.lookup("wiki-version-page") != nil })
		if src := r.widget("wiki-version-page").(*editors.Editor).Source(); strings.Contains(src, "great light") || !strings.Contains(src, "light") {
			r.Errorf("the page as it was: %q", src)
		}
		r.shot("6-an-earlier-version")
		r.press("wiki-version-back")
	}
	past(s.rita)
	if !s.rita.visible("wiki-past-open") || s.rita.visible("wiki-past-restore") {
		s.Error("a reader is offered to restore, or cannot open the version")
	}
	s.rita.press("wiki-past-close")

	eli := s.eli
	past(eli)
	eli.press("wiki-past-restore")
	eli.press("wiki-ask-ok")
	eli.until("the draft with the old text", func() bool {
		return eli.p.ref != "" && eli.p.active == page && !strings.Contains(eli.ed().Source(), "great light")
	})
	if s.srv.Published(file) != now {
		s.Error("restoring changed the published page")
	}
	draft := string(eli.p.ref)
	s.srv.Must("eli", "draft.discard", map[string]any{"draft": draft}, nil)
	eli.until("the draft to be gone", func() bool { return strings.HasPrefix(eli.notice(), "This draft is gone") })
	eli.action("Go to the published pages")
	eli.until("the published pages", func() bool { return eli.p.ref == "" && eli.p.active != "" })
}
