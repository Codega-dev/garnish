// Fixture: a fixed-size Container with Hidden Overflow round-trips byte-identically.
package lossless

import (
	"github.com/ricochet2200/glimmer/inputs"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (fixedHiddenOverflowFixture *FixedHiddenOverflowFixture) Build() {
	Box := inputs.NewContainer("Box")
	Box.OverflowY = inputs.OverflowHidden
	Box.SetFixedSize(0, 160)
	fixedHiddenOverflowFixture.AddChild(Box)
}
