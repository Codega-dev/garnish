package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// init registers TicketRunsPanel in glimmer's catalog so a page's
// .glimmer.go Build can declare it — cards.NewTicketRunsPanel("id") — and
// the round trip resolves it back to this entry. glimmer stays ignorant of
// the panel (garnish calls the generic Register), as with TicketChatPanel
// (ticket_chat_panel_register.go), the precedent this follows.
//
// The panel is registered with an empty Category: it stays out of the
// glimmer palette sections, as before it had a catalog entry of its own.
// Registration carries the id-taking constructor, the "cards" qualifier
// and garnish's import path, so the .glimmer.go round trip resolves
// cards.NewTicketRunsPanel("id") back to this entry and writes it the same
// way. The ticket, endpoint and token stay runtime state the host sets
// (SetRecordID, app settings) — tokens must never reach saved docs — so
// the entry has no Fields.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "TicketRunsPanel",
		Summary:     "Runs of the selected ticket: each run with its gates and transcript; the host sets the ticket with SetRecordID.",
		Category:    "",
		Constructor: "NewTicketRunsPanel",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(id string) core.Widget { return NewTicketRunsPanel(id) },
		Fields:      []catalog.FieldSpec{},
	})
}
