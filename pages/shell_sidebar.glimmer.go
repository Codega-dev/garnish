package pages

import (
	"example.com/garnish/app/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (shellSidebar *shellSidebar) Build() {
	shellSidebar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(0)))
	sidebar := inputs.NewDrawer(shellSidebar.ID() + "-sidebar")
	catalog.ApplyVariant(sidebar, "Drawer", "Permanent")
	sidebar.Anchor = inputs.DrawerLeft
	sidebar.Open = true
	sidebar.Size = 240
	side := inputs.NewContainer(shellSidebar.ID() + "-side")
	side.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	side_header := inputs.NewContainer(shellSidebar.ID() + "-side-header")
	side_header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	title := inputs.NewLabel(shellSidebar.ID()+"-title", "App")
	side_header.AddChild(title)
	project := inputs.NewButton(shellSidebar.ID()+"-project", "")
	catalog.ApplyVariant(project, "Button", "Icon")
	project.SetIconName("more_vert")
	project.SetTooltip("More")
	side_header.AddChild(project)
	side.AddChild(side_header)
	nav := inputs.NewButtonGroup(shellSidebar.ID()+"-nav", theme.ButtonText)
	catalog.ApplyVariant(nav, "ButtonGroup", "Navigation")
	nav.Vertical = true
	side.AddChild(nav)
	sidebar.AddChild(side)
	shellSidebar.AddChild(sidebar)
	stack := inputs.NewStackedWidget(shellSidebar.ID() + "-stack")
	stack.SetStretch(0, 1)
	shellSidebar.AddChild(stack)
}
