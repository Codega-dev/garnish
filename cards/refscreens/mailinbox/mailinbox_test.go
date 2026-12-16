package mailinbox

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
	screenName  = "mailinbox"            // PNG / layout file prefix
	glimmerFile = "mailinbox.glimmer.go" // the designer-owned file
	pageW       = 1440                   // desktop render size
	pageH       = 900
)

func newScreen() core.Widget { return NewMailinbox() }

// TestScreenRenders builds the COMPILED page (Build + bindData, so the PNG
// shows the real in-memory rows), lays it out at pageW×pageH and draws it on
// the CPU rasteriser in the light and the dark theme. It always checks that
// the bound table received its rows; it writes PNGs and a layout map only when
// REFSCREEN_OUT names a directory:
//
//	REFSCREEN_OUT=/c/tmp/out go test ./cards/refscreens/mailinbox -run TestScreenRenders -v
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

// parsedPage materializes the glimmer file through the designer's reader and
// previews it, so a statement the reader does not model is missing from the
// page checked here.
func parsedPage() core.Widget {
	reg := appcatalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.ParseLenient(glimmerFile, reg)
	if err != nil {
		panic(fmt.Sprintf("the designer's reader refuses %s: %v", glimmerFile, err))
	}
	root := cards.Materialize(reg, doc)
	previewTree(root)
	return root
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

// renderPNG lays page out at w×h in the given theme and writes it to path.
func renderPNG(t *testing.T, root core.Widget, th *theme.Theme, w, h int, path string) {
	t.Helper()
	theme.SetTheme(th)
	root.Measure(render.Constraints{MaxW: w, MaxH: h})
	root.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	surf := canvas.NewCPUSurface(w, h)
	surf.FillRect(image.Rect(0, 0, w, h), theme.Active().Tokens.Surface)
	root.Draw(surf)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatal(err)
	}
}

// TestScreenNarrowAndStates renders the page at 800 wide and with a message
// opened, three rows selected and the compose window closed — the wires the
// page declares (row click, selection count, compose close).
func TestScreenNarrowAndStates(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())

	m := NewMailinbox()
	t.Cleanup(func() { core.FireUnmount(m) })
	if out != "" {
		renderPNG(t, m, themes.Light(), 800, pageH, filepath.Join(out, screenName+"-narrow.png"))
	}

	theme.SetTheme(themes.Light())
	m = NewMailinbox()
	m.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
	m.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
	lena := sampleMessages[6]
	node := &inputs.TreeNode{Record: map[string]any{"from": lena.From, "subject": lena.Subject, "addr": lena.Addr, "when": lena.When, "body": lena.Body, "label": lena.Label, "file": lena.Attach}}
	m.selectMessage(inputs.RowActivated{Node: node})
	if l, _ := core.FindByID(m, "mailinbox-read-from").(*inputs.Label); l == nil || l.Text != "Lena Fischer" {
		t.Errorf("row click did not open the message in the reading pane")
	}
	m.showBulk(3)
	m.closeCompose()
	if c, _ := core.FindByID(m, "mailinbox-compose").(*inputs.Card); c.IsVisible() {
		t.Errorf("compose close did not hide the window")
	}
	if out != "" {
		renderPNG(t, m, themes.Light(), pageW, pageH, filepath.Join(out, screenName+"-states.png"))
	}
}

// rows counts the rows the message list currently serves.
func rows(t *testing.T, m *Mailinbox, id string) int {
	t.Helper()
	tr, ok := core.FindByID(m, id).(*inputs.Tree)
	if !ok || tr.Source() == nil {
		t.Fatalf("%s: no bound tree", id)
	}
	n := 0
	tr.Source().Page("", 0, 0, func(p inputs.Page, err error) { n = len(p.Items) })
	return n
}

// TestBehaviours drives every live control of the page: none may be a no-op.
func TestBehaviours(t *testing.T) {
	m := NewMailinbox()
	t.Cleanup(func() { core.FireUnmount(m) })
	text := func(id string) *inputs.TextInput { return core.FindByID(m, id).(*inputs.TextInput) }
	list := core.FindByID(m, "mailinbox-messages").(*inputs.Tree)
	inbox := rows(t, m, "mailinbox-messages")
	if inbox != 36 {
		t.Fatalf("inbox rows = %d, want 36", inbox)
	}

	// Search narrows the list.
	text("mailinbox-search").SetText("budget")
	if got := rows(t, m, "mailinbox-messages"); got != 1 {
		t.Errorf("rows after search = %d, want 1", got)
	}
	text("mailinbox-search").SetText("")

	// Select all ticks every row and shows the bulk bar; archiving files them.
	m.selectAll([]int{0}) // the select-all checkbox's Changed handler
	if got := list.SelectionCount(); got != inbox {
		t.Errorf("select all ticked %d rows, want %d", got, inbox)
	}
	m.showBulk(list.SelectionCount())
	if !core.FindByID(m, "mailinbox-bulk").Base().IsVisible() {
		t.Errorf("bulk bar hidden with rows selected")
	}

	// Archive the first two rows, then see them in the Archive folder.
	m.messages[0].Folder, m.messages[1].Folder = "", ""
	list.SetSelected(list.VisibleNodes()[0], true)
	for _, n := range list.SelectedNodes()[1:] {
		list.SetSelected(n, false)
	}
	m.moveSelected("archive")
	if got := rows(t, m, "mailinbox-messages"); got != inbox-1 {
		t.Errorf("rows after archive = %d, want %d", got, inbox-1)
	}
	m.openFolder(inputs.RowActivated{Node: &inputs.TreeNode{Record: map[string]any{"key": "archive"}}})
	if got := rows(t, m, "mailinbox-messages"); got != 1 {
		t.Errorf("archive rows = %d, want 1", got)
	}

	// A label shows its messages.
	m.openLabel(inputs.RowActivated{Node: &inputs.TreeNode{Record: map[string]any{"name": "Design"}}})
	if got := rows(t, m, "mailinbox-messages"); got != 3 {
		t.Errorf("Design rows = %d, want 3", got)
	}

	// Reply opens compose addressed to the open message; send files it in Sent.
	m.openFolder(inputs.RowActivated{Node: &inputs.TreeNode{Record: map[string]any{"key": "inbox"}}})
	m.closeCompose()
	m.reply("Re: ")
	if got := text("mailinbox-compose-to").Text(); got == "" {
		t.Errorf("reply left the recipient empty")
	}
	if !core.FindByID(m, "mailinbox-compose").Base().IsVisible() {
		t.Errorf("reply did not open compose")
	}
	m.sendMessage()
	m.openFolder(inputs.RowActivated{Node: &inputs.TreeNode{Record: map[string]any{"key": "sent"}}})
	if got := rows(t, m, "mailinbox-messages"); got != 1 {
		t.Errorf("sent rows = %d, want 1", got)
	}
	if core.FindByID(m, "mailinbox-compose").Base().IsVisible() {
		t.Errorf("send did not close compose")
	}

	// The messages table is not shared between pages.
	if other := NewMailinbox(); rows(t, other, "mailinbox-messages") != inbox {
		t.Errorf("a second page sees the first page's changes")
	}
}
