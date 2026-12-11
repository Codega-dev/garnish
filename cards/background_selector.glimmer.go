package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (backgroundSelector *BackgroundSelector) Build() {
	backgroundSelector.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	backgroundSelector.SetStretch(1, 1)
	TabView5 := inputs.NewTabView("TabView5")
	TabView5.SetStretch(1, 1)
	Container4 := inputs.NewContainer("Container4")
	Container4.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	backgroundSelector_color := inputs.NewColorField("backgroundSelector_color")
	Container4.AddChild(backgroundSelector_color)
	TabView5.AddTab("Color", Container4)
	Container6 := inputs.NewContainer("Container6")
	Container6.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	GradientEditor7 := inputs.NewGradientEditor("GradientEditor7")
	Container6.AddChild(GradientEditor7)
	TabView5.AddTab("Gradient", Container6)
	Container8 := inputs.NewContainer("Container8")
	Container8.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	backgroundSelector_imgpath := inputs.NewTextInput("backgroundSelector_imgpath")
	Container8.AddChild(backgroundSelector_imgpath)
	backgroundSelector_imgfit := inputs.NewComboBox("backgroundSelector_imgfit", []string{"Cover", "Contain", "Stretch", "Tile"})
	Container8.AddChild(backgroundSelector_imgfit)
	Image9 := inputs.NewImage("Image9", nil)
	Image9.SetStretch(1, 1)
	Container8.AddChild(Image9)
	TabView5.AddTab("Image", Container8)
	backgroundSelector.AddChild(TabView5)
}
