package wikipage

import (
	"net/http"
	"testing"

	"example.com/garnish/wikipage/wikifake"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// A repository that is chosen in the search is searched in the person's language from the
// first time on, before its list of pages says which languages it has.
func TestSearchInAnotherRepository_InTheSameLanguage(t *testing.T) {
	r := open(t, setup{
		opts: Options{Routes: &Routes{}},
		srv: func(s *wikifake.Server) {
			threeLanguages(searchOfRepos(s, nil))
			threeLanguages(s)
		},
		early: func(p *Page) { _ = p.remembered().Set(languageKey, "de"); p.wiki.SetLanguage("de") },
	})
	r.until("the languages", r.p.HasLanguages)
	r.p.OpenSearch("rope")
	r.until("the choice", func() bool { return r.searchChoice() != nil })
	r.chooseToSearch("The yard")
	r.until("the search in the yard", func() bool { return len(r.srv.Requests("search.query")) > 1 })
	for _, q := range r.srv.Requests("search.query") {
		if q.Body["lang"] != "de" {
			t.Errorf("in %q it looks in the language %v", q.Body["repo"], q.Body["lang"])
		}
	}
}

// What is being typed in the search stays when the choice of a repository comes or goes.
func TestSearchKeepsWhatIsTypedWhenTheRepositoriesChange(t *testing.T) {
	var y *wikifake.Server
	r := open(t, setup{srv: func(s *wikifake.Server) {
		y = searchOfRepos(s, nil)
		y.Access = map[string]any{"read": false}
	}})
	r.showing("/_index.md")
	r.p.OpenSearch("rope")
	r.until("the search", func() bool { return r.visible("wiki-search-served") && core.FindByID(r.p.search, "find") != nil })
	in := core.FindByID(r.p.search, "find").(*inputs.TextInput)
	r.tap("find")
	in.SetText("winch")
	r.srv.With(func() { y.Access = map[string]any{"read": true} })
	r.p.refresh()
	r.until("the choice", func() bool { return r.searchChoice() != nil })
	if in.Text() != "winch" {
		t.Errorf("the field has %q", in.Text())
	}
	r.srv.With(func() { y.Access = map[string]any{"read": false} })
	r.p.refresh()
	r.until("no choice", func() bool { return r.searchChoice() == nil })
	if in.Text() != "winch" {
		t.Errorf("then the field has %q", in.Text())
	}
}

// The choice says which repository is searched, also after a save that failed kept the
// person where they are.
func TestSearchInAnotherRepository_NotWithoutTheSave(t *testing.T) {
	r := open(t, setup{srv: func(s *wikifake.Server) { searchOfRepos(s, nil) }})
	r.draft("d1")
	r.page("/guides/setup.md")
	r.ed().InsertText(at(t, r.ed(), "Do", 0), "Now ")
	r.p.OpenSearch("rope")
	r.until("the choice", func() bool { return r.searchChoice() != nil })
	r.refuse("save_many", http.StatusBadGateway, "", "disk full")
	r.chooseToSearch("The yard")
	r.until("the question", func() bool { return r.isOpen("wiki-ask-dialog") })
	if got := r.searchChoice().Value(); got != firstRepoPick {
		t.Errorf("while it asks, the choice is %q", got)
	}
	r.press("wiki-ask-ok")
	r.until("the failure", func() bool { return len(r.srv.Requests("save_many")) > 0 && len(r.p.saving) == 0 })
	r.frame()
	if r.p.Repo() != "" || r.searchChoice().Value() != firstRepoPick {
		t.Errorf("it searches %q and says %q", r.p.Repo(), r.searchChoice().Value())
	}
}
