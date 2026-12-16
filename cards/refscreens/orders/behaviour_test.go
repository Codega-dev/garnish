package orders

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func laidOut(t *testing.T) *Orders {
	t.Helper()
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())
	o := NewOrders()
	t.Cleanup(func() { core.FireUnmount(o) })
	o.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
	o.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
	return o
}

func rowCount(o *Orders) int {
	return len(core.FindByID(o, "orders-table").(*inputs.Tree).VisibleNodes())
}

// TestNewOrderAddsARowAndShowsIt: the primary button does something visible.
func TestNewOrderAddsARowAndShowsIt(t *testing.T) {
	o := laidOut(t)
	before := rowCount(o)
	core.FindByID(o, "orders-new").(*inputs.Button).TriggerClick()
	if got := rowCount(o); got != before+1 {
		t.Fatalf("rows after New order = %d, want %d", got, before+1)
	}
	if got := core.FindByID(o, "orders-detail-status").(*inputs.Label).Text; got != "Draft" {
		t.Errorf("detail status = %q, want Draft", got)
	}
}

// TestSearchFiltersCustomers: typing narrows the table, clearing restores it.
func TestSearchFiltersCustomers(t *testing.T) {
	o := laidOut(t)
	all := rowCount(o)
	search := core.FindByID(o, "orders-search").(*inputs.TextInput)
	search.SetText("acme")
	if got := rowCount(o); got != 1 {
		t.Fatalf("rows for %q = %d, want 1", "acme", got)
	}
	search.SetText("")
	if got := rowCount(o); got != all {
		t.Fatalf("rows after clearing = %d, want %d", got, all)
	}
}
