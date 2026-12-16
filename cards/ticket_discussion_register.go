package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/theme"
)

// init registers TicketDiscussion in glimmer's catalog so a page's
// .glimmer.go Build can declare it — cards.NewTicketDiscussion("id") — and
// the round trip resolves it back to this entry. glimmer stays ignorant of
// the card (garnish calls the generic Register), as with TicketRunsPanel
// (ticket_runs_panel_register.go), the precedent this follows.
//
// The card is registered with an empty Category: it stays out of the
// glimmer palette sections, as before it had a catalog entry of its own.
// Registration carries the id-taking constructor, the "cards" qualifier
// and garnish's import path, so the .glimmer.go round trip resolves
// cards.NewTicketDiscussion("id") back to this entry and writes it the same
// way. The ticket, endpoint and token stay runtime state the host sets
// (SetRecordID, app settings) — tokens must never reach saved docs — so
// the entry has no Fields.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "TicketDiscussion",
		Summary:     "A ticket's comment thread; the host points it at a ticket with SetRecordID.",
		Category:    "",
		Constructor: "NewTicketDiscussion",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New: func(id string) core.Widget {
			w := NewTicketDiscussion(id)
			w.SetMinSize(theme.Active().Tokens.Space(80), theme.Active().Tokens.Space(60))
			return w
		},
		Fields: []catalog.FieldSpec{},
	})
}
