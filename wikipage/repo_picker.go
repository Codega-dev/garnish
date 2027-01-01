package wikipage

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// RepoPicker is the choice of a repository above the list of pages. Its shape is declared
// in repo_picker.glimmer.go.
type RepoPicker struct {
	*core.BaseWidget
	page *Page
	pick *inputs.ComboBox
}

func newRepoPicker(p *Page) *RepoPicker {
	r := &RepoPicker{BaseWidget: core.NewBaseWidget("wiki-repo-picker"), page: p}
	r.SetSelf(r)
	r.Build()
	r.pick = core.FindByID(r, "wiki-repo-pick").(*inputs.ComboBox)
	return r
}

// picked opens the repository that is chosen. Until it does, if it does, the choice says
// which one is open still.
func (r *RepoPicker) picked() {
	name := pickedRepo(r.pick)
	r.page.offerRepos(r.pick)
	r.page.OpenRepo(name)
}
