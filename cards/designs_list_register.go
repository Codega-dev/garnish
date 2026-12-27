package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// init registers DesignsList in glimmer's catalog so a page's .glimmer.go
// Build can declare it — cards.NewDesignsList() — and the round trip
// resolves it back to this entry. glimmer stays ignorant of the card
// (garnish calls the generic Register), as with TicketDiscussion.
//
// The card is registered with an empty Category: it stays out of the
// glimmer palette sections. Registration carries the no-arg constructor,
// the "cards" qualifier and garnish's import path, so the .glimmer.go
// round trip resolves cards.NewDesignsList() back to this entry.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "DesignsList",
		Summary:     "The designs list: a New design button and the designs tree with a kind filter; the host opens a design tab on a row click.",
		Category:    "",
		Constructor: "NewDesignsList",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(string) core.Widget { return NewDesignsList() },
		Fields:      []catalog.FieldSpec{},
		Signals: []catalog.SignalEntry{
			{Name: "DesignActivated", ParamType: "DesignRow"},
			{Name: "NewDesignRequested"},
		},
	})
}
