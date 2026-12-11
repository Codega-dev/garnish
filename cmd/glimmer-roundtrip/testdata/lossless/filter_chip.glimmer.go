// Fixture: a Chip in its Filter variant round-trips byte-identically.
package lossless

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (filterChipFixture *FilterChipFixture) Build() {
	filterChipFixture.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	chip := inputs.NewChip("chip", "In stock")
	catalog.ApplyVariant(chip, "Chip", "Filter")
	chip.SetChecked(true)
	filterChipFixture.AddChild(chip)
}
