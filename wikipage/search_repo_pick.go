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

func (r *SearchRepoPick) picked() {
	r.page.searchRepo(pickedRepo(r.pick), func() { r.page.offerRepos(r.pick) })
}
