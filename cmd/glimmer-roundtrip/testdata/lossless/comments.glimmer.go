// Fixture for TestDesignerSaveLosesNothing: Build() comments survive a
// designer save, anchored to the widget their next statement is about. (The
// root comment settled here from the end of Build: root comments emit before
// the first line, so a trailing comment moves here on the first save.)
package lossless

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (comments *Comments) Build() {
	// settled from the end of Build
	comments.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	/* a block */
	// above the edge
	box := inputs.NewContainer("box")
	box.SetStretch(1, 0)
	comments.AddChild(box)
	// above the constructor
	// first line
	// second line
	lbl := inputs.NewLabel("lbl", "y")
	lbl.Typography = theme.UITextStyleBody
	comments.AddChild(lbl)
}
