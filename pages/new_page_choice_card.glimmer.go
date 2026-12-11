// Edit this file visually:
//
//	GARNISH_OPEN=pages/new_page_choice_card.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (newPageChoiceCard *NewPageChoiceCard) Build() {
	newPageChoiceCard.SetFixedSize(280, 0)
	meta := inputs.NewLabel(newPageChoiceCard.ID()+"-meta", "")
	meta.Typography = theme.UITextStyleCaption
	newPageChoiceCard.AddChild(meta)
}
