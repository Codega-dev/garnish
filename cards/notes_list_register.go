package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// init registers NotesList in glimmer's catalog so a page's .glimmer.go
// Build can declare it — cards.NewNotesList() — and the round trip
// resolves it back to this entry. glimmer stays ignorant of the card
// (garnish calls the generic Register), as with DesignsList.
//
// The card is registered with an empty Category: it stays out of the
// glimmer palette sections. Registration carries the no-arg constructor,
// the "cards" qualifier and garnish's import path, so the .glimmer.go
// round trip resolves cards.NewNotesList() back to this entry.
func init() {
	catalog.Register(catalog.Widget{
		Name:        "NotesList",
		Summary:     "The open notes of the active design: a count caption and one clickable row per note (mark, text or No text yet, where); activating a row publishes NoteActivated.",
		Category:    "",
		Constructor: "NewNotesList",
		Qualifier:   "cards",
		ImportPath:  "example.com/garnish/cards",
		New:         func(string) core.Widget { return NewNotesList() },
		Fields:      []catalog.FieldSpec{},
		Signals: []catalog.SignalEntry{
			{Name: "NoteActivated", ParamType: "NoteRow"},
		},
	})
}
