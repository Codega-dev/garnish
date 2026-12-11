// Edit this file visually:
//
//	GARNISH_OPEN=pages/shell_search.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (searchShell *searchShell) Build() {
	bar := inputs.NewContainer(searchShell.ID() + "-bar")
	bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	search := inputs.NewTextInput(searchShell.ID() + "-search")
	search.SetPlaceholder("Search")
	search.SetStretch(1, 0)
	bar.AddChild(search)
	project := inputs.NewButton(searchShell.ID()+"-project", "")
	catalog.ApplyVariant(project, "Button", "Icon")
	project.SetIconName("more_vert")
	project.SetTooltip("More")
	bar.AddChild(project)
	searchShell.AddChild(bar)
	tabs := inputs.NewTabView(searchShell.ID() + "-tabs")
	tabs.Emphasis = inputs.TabPrimary
	searchShell.AddChild(tabs)
}
