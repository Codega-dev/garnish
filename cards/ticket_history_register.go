package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// init registers TicketHistory in glimmer's catalog so a page's .glimmer.go
// Build can declare it — cards.NewTicketHistory("id") — as with
// TicketRunsPanel (ticket_runs_panel_register.go), the precedent this
// follows. The empty Category keeps it out of the palette, and the entry has
// no Fields: the ticket is runtime state the host sets with SetRecordID.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "TicketHistory",
		Summary:     "What happened to a ticket: its creation, moves and edits, newest first; the host sets the ticket with SetRecordID.",
		Category:    "",
		Constructor: "NewTicketHistory",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(id string) core.Widget { return NewTicketHistory(id) },
		Fields:      []catalog.FieldSpec{},
	})
}
