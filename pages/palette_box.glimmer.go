package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (paletteBox *PaletteBox) Build() {
	paletteBox.SetLayout(layout.NewVerticalLayout(0))
	paletteBox.SetVariant(theme.ContainerPlain)
	paletteBox.OverflowY = inputs.OverflowAuto
	palette := inputs.NewCommandPalette("palette")
	paletteBox.AddChild(palette)
}
