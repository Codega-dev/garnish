// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/search_repo_pick.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (searchRepoPick *SearchRepoPick) Build() {
	searchRepoPick.SetLayout(layout.NewVerticalLayout(0))
	wiki_search_repo := inputs.NewComboBox("wiki-search-repo", []string{})
	wiki_search_repo.SortOptions = false
	searchRepoPick.AddChild(wiki_search_repo)

	// Wires
	wiki_search_repo.SubscribeChanged(func(_ inputs.ComboChangeEvent) { searchRepoPick.picked() })
}
