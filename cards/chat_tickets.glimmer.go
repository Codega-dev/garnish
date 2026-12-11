// Edit this file visually:
//
//	GARNISH_OPEN=cards/chat_tickets.glimmer.go go run ./cmd/garnish
package cards

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"

	"github.com/ricochet2200/glimmer/catalog"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (chatTickets *ChatTickets) Build() {
	catalog.ApplyVariant(chatTickets, "Container", "Plain")
	chatTickets.SetLayout(layout.NewVerticalLayout(0))
	chatTickets.SetStretch(1, 0)
	_section := inputs.NewAccordion(chatTickets.ID()+".section", "Tickets")
	_section.SetExpanded(false)
	_list := inputs.NewTree(chatTickets.ID() + ".list")
	_list.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "State", Sizing: inputs.ColumnFixed}, inputs.TreeColumn{Title: "Title", Sizing: inputs.ColumnStretch}, inputs.TreeColumn{Title: "Kind", Sizing: inputs.ColumnContent}, inputs.TreeColumn{Title: "Status", Sizing: inputs.ColumnContent}})
	_list.SuppressHeader = true
	_list.HideRoot = true
	_list.Frameless = true
	_list.SetStretch(1, 0)
	_section.AddChild(_list)
	chatTickets.AddChild(_section)
}
