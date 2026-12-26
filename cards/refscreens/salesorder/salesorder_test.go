package salesorder

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// Reference-screen harness. Copy this file next to your own screen and change
// the four names below; everything else is generic.
const (
	screenName  = "salesorder"             // PNG / layout file prefix
	glimmerFile = "sales_order.glimmer.go" // the designer-owned file
	pageW       = 1440                     // desktop render size
	pageH       = 900
)

func newScreen() core.Widget { return NewSalesOrder() }

// TestScreenRenders builds the COMPILED page (Build + bindData, so the PNG
// shows the real in-memory rows), lays it out at pageW×pageH and draws it on
// the CPU rasteriser in the light and the dark theme. It always checks that
// the bound table received its rows; it writes PNGs and a layout map only when
// REFSCREEN_OUT names a directory:
//
//	REFSCREEN_OUT=/c/tmp/out go test ./cards/refscreens/salesorder -run TestScreenRenders -v
func TestScreenRenders(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out != "" {
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })

	for _, mode := range []struct {
		name string
		th   *theme.Theme
	}{{"light", themes.Light()}, {"dark", themes.Dark()}} {
		t.Run(mode.name, func(t *testing.T) {
			theme.SetTheme(mode.th)
			root := newScreen()
			t.Cleanup(func() { core.FireUnmount(root) })

			root.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
			root.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
			activateRow(root, 3)
			surf := canvas.NewCPUSurface(pageW, pageH)
			surf.FillRect(image.Rect(0, 0, pageW, pageH), theme.Active().Tokens.Surface)
			root.Draw(surf)

			assertBoundRows(t, root)

			if out == "" {
				return
			}
			png1 := filepath.Join(out, fmt.Sprintf("%s-%s.png", screenName, mode.name))
			f, err := os.Create(png1)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, surf.Image()); err != nil {
				t.Fatal(err)
			}
			t.Logf("wrote %s", png1)
			if mode.name == "light" {
				lm := filepath.Join(out, screenName+"-layout.json")
				if err := writeLayoutMap(lm, root); err != nil {
					t.Fatal(err)
				}
				t.Logf("wrote %s", lm)
			}
		})
	}
}

// assertBoundRows fails when a Tree in the page has a source but no rows —
// the PNG would show an empty table and hide a broken binding.
func assertBoundRows(t *testing.T, root core.Widget) {
	t.Helper()
	walk(root, func(w core.Widget, _ int) {
		tr, ok := w.(*inputs.Tree)
		if !ok || tr.Source() == nil {
			return
		}
		n := 0
		tr.Source().Page("", 0, 0, func(p inputs.Page, err error) { n = len(p.Items) })
		if n == 0 {
			t.Errorf("tree %q is bound but its source served no rows", tr.ID())
		}
	})
}

// TestScreenPageCheck runs the page-level conformance checks (clipping,
// ragged-width, widget-overlap, off-grid-spacing, text-truncation,
// text-contrast, unbound-view, empty-container, touching-buttons and the button
// rules) on the PARSED glimmer file at the desktop size, once per tab of the
// TabView with every Accordion section open. Every finding fails the test.
func TestScreenPageCheck(t *testing.T) {
	findings, err := pagecheck.CheckGlimmerFile(glimmerFile, pageW, pageH)
	if err != nil {
		t.Fatalf("the designer's reader refuses %s: %v", glimmerFile, err)
	}
	for _, f := range findings {
		t.Errorf("[%s] %s", f.Rule, f.Message)
	}
	sweepPage(t, glimmerFile, pageW, pageH, func() core.Widget { return designerPage(t, glimmerFile) })
}

// TestCompiledPageCheck runs the same rules on the COMPILED page, which holds
// the real line items instead of the designer's placeholder rows.
func TestCompiledPageCheck(t *testing.T) {
	sweepPage(t, glimmerFile, pageW, pageH, newScreen)
}

