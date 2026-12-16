package orders

import (
	"fmt"
	"slices"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Orders is the reference sales-orders page: its child tree is declared in
// orders.glimmer.go, its rows come from OrdersSource.
//
// **invariant:** NewOrders always returns a fully built page — Build (which
// binds data) has run, so a caller never sees an empty tree.
type Orders struct {
	*core.BaseWidget
	drafts int // orders added with "New order" this session
}

// NewOrders builds the page. Nullary, so the designer canvas can construct it.
func NewOrders() *Orders {
	o := &Orders{BaseWidget: core.NewBaseWidget("orders")}
	o.Build()
	return o
}

// order is one sample sales order row.
type order struct {
	ID, Customer, Date, Status, Total string
}

// sampleOrders are the in-memory rows the page shows; a real binding swaps
// OrdersSource for a table query in the Configure data wizard.
var sampleOrders = []order{
	{"SO-10421", "Acme Corporation", "2026-11-18", "Pending approval", "$12,480.00"},
	{"SO-10422", "Globex Ltd", "2026-11-19", "Approved", "$3,215.50"},
	{"SO-10423", "Initech", "2026-11-20", "Partially fulfilled", "$860.00"},
	{"SO-10424", "Umbrella Health", "2026-11-21", "Billed", "$27,900.00"},
	{"SO-10425", "Stark Industries", "2026-11-22", "Closed", "$4,105.75"},
}

// OrdersSourceColumns is the design-time column menu the binding wizard
// offers for OrdersSource. Keep the body a plain composite literal so the
// wizard can read it statically.
func (o *Orders) OrdersSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Order #", Field: "id"},
		{Title: "Customer", Field: "customer"},
		{Title: "Date", Field: "date"},
		{Title: "Status", Field: "status"},
		{Title: "Total", Field: "total"},
	}
}

// OrdersSource is the "Function Call" source the orders table binds to: the
// binding wizard discovers it by its func() inputs.DataSource signature. It
// returns nil Columns so the table keeps the columns Build() authors.
func (o *Orders) OrdersSource() inputs.DataSource {
	return &inputs.SliceSource[order]{
		Items: slices.Clone(sampleOrders),
		Key:   func(r order) inputs.RowKey { return inputs.RowKey(r.ID) },
		Row: func(r order) inputs.Row {
			return inputs.Row{
				Key:   inputs.RowKey(r.ID),
				Label: r.ID,
				Texts: []string{r.ID, r.Customer, r.Date, r.Status, r.Total},
				Record: map[string]any{
					"id": r.ID, "customer": r.Customer, "date": r.Date,
					"status": r.Status, "total": r.Total,
				},
			}
		},
	}
}

// selectOrder shows the clicked order's fields in the side card.
func (o *Orders) selectOrder(ev inputs.RowActivated) {
	if ev.Node == nil || ev.Node.Record == nil {
		return
	}
	field := func(name string) string {
		v, _ := ev.Node.Record[name].(string)
		return v
	}
	o.showOrder(order{ID: field("id"), Customer: field("customer"), Status: field("status"), Total: field("total")})
}

// showOrder fills the side card with one order's fields.
func (o *Orders) showOrder(r order) {
	set := func(id, text string) {
		if l, ok := core.FindByID(o, id).(*inputs.Label); ok {
			l.SetText(text)
		}
	}
	set("orders-detail-number", r.ID)
	set("orders-detail-customer", r.Customer)
	set("orders-detail-status", r.Status)
	set("orders-detail-total", r.Total)
}

// newOrder is the "New order" handler: it appends a draft order to the bound
// table's source and shows it in the side card.
func (o *Orders) newOrder() {
	tr, ok := core.FindByID(o, "orders-table").(*inputs.Tree)
	if !ok {
		return
	}
	src, ok := tr.Source().(*inputs.SliceSource[order])
	if !ok {
		return
	}
	o.drafts++
	draft := order{
		ID:       fmt.Sprintf("SO-%d", 10425+o.drafts),
		Customer: "New customer",
		Date:     "2026-11-24",
		Status:   "Draft",
		Total:    "$0.00",
	}
	src.Append(draft)
	o.showOrder(draft)
}

// searchCustomers is the search box's handler: it filters the table to the
// customers containing text, and clears the filter when the box is emptied.
func (o *Orders) searchCustomers(text string) {
	tr, ok := core.FindByID(o, "orders-table").(*inputs.Tree)
	if !ok {
		return
	}
	const customerCol = 1
	tr.SetColumnFilter(customerCol, inputs.ColumnFilter{Op: inputs.FilterContains, Value: text})
}

// activity is one entry in the selected order's history.
type activity struct {
	When, What string
}

// sampleActivity is the in-memory history the side card shows.
var sampleActivity = []activity{
	{"Nov 18, 09:12", "Order created by Dana Whitfield"},
	{"Nov 18, 11:40", "Credit check passed"},
	{"Nov 19, 08:05", "Sent for manager approval"},
}

// ActivitySource is the "Function Call" source the side card's activity list
// binds to: each entry is a row whose label is what happened and whose detail
// line is when.
func (o *Orders) ActivitySource() inputs.DataSource {
	return &inputs.SliceSource[activity]{
		Items: sampleActivity,
		Key:   func(a activity) inputs.RowKey { return inputs.RowKey(a.When) },
		Row: func(a activity) inputs.Row {
			return inputs.Row{
				Key:    inputs.RowKey(a.When),
				Label:  a.What,
				Detail: a.When,
				Texts:  []string{a.What},
				Record: map[string]any{"when": a.When, "what": a.What},
			}
		},
	}
}
