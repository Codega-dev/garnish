package paydash

import (
	"fmt"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// Payments is the payments list page: its child tree is declared in
// payments.glimmer.go, its table rows come from PaymentsSource.
//
// **invariant:** NewPayments always returns a fully built page; Build (which
// binds data) has run, so a caller never sees an empty tree.
type Payments struct {
	*core.BaseWidget

	rows    []payment // newest first; the page owns its copy of the sample payments
	status  int       // index into statusTabs of the selected status card; 0 is All
	created int       // payments made with the Create payment button
}

// NewPayments builds the page. Nullary, so the designer canvas can construct it.
func NewPayments() *Payments {
	p := &Payments{BaseWidget: core.NewBaseWidget("payments"), rows: append([]payment(nil), allPayments...)}
	p.Build()
	p.useCellTemplates()
	p.selectStatus(0)
	return p
}

// payment is one row of the payments table.
type payment struct {
	ID, Amount, Status, Icon, Color string
	Method, Description, Customer   string
	Created, Refunded               string
}

// statusTabs are the segmented status cards; the first (All) matches every row.
var statusTabs = []string{"All", "Succeeded", "Refunded", "Disputed", "Failed", "Uncaptured"}

var (
	payBrands    = []string{"Visa", "Mastercard", "Amex", "Discover", "Visa", "Mastercard", "Visa"}
	payCustomers = []string{
		"mira.okafor@example.com", "j.lindqvist@example.com", "billing@harborlane.example",
		"tomas.rey@example.com", "ops@brightwave.example", "ana.petrov@example.com",
		"finance@northwind.example", "li.chen@example.com", "sam.whitaker@example.com",
		"orders@fernhill.example", "d.abara@example.com", "hello@tidepool.example",
		"k.nakamura@example.com", "accounts@oakridge.example", "r.dubois@example.com",
		"priya.nair@example.com",
	}
	payDescriptions = []string{
		"Subscription creation", "Subscription update", "Order #%d", "Invoice %06X-%04d",
		"Payment for Pro plan", "Coffee subscription, monthly", "Gift card top-up", "Workshop ticket",
	}
)

// payHash is a small deterministic mixer: the same row index always yields the
// same sample, so the page renders identically on every run.
func payHash(i, salt int) int {
	h := uint32(i*2654435761) ^ uint32(salt*40503+0x9e3779b9)
	h ^= h >> 15
	h *= 2246822519
	h ^= h >> 13
	return int(h & 0x7fffffff)
}

// samplePayments builds n deterministic payment rows, newest first.
func samplePayments(n int) []payment {
	rows := make([]payment, n)
	now := time.Date(2026, 11, 24, 14, 33, 0, 0, time.Local)
	for i := range rows {
		cents := 900 + payHash(i, 1)%48000
		if payHash(i, 2)%9 == 0 {
			cents = 100000 + payHash(i, 3)%250000
		}
		status, icon, color := "Succeeded", "check_circle", "Success"
		switch r := payHash(i, 4) % 100; {
		case r < 5:
			status, icon, color = "Refunded", "undo", "Info"
		case r < 6:
			status, icon, color = "Disputed", "warning", "Warning"
		case r < 14:
			status, icon, color = "Failed", "error", "Error"
		case r < 15:
			status, icon, color = "Uncaptured", "schedule", "Default"
		}
		created := now.Add(-time.Duration(i*19+payHash(i, 5)%11) * time.Minute)
		refunded := ""
		if status == "Refunded" {
			refunded = created.Add(time.Duration(6+payHash(i, 6)%70) * time.Hour).Format("2006-01-02T15:04:05")
		}
		desc := payDescriptions[payHash(i, 7)%len(payDescriptions)]
		switch desc {
		case "Order #%d":
			desc = fmt.Sprintf(desc, 10200+n-i)
		case "Invoice %06X-%04d":
			desc = fmt.Sprintf(desc, 0x4A2C91+payHash(i, 8)%0xFFFF, 1+payHash(i, 9)%40)
		}
		rows[i] = payment{
			ID:          fmt.Sprintf("py_3Q%05d", 90000-i),
			Amount:      fmt.Sprintf("$%s USD", money(cents)),
			Status:      status,
			Icon:        icon,
			Color:       color,
			Method:      fmt.Sprintf("%s •••• %04d", payBrands[payHash(i, 10)%len(payBrands)], payHash(i, 11)%10000),
			Description: desc,
			Customer:    payCustomers[payHash(i, 12)%len(payCustomers)],
			Created:     created.Format("2006-01-02T15:04:05"),
			Refunded:    refunded,
		}
	}
	return rows
}

// money formats cents as 1,234.56.
func money(cents int) string {
	whole := fmt.Sprint(cents / 100)
	out := ""
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			out += ","
		}
		out += string(c)
	}
	return fmt.Sprintf("%s.%02d", out, cents%100)
}

