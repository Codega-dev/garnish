package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (paletteBox *PaletteBox) Build() {
	catalog.ApplyVariant(paletteBox, "Container", "Plain")
	paletteBox.SetLayout(layout.NewVerticalLayout(0))
	paletteBox.OverflowY = inputs.OverflowAuto
	palette := inputs.NewCommandPalette("palette")
	paletteBox.AddChild(palette)
}
