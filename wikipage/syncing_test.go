package wikipage

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/wikifs"
	"example.com/garnish/wikipage/wikifake"
)

const syncItem = "Bring in published changes"

func (r *rig) syncAnswers(list ...map[string]any) {
	i := 0
	r.srv.With(func() {
		r.srv.Answer = func(op string, _ map[string]any) (int, any, bool) {
			if op != "draft.sync" || i >= len(list) {
				return 0, nil, false
			}
			i++
			return http.StatusOK, list[i-1], true
		}
	})
}

func (r *rig) hasPage(draft, file string) bool {
	_, ok := r.srv.Page(draft, file)
	return ok
}

func TestSync(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.page("/about.md")
	r.menu(syncItem)
	r.until("up to date", func() bool { return strings.Contains(r.note(draftTopic+"d1").Text, "already has everything") })

	// Clean pages take the new text.
	r.syncAnswers(map[string]any{"status": "synced", "head": "h2", "suggestions": []any{map[string]any{"path": "about.md", "count": 2, "published": 2}}})
	r.srv.With(func() { r.srv.Pages["d1"]["about.md"] = doc("About us", "Who we are now.") })
	r.menu(syncItem)
	r.until("what is left to do", func() bool { return strings.Contains(r.notice(), "published text is suggested beside it") })
	r.until("the new text", func() bool { return strings.Contains(r.ed().Source(), "are now") })
	if got := r.rows("wiki-notice-list"); !slices.Equal(got, []string{"About us: suggested edits"}) {
		t.Errorf("rows = %q", got)
	}
	r.action("Close")

	r.syncAnswers(map[string]any{"status": "unresolved", "suggestions": []any{map[string]any{"path": "guides/setup.md", "count": 1}}})
	r.menu(syncItem)
	r.until("the refusal", func() bool { return strings.Contains(r.notice(), "from the last time first") })
	r.action("Show the first")
	r.showing("/guides/setup.md")
}

// A publish that meets a conflict leads to the sync.
func TestConflictLeadsToSync(t *testing.T) {
	r := open(t, setup{})
	r.draft("d1")
	r.p.general = r.p.refusedPublish("d1", wikifs.PublishResult{Status: wikifs.StatusConflict, Conflicts: []wikifs.ConflictFile{{Path: "/about.md"}}}, nil)
	r.p.sync()
	r.frame()
	r.action(syncItem)
	r.until("the sync", func() bool { return len(r.srv.Requests("draft.sync")) == 1 })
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
