package pages

import "github.com/ricochet2200/glimmer/inputs"

// NewPageChoiceCard is one starting point in the new-page picker: an
// outlined, selectable card whose body carries the binding line. Its
// structure is declared in new_page_choice_card.glimmer.go; the dialog
// fills the text and the thumbnail per entry.
type NewPageChoiceCard struct {
	*inputs.Card
}

// NewNewPageChoiceCard builds the card under id. The outlined variant and
// Selectable are set here, not in Build: the designer's reader models
// neither on a Card root.
func NewNewPageChoiceCard(id string) *NewPageChoiceCard {
	c := &NewPageChoiceCard{Card: inputs.NewCard(id)}
	c.Build()
	c.CardVariant = inputs.CardOutlined
	c.Selectable = true
	return c
}
