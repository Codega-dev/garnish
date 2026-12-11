// Edit this file visually:
//
//	GARNISH_OPEN=cards/palette.glimmer.go go run ./cmd/garnish
package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (palette *Palette) Build() {
	palette.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	palette.SetStretch(1, 1)
	palette_search := inputs.NewComboBox("palette-search", []string{})
	palette_search.SetComboVariant(inputs.ComboAutocomplete)
	palette_search.SetLabel("Search")
	palette.AddChild(palette_search)
	palette_scroll := inputs.NewContainer("palette-scroll")
	catalog.ApplyVariant(palette_scroll, "Container", "Plain")
	palette_scroll.OverflowY = inputs.OverflowAuto
	palette_scroll.SetStretch(1, 1)
	palette_body := core.NewBaseWidget("palette-body")
	palette_body.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	palette_scroll.AddChild(palette_body)
	palette.AddChild(palette_scroll)
}
