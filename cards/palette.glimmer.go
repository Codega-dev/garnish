// Edit this file visually:
//
//	GARNISH_OPEN=cards/palette.glimmer.go go run ./cmd/garnish
package cards

import (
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
	palette_tree := inputs.NewTree("palette-tree")
	palette_tree.SuppressHeader = true
	palette_tree.HideRoot = true
	palette_tree.RowReorder = inputs.RowReorderFlat
	palette_tree.RowDragAlways = true
	palette_tree.SetStretch(1, 1)
	palette_tree.SetDense(true)
	palette.AddChild(palette_tree)
}