// layoutRect is one widget's laid-out rectangle, in page pixels.
type layoutRect struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Depth int    `json:"depth"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
}

// writeLayoutMap writes every widget with an id (document order) as JSON.
func writeLayoutMap(path string, root core.Widget) error {
	var rects []layoutRect
	walk(root, func(w core.Widget, depth int) {
		if w.ID() == "" || !w.Base().IsVisible() {
			return
		}
		b := w.Bounds()
		typ := strings.TrimPrefix(fmt.Sprintf("%T", w), "*")
		rects = append(rects, layoutRect{w.ID(), typ, depth, b.X, b.Y, b.W, b.H})
	})
	raw, err := json.MarshalIndent(rects, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func walk(w core.Widget, fn func(core.Widget, int)) { walkDepth(w, 0, fn) }

func walkDepth(w core.Widget, d int, fn func(core.Widget, int)) {
	fn(w, d)
	for _, c := range w.Children() {
		walkDepth(c, d+1, fn)
	}
}

// TestScreenSizes renders the full-height page (the body scrolls at 900) and a
// narrow width, so the parts below the fold and the narrow behaviour can be
// read. Writes PNGs only when REFSCREEN_OUT is set.
func TestScreenSizes(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out == "" {
		t.Skip("REFSCREEN_OUT not set")
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	for _, sz := range []struct {
		name string
		w, h int
		th   *theme.Theme
		tab  int
	}{
		{"tall-light", 1440, 1700, themes.Light(), 0},
		{"tall-dark", 1440, 1700, themes.Dark(), 0},
		{"narrow-light", 800, 1500, themes.Light(), 0},
		{"shipping-light", 1440, 1100, themes.Light(), 1},
		{"billing-light", 1440, 1100, themes.Light(), 2},
		{"system-light", 1440, 1100, themes.Light(), 6},
	} {
		theme.SetTheme(sz.th)
		root := newScreen()
		if tv, ok := core.FindByID(root, "so-tabs").(*inputs.TabView); ok {
			tv.Select(sz.tab)
		}
		root.Measure(render.Constraints{MaxW: sz.w, MaxH: sz.h})
		root.Layout(render.Rect{X: 0, Y: 0, W: sz.w, H: sz.h})
		activateRow(root, 3)
		surf := canvas.NewCPUSurface(sz.w, sz.h)
		surf.FillRect(image.Rect(0, 0, sz.w, sz.h), theme.Active().Tokens.Surface)
		root.Draw(surf)
		f, err := os.Create(filepath.Join(out, fmt.Sprintf("%s-%s.png", screenName, sz.name)))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, surf.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
		core.FireUnmount(root)
	}
}

// activateRow selects grid row i, the way a click on it would, so the render
// shows the active-row highlight.
func activateRow(root core.Widget, i int) {
	tr, _ := core.FindByID(root, "so-items-grid").(*inputs.Tree)
	if tr == nil {
		return
	}
	if nodes := tr.VisibleNodes(); i < len(nodes) {
		tr.Select(nodes[i])
	}
}

func labelText(t *testing.T, root core.Widget, id string) string {
	t.Helper()
	l, ok := core.FindByID(root, id).(*inputs.Label)
	if !ok {
		t.Fatalf("no label %q", id)
	}
	return l.Text
}

func laidOut(o *SalesOrder) {
	o.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
	o.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
}

// TestBuildTotalsMatchData: the static text Build declares for the Summary box
// is what the data computes, so the designer view and the running page agree.
func TestBuildTotalsMatchData(t *testing.T) {
	theme.SetTheme(themes.Light())
	o := &SalesOrder{BaseWidget: core.NewBaseWidget("sales-order")}
	o.Build()
	built := map[string]string{}
	ids := []string{"so-sum-subtotal-value", "so-sum-discount-value", "so-sum-tax-value", "so-sum-shipping-value", "so-sum-total-value", "so-foot-count", "so-foot-total-value"}
	for _, id := range ids {
		built[id] = labelText(t, o, id)
	}
	o.wire()
	for _, id := range ids {
		if got := labelText(t, o, id); got != built[id] {
			t.Errorf("%s: Build declares %q, data computes %q", id, built[id], got)
		}
	}
}

// TestEditingLinesRecomputesTotals drives the grid the way the user does: a
// cell edit and the row buttons, and checks Amount and every total follow.
func TestEditingLinesRecomputesTotals(t *testing.T) {
	theme.SetTheme(themes.Light())
	o := NewSalesOrder()
	laidOut(o)
	tr := core.FindByID(o, "so-items-grid").(*inputs.Tree)
	nodes := tr.VisibleNodes()
	if len(nodes) < 8 {
		t.Fatalf("want 8+ line items, got %d", len(nodes))
	}
	tr.Mutator.UpdateCell(nodes[0], 2, "3") // 3 racks at 1,450.00
	if got := o.book.src.Items[0]; got.amountCents() != 435000 {
		t.Errorf("amount after qty edit = %d, want 435000", got.amountCents())
	}
	if got, want := labelText(t, o, "so-sum-subtotal-value"), "$"+money(computeTotals(o.book.src.Items, o.book.shipping).Subtotal); got != want {
		t.Errorf("subtotal = %q, want %q", got, want)
	}
	tr.Mutator.UpdateCell(nodes[0], 2, "abc") // junk is refused, nothing changes
	if o.book.src.Items[0].QtyMilli != 3000 {
		t.Errorf("junk quantity was accepted")
	}
	n := len(o.book.src.Items)
	o.addLine()
	o.copyPrevious()
	if len(o.book.src.Items) != n+2 {
		t.Errorf("Add + Copy Previous: %d lines, want %d", len(o.book.src.Items), n+2)
	}
	laidOut(o)
	tr.Select(tr.VisibleNodes()[0])
	o.insertLine()
	if len(o.book.src.Items) != n+3 || o.book.src.Items[0].Item != "New item" {
		t.Errorf("Insert did not put a line above the selection")
	}
	laidOut(o)
	tr.ClearSelection()
	tr.Select(tr.VisibleNodes()[0])
	o.removeLine()
	if len(o.book.src.Items) != n+2 {
		t.Errorf("Remove: %d lines, want %d", len(o.book.src.Items), n+2)
	}
	if got := labelText(t, o, "so-foot-count"); !strings.HasPrefix(got, fmt.Sprintf("%d lines", n+2)) {
		t.Errorf("footer count = %q", got)
	}
}

// TestSaveNeedsPO: Save is blocked, and says why, while the required PO # is
// empty; typing a number clears the error and Save then succeeds.
func TestSaveNeedsPO(t *testing.T) {
	theme.SetTheme(themes.Light())
	o := NewSalesOrder()
	const note = "so-saved-note"
	if got := labelText(t, o, note); got != "All changes saved" {
		t.Fatalf("fresh page caption = %q", got)
	}
	o.save()
	if got := labelText(t, o, note); got != "Not saved: PO # is required" {
		t.Errorf("Save with no PO # left caption %q", got)
	}
	po := core.FindByID(o, "so-po").(*inputs.TextInput)
	po.SetText("PO-77120")
	if got := labelText(t, o, note); got != "Unsaved changes" {
		t.Errorf("typing the PO # left caption %q", got)
	}
	o.save()
	if got := labelText(t, o, note); got != "All changes saved" || o.dirty {
		t.Errorf("Save with a PO # left caption %q dirty=%v", got, o.dirty)
	}
}

// TestShippingCostFeedsSummary: the Shipping Cost field on the Shipping tab
// drives the Summary box and the grand total.
func TestShippingCostFeedsSummary(t *testing.T) {
	theme.SetTheme(themes.Light())
	o := NewSalesOrder()
	core.FindByID(o, "so-shipcost").(*inputs.NumberInput).SetValue(200)
	if got := labelText(t, o, "so-sum-shipping-value"); got != "$200.00" {
		t.Errorf("shipping = %q", got)
	}
	want := "$" + money(computeTotals(o.book.src.Items, 20000).Total)
	if got := labelText(t, o, "so-sum-total-value"); got != want {
		t.Errorf("total = %q, want %q", got, want)
	}
}

// TestCancelDiscardsEdits: Cancel restores the sample lines, the shipping cost
// and the saved caption.
func TestCancelDiscardsEdits(t *testing.T) {
	theme.SetTheme(themes.Light())
	o := NewSalesOrder()
	laidOut(o)
	n := len(o.book.src.Items)
	o.addLine()
	core.FindByID(o, "so-shipcost").(*inputs.NumberInput).SetValue(999)
	o.revert()
	if len(o.book.src.Items) != n {
		t.Errorf("Cancel left %d lines, want %d", len(o.book.src.Items), n)
	}
	if got := labelText(t, o, "so-sum-shipping-value"); got != "$120.00" {
		t.Errorf("Cancel left shipping %q", got)
	}
	if got := labelText(t, o, "so-saved-note"); got != "Changes discarded" || o.dirty {
		t.Errorf("Cancel left caption %q dirty=%v", got, o.dirty)
	}
}

// TestSalesOrderCancelIsText: the footer Cancel buttons beside a Filled Save
// are Text, per the button rules — Cancel is the quiet dismissal.
func TestSalesOrderCancelIsText(t *testing.T) {
	o := NewSalesOrder()
	for _, id := range []string{"so-top-cancel", "so-bottom-cancel"} {
		btn, ok := core.FindByID(o, id).(*inputs.Button)
		if !ok {
			t.Fatalf("%s is not a *inputs.Button", id)
		}
		if btn.Variant != theme.ButtonText {
			t.Errorf("%s Variant = %v, want Text", id, btn.Variant)
		}
	}
}
