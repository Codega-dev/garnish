// Fixture: a fixed-size Container with Unset Overflow round-trips byte-identically.
package lossless

import (
	"github.com/ricochet2200/glimmer/inputs"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (fixedUnsetOverflowFixture *FixedUnsetOverflowFixture) Build() {
	Box := inputs.NewContainer("Box")
	Box.SetFixedSize(0, 160)
	fixedUnsetOverflowFixture.AddChild(Box)
}
