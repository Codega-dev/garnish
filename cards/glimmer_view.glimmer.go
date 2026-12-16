package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (glimmerView *GlimmerView) Build() {
	glimmerView.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	notice := inputs.NewLabel(glimmerView.ID()+"-notice", "")
	notice.SetSelectable(true)
	notice.SetVisible(false)
	glimmerView.AddChild(notice)
	note := inputs.NewEmptyState(glimmerView.ID() + "-note")
	note.SetTitle("No view.")
	glimmerView.AddChild(note)
	_content := inputs.NewContainer(glimmerView.ID() + ".content")
	_content.SetVisible(false)
	_content.SetStretch(1, 1)
	glimmerView.AddChild(_content)
}