var allPayments = samplePayments(1204)

// PaymentsSourceColumns is the design-time column menu the binding wizard
// offers for PaymentsSource.
func (p *Payments) PaymentsSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Amount", Field: "amount"}, {Title: "Status", Field: "status"},
		{Title: "Payment method", Field: "method"}, {Title: "Description", Field: "description"},
		{Title: "Customer", Field: "customer"}, {Title: "Date", Field: "created"},
		{Title: "Refunded date", Field: "refunded"},
	}
}

// useCellTemplates gives the Status column its chip cell. A column's
// CellTemplate declares the widget by catalog name and maps its fields to row
// fields (Label from "status", Color and Icon from the row's colour and icon),
// so no widget is built here. The designer's reader does not model a
// CellTemplate inside SetColumns yet (it would reject the whole column list),
// so the template is laid over the Build-declared columns after Build; it moves
// into Build once the reader models it.
func (p *Payments) useCellTemplates() {
	t, ok := core.FindByID(p, "payments-table").(*inputs.Tree)
	if !ok {
		return
	}
	cols := t.Columns()
	for i := range cols {
		if cols[i].Field == "status" {
			cols[i].CellTemplate = &inputs.CellTemplate{Widget: "Chip", Props: map[string]string{
				"Color": "color", "Icon": "icon", "Label": "status",
			}}
		}
	}
	t.SetColumns(cols)
}

// shown returns the rows the table serves: every payment, or only those whose
// status is the selected status card's.
func (p *Payments) shown() []payment {
	if p.status == 0 {
		return p.rows
	}
	var out []payment
	for _, r := range p.rows {
		if r.Status == statusTabs[p.status] {
			out = append(out, r)
		}
	}
	return out
}

// count returns how many payments have the given status card's status.
func (p *Payments) count(card int) int {
	if card == 0 {
		return len(p.rows)
	}
	n := 0
	for _, r := range p.rows {
		if r.Status == statusTabs[card] {
			n++
		}
	}
	return n
}

// PaymentsSource is the "Function Call" source the payments table binds to:
// every payment of the selected status in memory, paged by the table's own
// footer. Rows carry plain values; the Status column's chip is its cell
// template, reading the row's status, colour and icon.
func (p *Payments) PaymentsSource() inputs.DataSource {
	return &inputs.SliceSource[payment]{
		Items: p.shown(),
		Key:   func(r payment) inputs.RowKey { return inputs.RowKey(r.ID) },
		Row: func(r payment) inputs.Row {
			return inputs.Row{
				Key:   inputs.RowKey(r.ID),
				Label: r.Amount,
				Texts: []string{r.Amount, r.Status, r.Method, r.Description, r.Customer, r.Created, r.Refunded},
				Record: map[string]any{
					"id": r.ID, "amount": r.Amount, "status": r.Status, "icon": r.Icon, "color": r.Color,
					"method": r.Method, "description": r.Description, "customer": r.Customer,
					"created": r.Created, "refunded": r.Refunded,
				},
			}
		},
	}
}

// selectStatus marks status card i as the selected tab, clears the others and
// shows only the payments with that status.
func (p *Payments) selectStatus(i int) {
	p.status = i
	p.refresh()
}

// createPayment records a new succeeded payment at the top of the list.
func (p *Payments) createPayment() {
	p.created++
	p.rows = append([]payment{{
		ID:          fmt.Sprintf("py_new%03d", p.created),
		Amount:      "$" + money(2500*p.created) + " USD",
		Status:      "Succeeded",
		Icon:        "check_circle",
		Color:       "Success",
		Method:      "Visa •••• 4242",
		Description: "Payment created in the dashboard",
		Customer:    payCustomers[p.created%len(payCustomers)],
		Created:     time.Date(2026, 11, 24, 14, 40, 0, 0, time.Local).Format("2006-01-02T15:04:05"),
	}}, p.rows...)
	p.refresh()
}

// refresh redraws the status cards (selection and counts) and serves the table
// again for the selected status.
func (p *Payments) refresh() {
	for j := range statusTabs {
		if c, ok := core.FindByID(p, fmt.Sprintf("payments-tab-%d", j)).(*inputs.Card); ok {
			c.SetSelected(j == p.status)
		}
		if l, ok := core.FindByID(p, fmt.Sprintf("payments-tab-%d-count", j)).(*inputs.Label); ok {
			l.SetText(grouped(p.count(j)))
		}
	}
	if t, ok := core.FindByID(p, "payments-table").(*inputs.Tree); ok {
		t.SetSource(p.PaymentsSource())
	}
}

// grouped formats n with thousands separators.
func grouped(n int) string { return money(n * 100)[:len(money(n*100))-3] }
