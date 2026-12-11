// Fixture for TestDesignerSaveLosesNothing: carried text names the emitted
// locals, so a save keeps it compiling. The receiver-rooted assignment and
// the carried call name my_label and my_btn — the locals the emitter declares
// for the ids "my-label" and "my-btn" (see carry_locals_test.go for the
// pre-save spellings, where the source locals were lbl and btn).
package lossless

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (carriedLocals *CarriedLocals) Build() {
	carriedLocals.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	my_label := inputs.NewLabel("my-label", "y")
	carriedLocals.AddChild(my_label)
	my_btn := inputs.NewButton("my-btn", "x")
	my_btn.SetTooltip(my_label.Text)
	carriedLocals.AddChild(my_btn)

	carriedLocals.lbl = my_label
}
