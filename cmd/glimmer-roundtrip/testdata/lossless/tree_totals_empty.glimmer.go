// Fixture: a Tree with column aggregates, a totals row, hover-revealed row
// actions and an empty state with an action wire round-trips byte-identically.
package lossless

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (treeTotalsEmpty *TreeTotalsEmpty) Build() {
	treeTotalsEmpty.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	orders := inputs.NewTree("orders")
	catalog.ApplyVariant(orders, "Tree", "Table")
	orders.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Item", Field: "item", Aggregate: inputs.AggregateCount}, inputs.TreeColumn{Title: "Amount", Field: "amount", Aggregate: inputs.AggregateSum}})
	orders.SetActionsReveal(inputs.ActionsRevealOnHover)
	orders.ShowTotals = true
	orders.TotalsLabel = "Total"
	orders.EmptyTitle = "No orders yet"
	orders.EmptyHint = "Orders you create show up here."
	orders.EmptyAction = "create-order"
	treeTotalsEmpty.AddChild(orders)

	// Wires
	orders.SubscribeEmptyAction(func() { treeTotalsEmpty.createOrder() })
}
