package paydash

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	appcatalog "example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/cards"
	"example.com/garnish/conformance"
	"example.com/garnish/conformance/pagecheck"
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// Reference-screen harness (the orders harness, extended to two pages in one
// package): each screen is built compiled, laid out, drawn light and dark, and
// its parsed glimmer file runs the page-level checks.
const (
	pageW = 1440 // desktop render size
	pageH = 900
)

type screen struct {
	name        string // PNG / layout file prefix
	glimmerFile string // the designer-owned file
	build       func() core.Widget
	tallH       int // extra full-height render (0 = none), to see below the fold
}

var screens = []screen{
	{"paydash", "paydash.glimmer.go", func() core.Widget { return NewPaydash() }, 2000},
	{"payments", "payments.glimmer.go", func() core.Widget { return NewPayments() }, 0},
}

// render lays out and draws the compiled page at w x h in the active theme.
func renderScreen(root core.Widget, w, h int) *canvas.CPUSurface {
	root.Measure(render.Constraints{MaxW: w, MaxH: h})
	root.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	surf := canvas.NewCPUSurface(w, h)
	surf.FillRect(image.Rect(0, 0, w, h), theme.Active().Tokens.Surface)
	root.Draw(surf)
	return surf
}

func writePNG(t *testing.T, path string, surf *canvas.CPUSurface) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", path)
}

