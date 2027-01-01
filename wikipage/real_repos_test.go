//go:build wikireal

package wikipage

import (
	"slices"
	"strings"
	"time"

	"github.com/ricochet2200/glimmer/browser"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// addsARepository gives the wiki a second repository, of which Rita, who only reads the
// first, and Eli are editors. Pat, who publishes the first, has no part in it.
func (s *story) addsARepository() {
	s.srv.AddRepository("yard", "The yard", map[string]string{
		"_index.md": doc("Yard", "The cranes are here."),
		"cranes.md": doc("Cranes", "Three of them."),
	}, "rita", "eli")

	browser.SetHistory(&fakeHistory{url: "#/", fn: func(string) {}})
	pat := s.enter("pat", Options{})
	pat.until("the repositories", func() bool { return pat.p.repos.in })
	if pat.visible("wiki-repo-pick") {
		s.Error("Pat is offered a repository of others")
	}
	pat.p.OpenHref("/yard/cranes/")
	pat.quiet(2 * time.Second)
	if pat.p.Repo() != "" || strings.Contains(pat.state(), "Three of them") {
		s.Errorf("Pat is in %q: %s", pat.p.Repo(), pat.state())
	}
	if s.searchesRepos(pat); pat.searchChoice() != nil {
		s.Error("Pat is offered to search a repository of others")
	}

	a, b := s.enter("rita", Options{}), s.enter("eli", Options{})
	together(a, b)
	for _, r := range []*rig{a, b} {
		r.until("the choice", func() bool { return r.visible("wiki-repo-pick") })
	}
	if a.visible("wiki-edit") {
		s.Error("Rita may edit the first repository")
	}
	if s.searchesRepos(a) {
		a.until("the choice in the search", func() bool { return a.searchChoice() != nil })
		a.shot("search-of-repositories")
		a.chooseToSearch("The yard")
		var hit *inputs.Link
		a.until("the page in the yard", func() bool {
			hit = nil
			if v := a.p.search.served.view; v != nil && a.p.Repo() == "yard" && a.searchChoice() != nil {
				for _, l := range inCards[*inputs.Link](v, "wiki-hit-title") {
					if l.Text == "Cranes" {
						hit = l
					}
				}
			}
			return hit != nil
		})
		a.still(hit)
		a.clickAt(hit.Bounds().X+5, hit.Bounds().Y+hit.Bounds().H/2)
		a.until("it to open there", func() bool { return a.p.Repo() == "yard" && a.p.active == "/cranes.md" })
		a.pickRepo(firstRepoPick)
		a.until("the first repository", func() bool { return a.p.Repo() == "" && a.p.active != "" })
	}
	for _, r := range []*rig{a, b} {
		r.pickRepo("yard")
		r.until("the yard", func() bool { return r.p.Repo() == "yard" && r.p.accessIn && r.p.draftsIn && r.p.active == "/_index.md" })
	}
	a.press("wiki-edit")
	a.fill("wiki-edit-name", "New crane")
	a.press("wiki-edit-ok")
	a.until("the draft", func() bool { return a.p.ref != "" && a.p.active != "" && a.ed().Editable() })
	const page = "/cranes.md"
	a.page(page)
	b.chooseDraft(a.p.ref, page) // it hears of it in the yard's own channel
	a.until("each to know of the other", func() bool { return a.p.docs.CoEditors(page) == 1 && b.p.docs.CoEditors(page) == 1 })
	a.typeAt("Three", 0, "Now: ")
	b.until("Rita's typing", func() bool { return strings.Contains(b.ed().Source(), "Now: Three") })
	a.shot("second-repository")
	a.pick("Save all")
	a.saved()

	a.p.OpenDrafts()
	a.until("the tabs", func() bool { return slices.Contains(a.tabs(), "[The yard 1]") })
	a.shot("second-repository-drafts")
}

// searchesRepos has r look for the cranes, which are in the yard only. It says whether the
// plugin's page has room for the choice of a repository: not every version has.
func (s *story) searchesRepos(r *rig) bool {
	r.p.OpenSearch("Cranes")
	r.until("the search", func() bool { return r.p.search.served.view != nil && r.visible("wiki-search-served") })
	r.until("that nothing is found", func() bool {
		found, ok := core.FindByID(r.p.search.served.view, "wiki-search-state").(*inputs.EmptyState)
		return ok && found.IsVisible() && len(inCards[*inputs.Link](r.p.search.served.view, "wiki-hit-title")) == 0
	})
	return core.FindByID(r.p.search.served.view, "wiki-search-repos") != nil
}
