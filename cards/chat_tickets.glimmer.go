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
	_list.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "State", Sizing: inputs.ColumnFixed, Field: "category", ValueIcons: []inputs.ValueIcon{inputs.ValueIcon{Value: "done", Icon: "check_circle", Label: "Done", Tone: inputs.ToneSuccess}, inputs.ValueIcon{Value: "in_progress", Icon: "sync", Label: "In progress", Tone: inputs.ToneInfo}, inputs.ValueIcon{Value: "dropped", Icon: "remove", Label: "Dropped"}, inputs.ValueIcon{Value: "open", Icon: "radio_button_unchecked", Label: "Open"}}}, inputs.TreeColumn{Title: "Title", Sizing: inputs.ColumnStretch, Field: "title", CellTemplate: &inputs.CellTemplate{Widget: "Link", Props: map[string]string{"Text": "title"}}}, inputs.TreeColumn{Title: "Kind", Sizing: inputs.ColumnContent, Field: "kind", ValueStyle: inputs.ValueStyleChip}, inputs.TreeColumn{Title: "Status", Sizing: inputs.ColumnContent, Field: "state", ValueStyle: inputs.ValueStyleChip}})
	_list.SuppressHeader = true
	_list.HideRoot = true
	_list.Frameless = true
	_list.SetStretch(1, 0)
	_section.AddChild(_list)
	chatTickets.AddChild(_section)
}
