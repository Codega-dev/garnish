package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (beforeAfterPair *BeforeAfterPair) Build() {
	beforeAfterPair.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	note := inputs.NewLabel(beforeAfterPair.ID()+"-note", "No component — nothing to stage.")
	note.SetVisible(false)
	beforeAfterPair.AddChild(note)
	before_label := inputs.NewLabel(beforeAfterPair.ID()+"-before-label", "Before (current)")
	before_label.Typography = theme.UITextStyleCaption
	beforeAfterPair.AddChild(before_label)
	before := inputs.NewContainer(beforeAfterPair.ID() + "-before")
	before_state := inputs.NewEmptyState(beforeAfterPair.ID() + "-before-state")
	before_state.SetTitle("Nothing staged yet")
	before.AddChild(before_state)
	beforeAfterPair.AddChild(before)
	after_label := inputs.NewLabel(beforeAfterPair.ID()+"-after-label", "After (proposed fix)")
	after_label.SetVisible(false)
	after_label.Typography = theme.UITextStyleCaption
	beforeAfterPair.AddChild(after_label)
	after := inputs.NewContainer(beforeAfterPair.ID() + "-after")
	after.SetVisible(false)
	after_state := inputs.NewEmptyState(beforeAfterPair.ID() + "-after-state")
	after_state.SetTitle("Nothing staged yet")
	after.AddChild(after_state)
	beforeAfterPair.AddChild(after)
	after_note := inputs.NewLabel(beforeAfterPair.ID()+"-after-note", "No proposed fix for this ticket.")
	after_note.SetVisible(false)
	beforeAfterPair.AddChild(after_note)
	drops_note := inputs.NewLabel(beforeAfterPair.ID()+"-drops-note", "")
	drops_note.SetVisible(false)
	beforeAfterPair.AddChild(drops_note)
}
