package pages

import (
	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
)

// buildPrintSection renders the inspector's "Print" section: the Tier-1
// pagination hints the print pipeline reads (glimmer/print DefaultHint) —
// a sheet break before and/or after the selected widget. Edits write back
// to node.Props under the Tier-1 field names so sourcetrip round-trips
// them into .glimmer.go (`w.PrintBreakBefore = true`) like any other
// Tier-1 bool; onChange fires after each edit to rebuild the live widget.
func buildPrintSection(node *models.NodeJSON, onChange func()) core.Widget {
	// The section rebuilds per selection (the checkboxes bind one
	// node's pagination hints), but its structure never varies: the
	// PrintSection card declares the header plus the two break
	// checkboxes in its .glimmer.go Build, and per-selection binding
	// rides the card's wiring instead of rebuilt structure.
	return cards.NewPrintSection(node, onChange)
}
