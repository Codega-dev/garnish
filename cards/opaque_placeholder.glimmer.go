package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (opaquePlaceholderCard *OpaquePlaceholderCard) Build() {
	catalog.ApplyVariant(opaquePlaceholderCard, "Container", "Outlined")
	opaquePlaceholderCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	_opaque_label := inputs.NewLabel(opaquePlaceholderCard.ID()+".opaque-label", "")
	_opaque_label.TextColor = theme.ColorValue{Token: "OnSurfaceVariant"}
	_opaque_label.Typography = theme.UITextStyleCaption
	opaquePlaceholderCard.AddChild(_opaque_label)
}
