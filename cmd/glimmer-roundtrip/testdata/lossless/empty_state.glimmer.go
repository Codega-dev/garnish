// Fixture: an EmptyState with a configured action and an action wire
// round-trips byte-identically.
package lossless

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (emptyStateFixture *EmptyStateFixture) Build() {
	emptyStateFixture.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	es := inputs.NewEmptyState("es")
	es.SetTitle("No orders yet")
	es.SetHint("Orders you create show up here.")
	es.ActionText = "New order"
	emptyStateFixture.AddChild(es)

	// Wires
	es.SubscribeActionClicked(func() { emptyStateFixture.newOrder() })
}
