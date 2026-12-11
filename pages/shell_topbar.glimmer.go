// Edit this file visually:
//
//	GARNISH_OPEN=pages/shell_topbar.glimmer.go go run ./cmd/garnish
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
func (topbarShell *topbarShell) Build() {
	bar := inputs.NewContainer(topbarShell.ID() + "-bar")
	bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	title := inputs.NewLabel(topbarShell.ID()+"-title", "App")
	bar.AddChild(title)
	nav := inputs.NewButtonGroup(topbarShell.ID()+"-nav", theme.ButtonText)
	catalog.ApplyVariant(nav, "ButtonGroup", "Navigation")
	nav.SetStretch(1, 0)
	bar.AddChild(nav)
	project := inputs.NewButton(topbarShell.ID()+"-project", "")
	catalog.ApplyVariant(project, "Button", "Icon")
	project.SetIconName("more_vert")
	project.SetTooltip("More")
	bar.AddChild(project)
	topbarShell.AddChild(bar)
	stack := inputs.NewStackedWidget(topbarShell.ID() + "-stack")
	topbarShell.AddChild(stack)
}
