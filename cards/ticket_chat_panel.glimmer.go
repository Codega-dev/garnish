package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (ticketChatPanel *TicketChatPanel) Build() {
	ticketChatPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	ticketChatPanel.SetStretch(1, 1)
	_chat := inputs.NewChat(ticketChatPanel.ID() + ".chat")
	_chat.SetPlaceholder("Ask about the project…")
	ticketChatPanel.AddChild(_chat)

	// Wires
	_chat.SubscribeApprovalDecided(func(v0 string, v1 bool) { ticketChatPanel.onApprovalDecided(v0, v1) })
}
