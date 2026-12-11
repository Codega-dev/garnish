// Edit this file visually:
//
//	GARNISH_OPEN=pages/saved_views.glimmer.go go run ./cmd/garnish
package pages

import (
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (savedViewsPage *SavedViewsPage) Build() {
	savedViewsPage.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	savedViewsPage.SetStretch(1, 1)
	saved_views_split := inputs.NewSplitter("saved-views-split", inputs.SplitterVertical)
	saved_views_split.Ratio = 0.35
	saved_views_split.SetStretch(1, 1)
	saved_views_list := inputs.NewContainer("saved-views-list")
	saved_views_list.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	saved_views_list.SetVisible(false)
	saved_views_list.SetStretch(1, 1)
	saved_views_empty := inputs.NewLabel("saved-views-empty", "")
	saved_views_empty.SetVisible(false)
	saved_views_list.AddChild(saved_views_empty)
	saved_views_tree := inputs.NewTree("saved-views-tree")
	saved_views_tree.SetVisible(false)
	saved_views_tree.SuppressHierarchy = true
	saved_views_tree.StickyHeader = true
	saved_views_tree.FlatHeader = true
	saved_views_tree.SetStretch(1, 1)
	saved_views_list.AddChild(saved_views_tree)
	saved_views_split.AddChild(saved_views_list)
	saved_views_view := cards.NewGlimmerView("saved-views-view")
	saved_views_view.SetStretch(1, 1)
	saved_views_split.AddChild(saved_views_view)
	savedViewsPage.AddChild(saved_views_split)
}
