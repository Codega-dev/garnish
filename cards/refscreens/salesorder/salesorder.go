package salesorder

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/datetime"
	"github.com/ricochet2200/glimmer/inputs"
)

// SalesOrder is the reference sales-order transaction form: its child tree is
// declared in sales_order.glimmer.go, its line items come from LinesSource and
// are edited in place through lineBook.
//
// **invariant:** NewSalesOrder always returns a fully built page: Build (which
// binds data) has run and the grid's mutator is installed, so a caller never
// sees an empty tree or a read-only grid.
// **invariant:** the "so-saved-note" caption reads "All changes saved" exactly
// while dirty is false; any edit to a line, the shipping cost or the PO # sets
// dirty, and only a Save that passes validation (or Cancel) clears it.
type SalesOrder struct {
	*core.BaseWidget
	book  *lineBook
	dirty bool
}

// NewSalesOrder builds the page. Nullary, so the designer canvas can construct it.
func NewSalesOrder() *SalesOrder {
	o := &SalesOrder{BaseWidget: core.NewBaseWidget("sales-order")}
	o.Build()
	o.wire()
	return o
}

// line is one sales-order line item. Money is held in cents, quantity in
// thousandths, so the computed Amount column never drifts.
type line struct {
	ID         string
	Item       string
	Desc       string
	QtyMilli   int64
	Units      string
	PriceLevel string
	RateCents  int64
	TaxCode    string
	Commit     string
}

// amountCents is the computed Amount column: quantity times rate, rounded.
func (l line) amountCents() int64 {
	return (l.QtyMilli*l.RateCents + 500) / 1000
}

// sampleLines are the in-memory line items the grid shows.
func sampleLines() []line {
	return []line{
		{"L1", "RK-4200", "Equipment rack, 42U, black", 2000, "Each", "Base Price", 145000, "CA-TAX", "Available Qty"},
		{"L2", "SW-2448", "Managed switch, 48-port PoE", 4000, "Each", "Volume Tier 1", 98000, "CA-TAX", "Available Qty"},
		{"L3", "CB-CAT6-3M", "Patch cable, Cat6, 3 m", 120000, "Each", "Base Price", 425, "CA-TAX", "Available Qty"},
		{"L4", "PD-3000", "Rack PDU, 3 kW, 16 outlets", 4000, "Each", "Base Price", 38900, "CA-TAX", "Backorder"},
		{"L5", "UP-1500", "UPS, 1500 VA, rack mount", 2000, "Each", "Partner", 61250, "CA-TAX", "Available Qty"},
		{"L6", "FW-300", "Firewall appliance, 300 Mbps", 1000, "Each", "Base Price", 340000, "CA-TAX", "Available Qty"},
		{"L7", "SP-3Y", "Support plan, 3 year, 24x7", 1000, "Each", "Contract", 215000, "EXEMPT", "Do Not Commit"},
		{"L8", "INS-STD", "Installation labor, standard", 16000, "Hour", "Services", 13500, "EXEMPT", "Do Not Commit"},
		{"L9", "RK-BLNK", "Blanking panel kit, 1U", 10000, "Each", "Base Price", 1850, "CA-TAX", "Available Qty"},
	}
}

// money formats cents as 1,234.56 (negative amounts keep the sign in front).
func money(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	whole := strconv.FormatInt(cents/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	s := fmt.Sprintf("%s.%02d", b.String(), cents%100)
	if neg {
		return "-" + s
	}
	return s
}

// qtyText formats a thousandths quantity without trailing zeros.
func qtyText(milli int64) string {
	if milli%1000 == 0 {
		return strconv.FormatInt(milli/1000, 10)
	}
	return strings.TrimRight(fmt.Sprintf("%.3f", float64(milli)/1000), "0")
}

// parseMoney reads "$1,234.56" or "1234.5" into cents; ok is false on junk.
func parseMoney(s string) (int64, bool) {
	s = strings.NewReplacer("$", "", ",", "", " ", "").Replace(s)
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	if f < 0 {
		return int64(f*100 - 0.5), true
	}
	return int64(f*100 + 0.5), true
}

// parseQty reads a quantity into thousandths; ok is false on junk or negatives.
func parseQty(s string) (int64, bool) {
	s = strings.NewReplacer(",", "", " ", "").Replace(s)
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return 0, false
	}
	return int64(f*1000 + 0.5), true
}

