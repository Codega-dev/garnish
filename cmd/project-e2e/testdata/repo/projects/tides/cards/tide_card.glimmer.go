package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays the card out.
func (tideCard *TideCard) Build() {
	tideCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(1)))
	when := inputs.NewLabel("when", "12:04")
	tideCard.AddChild(when)
	height := inputs.NewLabel("height", "4.2 m")
	tideCard.AddChild(height)
}
