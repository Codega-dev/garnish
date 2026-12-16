package tasklist

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	screenName  = "tasklist"            // PNG / layout file prefix
	glimmerFile = "tasklist.glimmer.go" // the designer-owned file
	pageW       = 1440                  // desktop render size
	pageH       = 900
)

func newScreen() core.Widget { return NewTasklist() }

// TestScreenRenders builds the COMPILED page (Build + bindData, so the PNG
// shows the real in-memory rows), lays it out at pageW×pageH and draws it on
// the CPU rasteriser in the light and the dark theme. It always checks that
// the bound table received its rows; it writes PNGs and a layout map only when
// REFSCREEN_OUT names a directory:
//
//	REFSCREEN_OUT=/c/tmp/out go test ./cards/refscreens/tasklist -run TestScreenRenders -v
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

// TestScreenPageCheck runs the page-level conformance checks (the same ones
// pagecheck runs over garnish's own pages: clipping, ragged-width,
// widget-overlap, off-grid-spacing, text-truncation, text-contrast,
// unbound-view, empty-container, touching-buttons, the button rules) on the
// PARSED glimmer file at the desktop size. Every finding fails the test: a
// reference screen ships clean, or records the finding as a gap.
func TestScreenPageCheck(t *testing.T) {
	findings, err := pagecheck.CheckGlimmerFile(glimmerFile, pageW, pageH)
	if err != nil {
		t.Fatalf("the designer's reader refuses %s: %v", glimmerFile, err)
	}
	for _, f := range findings {
		sev := "advisory"
		if f.Severity == conformance.Blocking {
			sev = "blocking"
		}
		t.Errorf("[%s %s] %s", sev, f.Rule, f.Message)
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

// TestScreenStates renders the page in the states the first paint does not
// show: rows selected in two groups (bulk bar up), the groups scrolled to the
// review and done sections, and the first group collapsed. Written only when
// REFSCREEN_OUT is set.
func TestScreenStates(t *testing.T) {
	out := os.Getenv("REFSCREEN_OUT")
	if out == "" {
		t.Skip("REFSCREEN_OUT not set")
	}
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())
	root := NewTasklist()
	t.Cleanup(func() { core.FireUnmount(root) })
	draw := func(name string) {
		root.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
		root.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
		surf := canvas.NewCPUSurface(pageW, pageH)
		surf.FillRect(image.Rect(0, 0, pageW, pageH), theme.Active().Tokens.Surface)
		root.Draw(surf)
		f, err := os.Create(filepath.Join(out, screenName+"-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, surf.Image()); err != nil {
			t.Fatal(err)
		}
	}
	root.Measure(render.Constraints{MaxW: pageW, MaxH: pageH})
	root.Layout(render.Rect{X: 0, Y: 0, W: pageW, H: pageH})
	for _, id := range []string{"tasklist-todo-tree", "tasklist-review-tree"} {
		tr := core.FindByID(root, id).(*inputs.Tree)
		for i, n := range tr.VisibleNodes() {
			if i < 2 {
				tr.SetSelected(n, true)
			}
		}
	}
	root.refreshBulk()
	draw("selected")
	if sc, ok := core.FindByID(root, "tasklist-groups").(*inputs.Container); ok {
		sc.ScrollTo(0, 560)
	}
	draw("scrolled")
	core.FindByID(root, "tasklist-todo-toggle").(*inputs.Button).TriggerClick()
	if sc, ok := core.FindByID(root, "tasklist-groups").(*inputs.Container); ok {
		sc.ScrollTo(0, 0)
	}
	draw("collapsed")

	// Narrow: the same page at 800 wide (no responsive swap exists to test).
	root.Measure(render.Constraints{MaxW: 800, MaxH: pageH})
	root.Layout(render.Rect{X: 0, Y: 0, W: 800, H: pageH})
	surf := canvas.NewCPUSurface(800, pageH)
	surf.FillRect(image.Rect(0, 0, 800, pageH), theme.Active().Tokens.Surface)
	root.Draw(surf)
	f, err := os.Create(filepath.Join(out, screenName+"-narrow.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, surf.Image()); err != nil {
		t.Fatal(err)
	}
}