// totals are the Summary box figures, all in cents.
type totals struct {
	Subtotal, Discount, Tax, Shipping, Total int64
	Lines                                    int
	QtyMilli                                 int64
}

const (
	discountBasisPoints = 500 // 5.00% volume discount
	taxBasisPoints      = 825 // 8.25% sales tax
	shippingCents       = 12000
)

// computeTotals derives the Summary box from the lines and the shipping cost.
func computeTotals(ls []line, shipping int64) totals {
	var t totals
	for _, l := range ls {
		t.Subtotal += l.amountCents()
		t.QtyMilli += l.QtyMilli
	}
	t.Lines = len(ls)
	t.Discount = (t.Subtotal*discountBasisPoints + 5000) / 10000
	t.Tax = ((t.Subtotal-t.Discount)*taxBasisPoints + 5000) / 10000
	t.Shipping = shipping
	t.Total = t.Subtotal - t.Discount + t.Tax + t.Shipping
	return t
}

// lineFields names the record key behind each grid column.
var lineFields = []string{"item", "desc", "qty", "units", "level", "rate", "amount", "tax", "commit"}

// pairs turns plain labels into dropdown options whose value is the label.
func pairs(labels ...string) []inputs.ComboOption {
	out := make([]inputs.ComboOption, len(labels))
	for i, l := range labels {
		out[i] = inputs.ComboOption{Value: l, Label: l}
	}
	return out
}

// lineOptions are the in-cell dropdown choices, by grid column.
var lineOptions = map[int][]inputs.ComboOption{
	0: pairs("RK-4200", "SW-2448", "CB-CAT6-3M", "PD-3000", "UP-1500", "FW-300", "SP-3Y", "INS-STD", "RK-BLNK", "New item"),
	4: pairs("Base Price", "Volume Tier 1", "Partner", "Contract", "Services"),
	8: pairs("Available Qty", "Backorder", "Do Not Commit"),
}

// lineBook owns the line items and is the grid's RowMutator: it turns a cell
// edit into a changed line, recomputes Amount, and refreshes the page totals.
//
// **invariant:** src.Items is the only copy of the lines; every mutation goes
// through src's Insert/Update/Remove so the grid's change feed stays in step,
// and every mutation ends in onChange so the page totals are never stale.
type lineBook struct {
	src      *inputs.SliceSource[line]
	tree     *inputs.Tree
	onChange func(totals)
	next     int
	shipping int64
}

func newLineBook() *lineBook {
	b := &lineBook{next: 100, shipping: shippingCents}
	b.src = &inputs.SliceSource[line]{
		Items: sampleLines(),
		Key:   func(l line) inputs.RowKey { return inputs.RowKey(l.ID) },
		Row:   lineRow,
	}
	return b
}

// lineRow renders one line as a grid row; Amount is computed here.
func lineRow(l line) inputs.Row {
	amount := money(l.amountCents())
	qty := qtyText(l.QtyMilli)
	rate := money(l.RateCents)
	return inputs.Row{
		Key:   inputs.RowKey(l.ID),
		Label: l.Item,
		Texts: []string{l.Item, l.Desc, qty, l.Units, l.PriceLevel, rate, amount, l.TaxCode, l.Commit},
		Record: map[string]any{
			"item": l.Item, "desc": l.Desc, "qty": qty, "units": l.Units,
			"level": l.PriceLevel, "rate": rate, "amount": amount,
			"tax": l.TaxCode, "commit": l.Commit,
		},
	}
}

func (b *lineBook) changed() {
	if b.onChange != nil {
		b.onChange(computeTotals(b.src.Items, b.shipping))
	}
}

func (b *lineBook) find(key inputs.RowKey) (line, bool) {
	for _, l := range b.src.Items {
		if inputs.RowKey(l.ID) == key {
			return l, true
		}
	}
	return line{}, false
}

// UpdateCell commits one edited cell. Amount (col 6) is computed and ignores edits.
func (b *lineBook) UpdateCell(node *inputs.TreeNode, col int, text string) {
	if b.tree == nil {
		return
	}
	l, ok := b.find(b.tree.RowKeyOf(node))
	if !ok {
		return
	}
	switch col {
	case 0:
		l.Item = text
	case 1:
		l.Desc = text
	case 2:
		q, ok := parseQty(text)
		if !ok {
			return
		}
		l.QtyMilli = q
	case 3:
		l.Units = text
	case 4:
		l.PriceLevel = text
	case 5:
		r, ok := parseMoney(text)
		if !ok {
			return
		}
		l.RateCents = r
	case 7:
		l.TaxCode = text
	case 8:
		l.Commit = text
	default:
		return
	}
	b.src.Update(inputs.RowKey(l.ID), l)
	b.changed()
}

