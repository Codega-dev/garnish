// Edit this file visually:
//
//	GARNISH_OPEN=cards/handler_picker_card.glimmer.go go run ./cmd/garnish
package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (handlerPickerCard *HandlerPickerCard) Build() {
	handlerPickerCard.SetLayout(layout.NewVerticalLayout(0))
	combo := inputs.NewComboBox(handlerPickerCard.ID()+"-combo", []string{})
	combo.SetComboVariant(inputs.ComboAutocomplete)
	combo.SetPlaceholder("Add handler…")
	combo.SetSize(theme.TextInputSizeSmall)
	combo.SetStretch(1, 0)
	handlerPickerCard.AddChild(combo)

	// Wires
	combo.SubscribeChanged(func(v inputs.ComboChangeEvent) { handlerPickerCard.OnPicked(v) })
}
