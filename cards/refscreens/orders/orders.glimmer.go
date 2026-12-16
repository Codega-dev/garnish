package orders

import (
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (orders *Orders) Build() {
	orders.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(3)))
	orders.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(4), Top: theme.Active().Tokens.Space(4), Right: theme.Active().Tokens.Space(4), Bottom: theme.Active().Tokens.Space(4)}})
	orders_toolbar := inputs.NewContainer("orders-toolbar")
	catalog.ApplyVariant(orders_toolbar, "Container", "Plain")
	orders_toolbar.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(2)))
	orders_toolbar.SetLayoutCrossAlign(core.AlignCenter)
	orders_title := inputs.NewLabel("orders-title", "Sales orders")
	orders_title.Typography = theme.UITextStyleTitle
	orders_toolbar.AddChild(orders_title)
	orders_toolbar_spacer := inputs.NewSpacer("orders-toolbar-spacer")
	orders_toolbar.AddChild(orders_toolbar_spacer)
	orders_search := inputs.NewTextInput("orders-search")
	orders_search.SetLeadingIcon("search")
	orders_search.SetPlaceholder("Search orders")
	orders_search.SetFixedSize(320, 0)
	orders_toolbar.AddChild(orders_search)
	orders_new := inputs.NewButton("orders-new", "New order")
	catalog.ApplyVariant(orders_new, "Button", "Filled")
	orders_new.SetIconName("add")
	orders_toolbar.AddChild(orders_new)
	orders.AddChild(orders_toolbar)
	orders_body := inputs.NewContainer("orders-body")
	catalog.ApplyVariant(orders_body, "Container", "Plain")
	orders_body.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))
	orders_body.SetStretch(1, 1)
	orders_table := inputs.NewTable("orders-table")
	orders_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Order #", Field: "id"}, inputs.TreeColumn{Title: "Customer", Field: "customer"}, inputs.TreeColumn{Title: "Date", Field: "date"}, inputs.TreeColumn{Title: "Status", Field: "status"}, inputs.TreeColumn{Title: "Total", Field: "total"}})
	orders_table.OverflowY = inputs.OverflowAuto
	orders_table.SetStretch(1, 1)
	orders_body.AddChild(orders_table)
	orders_detail := inputs.NewCard("orders-detail")
	catalog.ApplyVariant(orders_detail, "Card", "Outlined")
	orders_detail.SetHeadline("Order details")
	orders_detail.SetFixedSize(320, 0)
	orders_detail_fields := inputs.NewContainer("orders-detail-fields")
	catalog.ApplyVariant(orders_detail_fields, "Container", "Plain")
	orders_detail_fields.SetLayout(layout.NewGridLayout(2, theme.Active().Tokens.Space(2), theme.Active().Tokens.Space(2)))
	orders_detail_number_label := inputs.NewLabel("orders-detail-number-label", "Order #")
	orders_detail_number_label.Typography = theme.UITextStyleCaption
	orders_detail_fields.AddChild(orders_detail_number_label)
	orders_detail_number := inputs.NewLabel("orders-detail-number", "SO-10421")
	orders_detail_fields.AddChild(orders_detail_number)
	orders_detail_customer_label := inputs.NewLabel("orders-detail-customer-label", "Customer")
	orders_detail_customer_label.Typography = theme.UITextStyleCaption
	orders_detail_fields.AddChild(orders_detail_customer_label)
	orders_detail_customer := inputs.NewLabel("orders-detail-customer", "Acme Corporation")
	orders_detail_fields.AddChild(orders_detail_customer)
	orders_detail_status_label := inputs.NewLabel("orders-detail-status-label", "Status")
	orders_detail_status_label.Typography = theme.UITextStyleCaption
	orders_detail_fields.AddChild(orders_detail_status_label)
	orders_detail_status := inputs.NewLabel("orders-detail-status", "Pending approval")
	orders_detail_fields.AddChild(orders_detail_status)
	orders_detail_total_label := inputs.NewLabel("orders-detail-total-label", "Total")
	orders_detail_total_label.Typography = theme.UITextStyleCaption
	orders_detail_fields.AddChild(orders_detail_total_label)
	orders_detail_total := inputs.NewLabel("orders-detail-total", "$12,480.00")
	orders_detail_fields.AddChild(orders_detail_total)
	orders_detail.AddChild(orders_detail_fields)
	orders_activity_title := inputs.NewLabel("orders-activity-title", "Recent activity")
	orders_activity_title.Typography = theme.UITextStyleSubtitle
	orders_detail.AddChild(orders_activity_title)
	orders_activity := inputs.NewList("orders-activity")
	catalog.ApplyVariant(orders_activity, "Tree", "List")
	orders_activity.MinimalChrome = true
	orders_activity.Frameless = true
	orders_activity.SetStretch(1, 1)
	orders_detail.AddChild(orders_activity)
	orders_body.AddChild(orders_detail)
	orders.AddChild(orders_body)

	// Wires
	orders_table.SubscribeRowClicked(func(v inputs.RowActivated) { orders.selectOrder(v) })
	orders_search.SubscribeChanged(func(v string) { orders.searchCustomers(v) })
	orders_new.SubscribeClicked(func() { orders.newOrder() })

	// Data
	orders.bindData()
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var OrdersOrderstableDataset = models.Dataset{
	Name:       "orderstable",
	Target:     "orders-table",
	SourceFunc: &models.FuncSource{Recv: "Orders", Name: "OrdersSource"},
}

var OrdersOrdersactivityDataset = models.Dataset{
	Name:       "ordersactivity",
	Target:     "orders-activity",
	SourceFunc: &models.FuncSource{Recv: "Orders", Name: "ActivitySource"},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (orders *Orders) bindData() {
	orders_table, _ := core.FindByID(orders, "orders-table").(*inputs.Tree)
	orders_activity, _ := core.FindByID(orders, "orders-activity").(*inputs.Tree)

	// orders-table ← OrdersOrderstableDataset
	orders_table.SetSource(orders.OrdersSource())

	// orders-activity ← OrdersOrdersactivityDataset
	orders_activity.SetSource(orders.ActivitySource())
}