// InsertRow appends a line from per-column text (the grid's inline add row).
func (b *lineBook) InsertRow(cells []string, done func(ok bool)) {
	l := b.blank()
	at := func(i int) string {
		if i < len(cells) {
			return strings.TrimSpace(cells[i])
		}
		return ""
	}
	if v := at(0); v != "" {
		l.Item = v
	}
	l.Desc = at(1)
	if q, ok := parseQty(at(2)); ok {
		l.QtyMilli = q
	}
	if r, ok := parseMoney(at(5)); ok {
		l.RateCents = r
	}
	b.src.Append(l)
	b.changed()
	if done != nil {
		done(true)
	}
}

// DeleteRow removes the line behind node.
func (b *lineBook) DeleteRow(node *inputs.TreeNode) {
	if b.tree == nil {
		return
	}
	b.src.Remove(b.tree.RowKeyOf(node))
	b.changed()
}

func (b *lineBook) blank() line {
	b.next++
	return line{
		ID: "L" + strconv.Itoa(b.next), Item: "New item", QtyMilli: 1000,
		Units: "Each", PriceLevel: "Base Price", TaxCode: "CA-TAX", Commit: "Available Qty",
	}
}

// selectedIndex is the position of the first selected line, or -1.
func (b *lineBook) selectedIndex() int {
	if b.tree == nil {
		return -1
	}
	for _, n := range b.tree.SelectedNodes() {
		key := b.tree.RowKeyOf(n)
		for i, l := range b.src.Items {
			if inputs.RowKey(l.ID) == key {
				return i
			}
		}
	}
	return -1
}

// wire installs what has no statement form in Build: the grid's mutator, its
// in-cell dropdown hook, the computed totals and the date fields' label and
// value (the reader does not model the datetime package). Every signal subscription
// lives in Build's Wires section. It runs once from NewSalesOrder, after Build.
func (o *SalesOrder) wire() {
	tree, _ := core.FindByID(o, "so-items-grid").(*inputs.Tree)
	if tree == nil {
		return
	}
	o.book = &lineBook{next: 100, shipping: shippingCents}
	if src, ok := tree.Source().(*inputs.SliceSource[line]); ok {
		o.book.src = src
	}
	o.book.tree = tree
	o.book.onChange = o.onTotalsChanged
	tree.Mutator = o.book
	tree.Designer.CellDropdownFor = func(node *inputs.TreeNode, col int) *inputs.CellDropdown {
		opts, ok := lineOptions[col]
		if !ok || node == nil || node.Record == nil {
			return nil
		}
		cur, _ := node.Record[lineFields[col]].(string)
		return &inputs.CellDropdown{Options: opts, Value: cur}
	}
	o.showTotals(computeTotals(o.book.src.Items, o.book.shipping))
	// The reader's widget schema does not scan the datetime package, so a
	// DateField's Label, Required and Value have no statement form in Build.
	for _, f := range []struct {
		id, label string
		on        time.Time
	}{
		{"so-date", "Date", time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)},
		{"so-shipdate", "Ship Date", time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)},
	} {
		if d, ok := core.FindByID(o, f.id).(*datetime.DateField); ok {
			d.SetLabel(f.label)
			d.SetRequired(true)
			d.SetValue(f.on)
		}
	}
}

// LinesSource is the "Function Call" source the Items grid binds to: the
// binding wizard discovers it by its func() inputs.DataSource signature. It
// returns nil Columns so the grid keeps the columns Build() authors.
func (o *SalesOrder) LinesSource() inputs.DataSource { return newLineBook().src }

// LinesSourceColumns is the design-time column menu the binding wizard offers
// for LinesSource. Keep the body a plain composite literal.
func (o *SalesOrder) LinesSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Item", Field: "item"},
		{Title: "Description", Field: "desc"},
		{Title: "Quantity", Field: "qty"},
		{Title: "Units", Field: "units"},
		{Title: "Price Level", Field: "level"},
		{Title: "Rate", Field: "rate"},
		{Title: "Amount", Field: "amount"},
		{Title: "Tax Code", Field: "tax"},
		{Title: "Commit", Field: "commit"},
	}
}

