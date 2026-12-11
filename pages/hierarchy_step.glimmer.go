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
//
// The flat caption and Nest button are declared here and toggled by the
// wiring (visible while the dataset has no levels); the level rows stamp
// into HierarchyHost through a SetSource template.
func (hierarchyStep *HierarchyStep) Build() {
	catalog.ApplyVariant(hierarchyStep, "Container", "Outlined")
	hierarchyStep.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	HierarchyPrompt := inputs.NewLabel("HierarchyPrompt", "Nest rows · each level queries its own table")
	HierarchyPrompt.Typography = theme.UITextStyleTitle
	hierarchyStep.AddChild(HierarchyPrompt)
	HierarchyFlat := inputs.NewLabel("HierarchyFlat", "Flat list — one table, no nesting. Nest rows to expand users into their groups, roles into their permissions.")
	HierarchyFlat.SetVisible(false)
	HierarchyFlat.Typography = theme.UITextStyleCaption
	HierarchyFlat.Wrap = true
	hierarchyStep.AddChild(HierarchyFlat)
	HierarchyNest := inputs.NewButton("HierarchyNest", "Nest rows")
	catalog.ApplyVariant(HierarchyNest, "Button", "Filled")
	HierarchyNest.SetVisible(false)
	hierarchyStep.AddChild(HierarchyNest)
	HierarchyHost := inputs.NewContainer("HierarchyHost")
	HierarchyHost.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	HierarchyHost.SetVisible(false)
	hierarchyStep.AddChild(HierarchyHost)
	HierarchyHelp := inputs.NewLabel("HierarchyHelp", "")
	HierarchyHelp.Typography = theme.UITextStyleCaption
	HierarchyHelp.Wrap = true
	hierarchyStep.AddChild(HierarchyHelp)
	HierarchyNav := inputs.NewContainer("HierarchyNav")
	HierarchyNav.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	HierarchyBack := inputs.NewButton("HierarchyBack", "")
	catalog.ApplyVariant(HierarchyBack, "Button", "Icon")
	HierarchyBack.SetIconName("arrow_back")
	HierarchyBack.SetTooltip("Back")
	HierarchyNav.AddChild(HierarchyBack)
	HierarchySpacer := inputs.NewSpacer("HierarchySpacer")
	HierarchyNav.AddChild(HierarchySpacer)
	HierarchyAdd := inputs.NewButton("HierarchyAdd", "Add level")
	catalog.ApplyVariant(HierarchyAdd, "Button", "Text")
	HierarchyNav.AddChild(HierarchyAdd)
	HierarchyFlatten := inputs.NewButton("HierarchyFlatten", "Flatten")
	catalog.ApplyVariant(HierarchyFlatten, "Button", "Text")
	HierarchyNav.AddChild(HierarchyFlatten)
	HierarchyDone := inputs.NewButton("HierarchyDone", "Done")
	catalog.ApplyVariant(HierarchyDone, "Button", "Text")
	HierarchyNav.AddChild(HierarchyDone)
	hierarchyStep.AddChild(HierarchyNav)
}
