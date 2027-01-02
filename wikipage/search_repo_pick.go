package wikipage

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// SearchRepoPick is the choice of the repository to search, for the plugin's search page.
// Its shape is declared in search_repo_pick.glimmer.go.
type SearchRepoPick struct {
	*core.BaseWidget
	page *Page
	pick *inputs.ComboBox
}

func newSearchRepoPick(p *Page) *SearchRepoPick {
	r := &SearchRepoPick{BaseWidget: core.NewBaseWidget("wiki-search-repo-pick"), page: p}
	r.SetSelf(r)
	r.Build()
	r.pick = core.FindByID(r, "wiki-search-repo").(*inputs.ComboBox)
	p.offerRepos(r.pick)
	return r
}

// picked searches the repository that is chosen. Until it does, if it does, the choice says
// which one is searched still.
func (r *SearchRepoPick) picked() {
	name := pickedRepo(r.pick)
	r.page.offerRepos(r.pick)
	r.page.searchRepo(name)
}