// showTotals writes the Summary box and the grid footer.
func (o *SalesOrder) showTotals(t totals) {
	set := func(id, text string) {
		if l, ok := core.FindByID(o, id).(*inputs.Label); ok {
			l.SetText(text)
		}
	}
	set("so-sum-subtotal-value", "$"+money(t.Subtotal))
	set("so-sum-discount-value", "-$"+money(t.Discount))
	set("so-sum-tax-value", "$"+money(t.Tax))
	set("so-sum-shipping-value", "$"+money(t.Shipping))
	set("so-sum-total-value", "$"+money(t.Total))
	set("so-foot-count", fmt.Sprintf("%d lines, %s units", t.Lines, qtyText(t.QtyMilli)))
	set("so-foot-total-value", "$"+money(t.Subtotal))
}

// addLine appends a blank line (the Add row button).
func (o *SalesOrder) addLine() {
	o.book.src.Append(o.book.blank())
	o.book.changed()
}

// insertLine inserts a blank line above the selected one (or first).
func (o *SalesOrder) insertLine() {
	at := o.book.selectedIndex()
	if at < 0 {
		at = 0
	}
	o.book.src.Insert(at, o.book.blank())
	o.book.changed()
}

// removeLine removes the selected line.
func (o *SalesOrder) removeLine() {
	at := o.book.selectedIndex()
	if at < 0 {
		return
	}
	o.book.src.Remove(inputs.RowKey(o.book.src.Items[at].ID))
	o.book.changed()
}

// copyPrevious duplicates the line above the selected one (or the last line).
func (o *SalesOrder) copyPrevious() {
	items := o.book.src.Items
	if len(items) == 0 {
		return
	}
	from := len(items) - 1
	at := len(items)
	if i := o.book.selectedIndex(); i >= 0 {
		at = i + 1
		from = i
	}
	dup := items[from]
	dup.ID = o.book.blank().ID
	o.book.src.Insert(at, dup)
	o.book.changed()
}

// cancelEdit drops the row selection (the Cancel row button).
func (o *SalesOrder) cancelEdit() {
	o.book.tree.ClearSelection()
}

// setNote writes the caption beside the title that tells whether the order is
// saved.
func (o *SalesOrder) setNote(text string) {
	if l, ok := core.FindByID(o, "so-saved-note").(*inputs.Label); ok {
		l.SetText(text)
	}
}

// onTotalsChanged refreshes the Summary box and flags the order as edited.
func (o *SalesOrder) onTotalsChanged(t totals) {
	o.showTotals(t)
	o.markDirty()
}

// markDirty flags unsaved edits.
func (o *SalesOrder) markDirty() {
	o.dirty = true
	o.setNote("Unsaved changes")
}

// onPOChanged clears the PO # error once a number is typed and puts it back
// when the field is emptied.
func (o *SalesOrder) onPOChanged(v string) {
	if po, ok := core.FindByID(o, "so-po").(*inputs.TextInput); ok {
		po.SetError(strings.TrimSpace(v) == "")
	}
	o.markDirty()
}

// onShippingChanged takes the Shipping Cost field (dollars) into the Summary.
func (o *SalesOrder) onShippingChanged(dollars float64) {
	if o.book == nil {
		return
	}
	o.book.shipping = int64(math.Round(dollars * 100))
	o.book.changed()
}

// save commits the order. A missing PO # blocks it and says why in the caption.
func (o *SalesOrder) save() {
	if po, ok := core.FindByID(o, "so-po").(*inputs.TextInput); ok && strings.TrimSpace(po.Text()) == "" {
		po.SetError(true)
		o.setNote("Not saved: PO # is required")
		return
	}
	o.dirty = false
	o.setNote("All changes saved")
}

// revert discards every edit: the sample lines and shipping cost come back.
func (o *SalesOrder) revert() {
	if sc, ok := core.FindByID(o, "so-shipcost").(*inputs.NumberInput); ok {
		sc.SetValue(float64(shippingCents) / 100)
	}
	o.book.shipping = shippingCents
	o.book.src.Items = sampleLines()
	o.book.src.Reload()
	o.book.tree.ClearSelection()
	o.showTotals(computeTotals(o.book.src.Items, o.book.shipping))
	o.dirty = false
	o.setNote("Changes discarded")
}
