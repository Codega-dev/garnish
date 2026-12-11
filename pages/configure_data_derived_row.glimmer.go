package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (configureDataDerivedRow *configureDataDerivedRow) Build() {
	configureDataDerivedRow.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	configureDataDerivedRow.SetLayoutCrossAlign(core.AlignCenter)
	label := inputs.NewLabel(configureDataDerivedRow.ID()+"-label", "")
	label.Typography = theme.UITextStyleCaption
	configureDataDerivedRow.AddChild(label)
	cats := inputs.NewCheckbox(configureDataDerivedRow.ID()+"-cats", []string{"open", "in_progress", "done", "dropped"})
	cats.Orientation = inputs.SelectableOrientationHorizontal
	configureDataDerivedRow.AddChild(cats)
	note := inputs.NewLabel(configureDataDerivedRow.ID()+"-note", "")
	note.Typography = theme.UITextStyleCaption
	note.Wrap = true
	configureDataDerivedRow.AddChild(note)

	// Wires
	cats.SubscribeChanged(func(_ []int) { configureDataDerivedRow.apply() })
}
