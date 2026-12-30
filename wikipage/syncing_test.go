package wikipage

import (
	"strings"
	"testing"

	"example.com/garnish/app/servedpage"
	"example.com/garnish/wikipage/wikifake"
)

func (r *rig) hasPage(draft, file string) bool {
	_, ok := r.srv.Page(draft, file)
	return ok
}

// A change is taken back after a question, but a deleted page comes back without one, and
// a page that is new in the draft is gone.
func TestUndoAChange(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) {
		s.Pages["d1"]["about.md"] = doc("About us", "Other words.")
		s.Pages["d1"]["new.md"] = doc("New page", "Text.")
		delete(s.Pages["d1"], "guides/tools.md")
	}})
	r.draft("d1")
	r.page("/about.md")
	undo := func(path, status string) {
		r.does("undo_change", servedpage.Args{"draft": "d1", "path": path, "status": status, "title": "it"})
	}
	undo("about.md", "M")
	contains(t, "question", r.text("wiki-ask-body"), "as it is published")
	r.press("wiki-ask-ok")
	r.until("the published text", func() bool {
		return r.p.active == "/about.md" && r.p.docs.EditorAt("/about.md") != nil && strings.Contains(r.ed().Source(), "Who we are.")
	})
	undo("guides/tools.md", "D")
	r.until("the deleted page", func() bool { return r.hasPage("d1", "guides/tools.md") })
	undo("new.md", "A")
	contains(t, "question", r.text("wiki-ask-body"), "will be deleted")
	r.press("wiki-ask-ok")
	r.until("it to be gone", func() bool { return !r.hasPage("d1", "new.md") })
}
