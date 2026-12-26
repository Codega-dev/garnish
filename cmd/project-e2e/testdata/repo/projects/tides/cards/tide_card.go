package cards

import "github.com/ricochet2200/glimmer/core"

// TideCard is one high or low water. Its Build is in tide_card.glimmer.go.
type TideCard struct {
	*core.BaseWidget
}

// NewTideCard makes the card.
func NewTideCard() *TideCard {
	c := &TideCard{BaseWidget: core.NewBaseWidget("tide-card")}
	c.Build()
	return c
}