// TestScreenRenders builds each COMPILED page (Build + bindData, so the PNG
// shows the real in-memory data), draws it in light and dark, and writes PNGs
// and a layout map when REFSCREEN_OUT names a directory. It always checks
// that bound tables received rows.
func TestScreenRenders(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out != "" {
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })

	for _, sc := range screens {
		for _, mode := range []struct {
			name string
			th   *theme.Theme
		}{{"light", themes.Light()}, {"dark", themes.Dark()}} {
			t.Run(sc.name+"-"+mode.name, func(t *testing.T) {
				theme.SetTheme(mode.th)
				root := sc.build()
				t.Cleanup(func() { core.FireUnmount(root) })
				surf := renderScreen(root, pageW, pageH)
				assertBoundRows(t, root)
				if out == "" {
					return
				}
				writePNG(t, filepath.Join(out, fmt.Sprintf("%s-%s.png", sc.name, mode.name)), surf)
				if mode.name == "light" {
					lm := filepath.Join(out, sc.name+"-layout.json")
					if err := writeLayoutMap(lm, root); err != nil {
						t.Fatal(err)
					}
				}
				if sc.tallH > 0 {
					root2 := sc.build()
					t.Cleanup(func() { core.FireUnmount(root2) })
					writePNG(t, filepath.Join(out, fmt.Sprintf("%s-%s-tall.png", sc.name, mode.name)), renderScreen(root2, pageW, sc.tallH))
				}
				// narrow render (the original is responsive)
				root3 := sc.build()
				t.Cleanup(func() { core.FireUnmount(root3) })
				writePNG(t, filepath.Join(out, fmt.Sprintf("%s-%s-narrow.png", sc.name, mode.name)), renderScreen(root3, 800, pageH))
			})
		}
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

// pageChecks runs every page-level rule over a laid-out tree. It is the body of
// pagecheck.CheckDocument, which only takes a parsed document and looks at the
// first tab, run here over an arbitrary state of the page.
func pageChecks(root core.Widget, name string) []conformance.Finding {
	var out []conformance.Finding
	if esc := pagecheck.Escapes(root); len(esc) > 0 {
		out = append(out, conformance.Finding{File: name, Rule: conformance.RuleClipping,
			Message: "page clipping: " + esc[0].Describe()})
	}
	for _, check := range []func(core.Widget, string) []conformance.Finding{
		pagecheck.CheckChipContrast, pagecheck.CheckRedundantNesting, pagecheck.CheckRaggedWidth,
		pagecheck.CheckWidgetOverlap, pagecheck.CheckOffGridSpacing, pagecheck.CheckTextTruncation,
		pagecheck.CheckTextContrast, pagecheck.CheckUnboundView, pagecheck.CheckEmptyContainer,
		pagecheck.CheckTouchingButtons, pagecheck.CheckSinglePrimary, pagecheck.CheckActionRun,
		pagecheck.CheckIconFirstAction, pagecheck.CheckIconNeedsLabel,
		pagecheck.CheckIconButtonTooltip, pagecheck.CheckButtonAreaBudget,
	} {
		out = append(out, check(root, name)...)
	}
	return out
}

// layoutAt measures and lays root out at w x h.
func layoutAt(root core.Widget, w, h int) {
	root.Measure(render.Constraints{MaxW: w, MaxH: h})
	root.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
}

// tabViews returns every TabView under root, document order.
func tabViews(root core.Widget) []*inputs.TabView {
	var out []*inputs.TabView
	walk(root, func(w core.Widget, _ int) {
		if tv, ok := w.(*inputs.TabView); ok {
			out = append(out, tv)
		}
	})
	return out
}

// expandAccordions opens every Accordion under root.
func expandAccordions(root core.Widget) {
	walk(root, func(w core.Widget, _ int) {
		if a, ok := w.(*inputs.Accordion); ok {
			a.SetExpanded(true)
		}
	})
}

// previewTree fills the data-driven widgets with representative rows, the way
// the designer canvas and pagecheck do.
func previewTree(root core.Widget) {
	defer func() { _ = recover() }()
	core.PreviewTree(root)
}

// checkEveryState runs the page rules on the tree make returns, once per tab
// of every TabView (the others at their first tab) with every Accordion open.
// The stock harness only looked at the first tab.
func checkEveryState(t *testing.T, label string, make func() core.Widget, w, h int) {
	t.Helper()
	probe := make()
	var shape []int
	for _, tv := range tabViews(probe) {
		shape = append(shape, tv.RailLen())
	}
	core.FireUnmount(probe)
	type state struct{ view, tab int }
	states := []state{{-1, 0}}
	for v, n := range shape {
		for i := 0; i < n; i++ {
			states = append(states, state{v, i})
		}
	}
	for _, st := range states {
		root := make()
		if st.view >= 0 {
			tabViews(root)[st.view].Select(st.tab)
		}
		expandAccordions(root)
		layoutAt(root, w, h)
		for _, f := range pageChecks(root, label) {
			t.Errorf("%s view %d tab %d: [%s] %s", label, st.view, st.tab, f.Rule, f.Message)
		}
		core.FireUnmount(root)
	}
}

// parsedPage materializes a glimmer file through the designer's reader and
// previews it, so a statement the reader does not model is missing from the
// page checked here.
func parsedPage(file string) core.Widget {
	reg := appcatalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient(file, reg)
	if err != nil {
		panic(fmt.Sprintf("the designer's reader refuses %s: %v", file, err))
	}
	root := cards.Materialize(reg, doc)
	previewTree(root)
	return root
}

// TestScreenPageCheck runs the page-level conformance rules (clipping,
// ragged-width, widget-overlap, off-grid-spacing, text-truncation,
// text-contrast, unbound-view, empty-container, touching-buttons and the button
// rules) over the page the designer's reader builds from each glimmer file, at
// the desktop size, for every tab and with every accordion open. Every finding
// fails the test.
func TestScreenPageCheck(t *testing.T) {
	for _, sc := range screens {
		file := sc.glimmerFile
		checkEveryState(t, file, func() core.Widget { return parsedPage(file) }, pageW, pageH)
		findings, err := pagecheck.CheckGlimmerFile(file, pageW, pageH)
		if err != nil {
			t.Fatalf("the designer's reader refuses %s: %v", file, err)
		}
		for _, f := range findings {
			t.Errorf("%s: [%s] %s", sc.name, f.Rule, f.Message)
		}
	}
}

// TestCompiledPageCheck runs the same rules over each compiled page, with its
// real in-memory rows rather than the designer's placeholder rows.
func TestCompiledPageCheck(t *testing.T) {
	for _, sc := range screens {
		checkEveryState(t, sc.name, sc.build, pageW, pageH)
	}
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

// served counts the rows a bound Tree currently serves.
func served(t *testing.T, root core.Widget, id string) int {
	t.Helper()
	tr, ok := core.FindByID(root, id).(*inputs.Tree)
	if !ok || tr.Source() == nil {
		t.Fatalf("%s: no bound tree", id)
	}
	n := 0
	tr.Source().Page("", 0, 0, func(p inputs.Page, err error) { n = len(p.Items) })
	return n
}

// TestStatusCardsMatchTheData keeps the counts declared in payments.glimmer.go
// (what the designer shows) equal to the counts of the sample payments.
func TestStatusCardsMatchTheData(t *testing.T) {
	p := NewPayments()
	t.Cleanup(func() { core.FireUnmount(p) })
	reg := appcatalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient("payments.glimmer.go", reg)
	if err != nil {
		t.Fatal(err)
	}
	declared := cards.Materialize(reg, doc)
	for i := range statusTabs {
		id := fmt.Sprintf("payments-tab-%d-count", i)
		want := core.FindByID(p, id).(*inputs.Label).Text
		if got := core.FindByID(declared, id).(*inputs.Label).Text; got != want {
			t.Errorf("%s: Build declares %q, the data has %q", id, got, want)
		}
	}
}

// TestPaymentsBehaviours drives the Payments page's live controls.
func TestPaymentsBehaviours(t *testing.T) {
	p := NewPayments()
	t.Cleanup(func() { core.FireUnmount(p) })
	all := served(t, p, "payments-table")
	if all != 1204 {
		t.Fatalf("payments = %d, want 1204", all)
	}
	// A status card shows only that status.
	p.selectStatus(4)
	failed := served(t, p, "payments-table")
	if failed != p.count(4) || failed >= all {
		t.Errorf("Failed card serves %d rows, want %d", failed, p.count(4))
	}
	// Create payment adds a row to All.
	p.selectStatus(0)
	p.createPayment()
	if got := served(t, p, "payments-table"); got != all+1 {
		t.Errorf("rows after create = %d, want %d", got, all+1)
	}
	if got := core.FindByID(p, "payments-tab-0-count").(*inputs.Label).Text; got != "1,205" {
		t.Errorf("All count = %q, want 1,205", got)
	}
}

// TestPaydashBehaviours drives the dashboard's live controls.
func TestPaydashBehaviours(t *testing.T) {
	p := NewPaydash()
	t.Cleanup(func() { core.FireUnmount(p) })
	series := func() int {
		n := 0
		p.GrossFrames().QueryFrames(data.SeriesQuery{}, func(f []data.Frame, _ error) { n = len(f) })
		return n
	}
	if series() != 2 {
		t.Fatalf("gross series = %d, want 2 with a comparison", series())
	}
	p.setComparison(inputs.ComboChangeEvent{Value: "No comparison"})
	if series() != 1 {
		t.Errorf("gross series = %d, want 1 without a comparison", series())
	}
	p.toggleTestMode(0)
	if core.FindByID(p, "paydash-banner").Base().IsVisible() {
		t.Errorf("test mode off left the banner showing")
	}
	p.toggleRange()
	if !core.FindByID(p, "paydash-range-row").Base().IsVisible() {
		t.Errorf("the range button did not show the date range row")
	}
}
