// Edit this file visually:
//
//	GARNISH_OPEN=wikipage/search.glimmer.go go run ./cmd/garnish
package wikipage

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (searchView *SearchView) Build() {
	searchView.SetLayout(layout.NewVerticalLayout(0))
	searchView.SetShape(render.Sharp)
	searchView.Fill = theme.ColorValue{Token: "Surface"}
	searchView.SetStretch(1, 1)
	wiki_search_state := inputs.NewEmptyState("wiki-search-state")
	wiki_search_state.SetIcon("hourglass_empty")
	wiki_search_state.SetTitle("Loading…")
	wiki_search_state.SetStretch(1, 1)
	searchView.AddChild(wiki_search_state)
	wiki_sheet_served := inputs.NewContainer("wiki-sheet-served")
	catalog.ApplyVariant(wiki_sheet_served, "Container", "Plain")
	wiki_sheet_served.SetLayout(layout.NewVerticalLayout(0))
	wiki_sheet_served.SetVisible(false)
	wiki_sheet_served.SetStretch(1, 1)
	searchView.AddChild(wiki_sheet_served)
	wiki_search_served := inputs.NewContainer("wiki-search-served")
	catalog.ApplyVariant(wiki_search_served, "Container", "Plain")
	wiki_search_served.SetLayout(layout.NewVerticalLayout(0))
	wiki_search_served.SetVisible(false)
	wiki_search_served.SetStretch(1, 1)
	searchView.AddChild(wiki_search_served)
}
