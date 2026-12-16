package hrprofile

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
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// Reference-screen harness. Copy this file next to your own screen and change
// the four names below; everything else is generic.
const (
	screenName  = "hrprofile"            // PNG / layout file prefix
	glimmerFile = "hrprofile.glimmer.go" // the designer-owned file
	pageW       = 1440                   // desktop render size
	pageH       = 900
)

func newScreen() core.Widget { return NewHrprofile() }

// TestScreenRenders builds the COMPILED page (Build + bindData, so the PNG
// shows the real in-memory rows), lays it out at pageW×pageH and draws it on
// the CPU rasteriser in the light and the dark theme. It always checks that
// the bound table received its rows; it writes PNGs and a layout map only when
// REFSCREEN_OUT names a directory:
//
//	REFSCREEN_OUT=/c/tmp/out go test ./cards/refscreens/orders -run TestScreenRenders -v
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
		guardPreview(root)
		layoutAt(root, w, h)
		for _, f := range pageChecks(root, label) {
			t.Errorf("%s view %d tab %d: [%s] %s", label, st.view, st.tab, f.Rule, f.Message)
		}
		core.FireUnmount(root)
	}
}

// guardPreview fills the data-driven widgets with representative rows, the way
// the designer canvas and pagecheck do.
func guardPreview(root core.Widget) {
	defer func() { _ = recover() }()
	core.PreviewTree(root)
}

// parsedPage materializes the glimmer file through the designer's reader, so a
// statement the reader does not model is missing from the page checked here.
func parsedPage() core.Widget {
	reg := appcatalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient(glimmerFile, reg)
	if err != nil {
		panic(fmt.Sprintf("the designer's reader refuses %s: %v", glimmerFile, err))
	}
	return cards.Materialize(reg, doc)
}

// TestScreenPageCheck runs the page-level conformance rules (clipping,
// ragged-width, widget-overlap, off-grid-spacing, text-truncation,
// text-contrast, unbound-view, empty-container, touching-buttons and the button
// rules) over the page the designer's reader builds from the glimmer file, at
// the desktop size, for every tab and with every accordion open. Every finding
// fails the test.
func TestScreenPageCheck(t *testing.T) {
	checkEveryState(t, glimmerFile, parsedPage, pageW, pageH)
	findings, err := pagecheck.CheckGlimmerFile(glimmerFile, pageW, pageH)
	if err != nil {
		t.Fatalf("the designer's reader refuses %s: %v", glimmerFile, err)
	}
	for _, f := range findings {
		t.Errorf("[%s] %s", f.Rule, f.Message)
	}
}

// TestCompiledPageCheck runs the same rules over the compiled page, with its
// real in-memory rows rather than the designer's placeholder rows.
func TestCompiledPageCheck(t *testing.T) {
	checkEveryState(t, screenName, newScreen, pageW, pageH)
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

// TestScreenTabs renders the Job and Time Off tabs (the default render shows
// Personal), light and dark, plus a narrow Job render, when REFSCREEN_OUT is set.
func TestScreenTabs(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out == "" {
		t.Skip("REFSCREEN_OUT not set")
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	cases := []struct {
		name string
		th   *theme.Theme
		tab  int
		w, h int
	}{
		{"job-light", themes.Light(), 1, pageW, pageH},
		{"job-dark", themes.Dark(), 1, pageW, pageH},
		{"timeoff-light", themes.Light(), 2, pageW, pageH},
		{"timeoff-dark", themes.Dark(), 2, pageW, pageH},
		{"job-narrow", themes.Light(), 1, 800, pageH},
	}
	for _, c := range cases {
		theme.SetTheme(c.th)
		root := NewHrprofile()
		tv := core.FindByID(root, "hrp-tabs").(*inputs.TabView)
		tv.Select(c.tab)
		root.Measure(render.Constraints{MaxW: c.w, MaxH: c.h})
		root.Layout(render.Rect{X: 0, Y: 0, W: c.w, H: c.h})
		surf := canvas.NewCPUSurface(c.w, c.h)
		surf.FillRect(image.Rect(0, 0, c.w, c.h), theme.Active().Tokens.Surface)
		root.Draw(surf)
		f, err := os.Create(filepath.Join(out, screenName+"-"+c.name+".png"))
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

// rowCount counts the rows a Tree currently serves from its source.
func rowCount(t *testing.T, root core.Widget, id string) int {
	t.Helper()
	tr, ok := core.FindByID(root, id).(*inputs.Tree)
	if !ok || tr.Source() == nil {
		t.Fatalf("%s: no bound tree", id)
	}
	n := 0
	tr.Source().Page("", 0, 0, func(p inputs.Page, err error) { n = len(p.Items) })
	return n
}

// TestBehaviours drives the page's live controls: no control may be a no-op.
func TestBehaviours(t *testing.T) {
	h := NewHrprofile()
	t.Cleanup(func() { core.FireUnmount(h) })

	// The search box filters the direct reports.
	if got := rowCount(t, h, "hrp-reports"); got != 4 {
		t.Fatalf("reports = %d, want 4", got)
	}
	core.FindByID(h, "hrp-search").(*inputs.TextInput).SetText("aiko")
	if got := rowCount(t, h, "hrp-reports"); got != 1 {
		t.Errorf("reports after search = %d, want 1", got)
	}

	// Deleting a history row drops it from the backing rows.
	emp := core.FindByID(h, "hrp-employment-table").(*inputs.Tree)
	before := rowCount(t, h, "hrp-employment-table")
	emp.DeleteNode(emp.VisibleNodes()[0])
	if got := rowCount(t, h, "hrp-employment-table"); got != before-1 {
		t.Errorf("employment rows after delete = %d, want %d", got, before-1)
	}

	// A "Request a Change" menu item opens the Job tab and starts an entry.
	btn := core.FindByID(h, "hrp-request").(*inputs.Button)
	jobBefore := rowCount(t, h, "hrp-job-table")
	btn.Menu[0].OnClick()
	if got := core.FindByID(h, "hrp-tabs").(*inputs.TabView).Active(); got != 1 {
		t.Errorf("active tab = %d, want the Job tab", got)
	}
	if got := rowCount(t, h, "hrp-job-table"); got != jobBefore+1 {
		t.Errorf("job rows after request = %d, want %d", got, jobBefore+1)
	}
}
