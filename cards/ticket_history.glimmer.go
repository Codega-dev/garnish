// Edit this file visually:
//
//	GARNISH_OPEN=cards/ticket_history.glimmer.go go run ./cmd/garnish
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
func (ticketHistory *TicketHistory) Build() {
	ticketHistory.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	ticketHistory.SetStretch(1, 0)
	status := inputs.NewLabel(ticketHistory.ID()+"-status", "")
	status.SetVisible(false)
	status.Wrap = true
	ticketHistory.AddChild(status)
	events := inputs.NewTimeline(ticketHistory.ID() + "-events")
	catalog.ApplyVariant(events, "Timeline", "Feed")
	ticketHistory.AddChild(events)
	all := inputs.NewButton(ticketHistory.ID()+"-all", "Show all history")
	catalog.ApplyVariant(all, "Button", "Text")
	all.SetVisible(false)
	ticketHistory.AddChild(all)

	// Wires
	all.SubscribeClicked(func() { ticketHistory.showAll() })
}
