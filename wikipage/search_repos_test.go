package wikipage

import (
	"testing"

	"example.com/garnish/wikipage/wikifake"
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
