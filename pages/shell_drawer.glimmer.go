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
func (drawerShell *drawerShell) Build() {
	bar := inputs.NewContainer(drawerShell.ID() + "-bar")
	bar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	menu := inputs.NewButton(drawerShell.ID()+"-menu", "")
	catalog.ApplyVariant(menu, "Button", "Icon")
	menu.SetIconName("menu")
	menu.SetTooltip("Menu")
	bar.AddChild(menu)
	title := inputs.NewLabel(drawerShell.ID()+"-title", "App")
	bar.AddChild(title)
	project := inputs.NewButton(drawerShell.ID()+"-project", "")
	catalog.ApplyVariant(project, "Button", "Icon")
	project.SetIconName("menu")
	project.SetTooltip("Menu")
	bar.AddChild(project)
	drawerShell.AddChild(bar)
	stack := inputs.NewStackedWidget(drawerShell.ID() + "-stack")
	drawerShell.AddChild(stack)
	drawer := inputs.NewDrawer(drawerShell.ID() + "-drawer")
	catalog.ApplyVariant(drawer, "Drawer", "Temporary")
	drawer.Anchor = inputs.DrawerLeft
	drawer.Size = 240
	nav := inputs.NewButtonGroup(drawerShell.ID()+"-nav", theme.ButtonText)
	catalog.ApplyVariant(nav, "ButtonGroup", "Navigation")
	nav.Vertical = true
	drawer.AddChild(nav)
	drawerShell.AddChild(drawer)
}
