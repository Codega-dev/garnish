package adminsettings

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
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
	"github.com/ricochet2200/glimmer/popup"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// Reference-screen harness for the two admin screens. Everything below the
// constants is generic; the per-state hooks at the bottom drive the pages
// into the states the brief asks for (selection, empty, dialogs, toast).
const (
	pageW = 1440
	pageH = 900
)

type screen struct {
	name  string // PNG / layout prefix
	file  string // designer-owned file
	build func() core.Widget
}

var screens = []screen{
	{"members", "members.glimmer.go", func() core.Widget { return NewMembers() }},
	{"settings", "org_settings.glimmer.go", func() core.Widget { return NewOrgSettings() }},
}

// state is one extra render of a screen: the hook drives the page, then the
// page (and any open dialog) is drawn.
type state struct {
	screen string
	name   string
	w, h   int
	hook   func(t *testing.T, root core.Widget)
	modal  func(root core.Widget) // opens a dialog after layout, so the page layout cannot resize it
}

var states = []state{
	{"members", "selected", pageW, pageH, func(t *testing.T, root core.Widget) {
		m := root.(*Members)
		tr := m.tree()
		for i, n := range tr.VisibleNodes() {
			if i < 3 {
				tr.SetSelected(n, true)
			}
		}
		m.onSelectionCount(tr.SelectionCount())
		m.toast("Role updated for Dev Patel")
	}, nil},
	{"members", "empty", pageW, pageH, func(t *testing.T, root core.Widget) {
		m := root.(*Members)
		m.onSearch("zzz")
	}, nil},
	{"members", "invite", pageW, pageH, func(t *testing.T, root core.Widget) {
		m := root.(*Members)
		if ci, ok := core.FindByID(m, "members-invite-emails").(*inputs.ChipInput); ok {
			ci.SetValues([]string{"ana.reyes@northwind.test", "kofi.mensah@northwind.test", "not-an-email"})
		}
	}, func(root core.Widget) { root.(*Members).openInvite() }},
	{"members", "narrow", 800, pageH, nil, nil},
	{"settings", "delete", pageW, pageH, func(t *testing.T, root core.Widget) {
		root.(*OrgSettings).typeDeleteName("Northwind")
	}, func(root core.Widget) { root.(*OrgSettings).openDelete() }},
	{"settings", "dirty", pageW, pageH, func(t *testing.T, root core.Widget) {
		s := root.(*OrgSettings)
		s.markDirty()
	}, nil},
	{"settings", "narrow", 800, pageH, nil, nil},
	{"settings", "full", pageW, 2000, nil, nil},
	{"members", "tall", pageW, 1500, nil, nil},
}

func outDir(t *testing.T) string {
	out := os.Getenv("REFSCREEN_OUT")
	if out != "" {
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// withDispatcher installs a dispatcher with popup and overlay layers so
// dialogs and dropdowns paint into the headless surface.
func withDispatcher(t *testing.T) {
	prev := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	t.Cleanup(func() { dispatch.SetActiveDispatcher(prev) })
	d := dispatch.ActiveDispatcher()
	d.AttachPopupLayer(popup.NewLayer())
	d.AttachOverlayLayer(overlay.NewLayer())
}

func draw(root core.Widget, w, h int, modal func(core.Widget)) *canvas.CPUSurface {
	root.Measure(render.Constraints{MaxW: w, MaxH: h})
	root.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	if modal != nil {
		modal(root)
	}
	surf := canvas.NewCPUSurface(w, h)
	surf.FillRect(image.Rect(0, 0, w, h), theme.Active().Tokens.Surface)
	root.Draw(surf)
	if d := dispatch.ActiveDispatcher(); d != nil {
		d.DrawOverlays(surf)
	}
	return surf
}

func savePNG(t *testing.T, path string, surf *canvas.CPUSurface) {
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

// TestScreenRenders builds each COMPILED page (Build + bindData), lays it out
// at 1440x900 and draws it on the CPU rasteriser in light and dark. PNGs and a
// layout map are written only when REFSCREEN_OUT names a directory.
func TestScreenRenders(t *testing.T) {
	out := outDir(t)
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	for _, sc := range screens {
		for _, mode := range []struct {
			name string
			th   *theme.Theme
		}{{"light", themes.Light()}, {"dark", themes.Dark()}} {
			t.Run(sc.name+"/"+mode.name, func(t *testing.T) {
				theme.SetTheme(mode.th)
				withDispatcher(t)
				root := sc.build()
				t.Cleanup(func() { core.FireUnmount(root) })
				surf := draw(root, pageW, pageH, nil)
				assertBoundRows(t, root)
				if out == "" {
					return
				}
				savePNG(t, filepath.Join(out, fmt.Sprintf("%s-%s.png", sc.name, mode.name)), surf)
				if mode.name == "light" {
					if err := writeLayoutMap(filepath.Join(out, sc.name+"-layout.json"), root); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

// TestScreenStates renders the extra states (selection, empty, dialogs,
// toast, narrow) in light, and the dialogs in dark.
func TestScreenStates(t *testing.T) {
	out := outDir(t)
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	for _, st := range states {
		for _, mode := range []struct {
			name string
			th   *theme.Theme
		}{{"light", themes.Light()}, {"dark", themes.Dark()}} {
			if mode.name == "dark" && st.name != "invite" && st.name != "delete" && st.name != "empty" {
				continue
			}
			t.Run(st.screen+"/"+st.name+"/"+mode.name, func(t *testing.T) {
				theme.SetTheme(mode.th)
				withDispatcher(t)
				var sc screen
				for _, s := range screens {
					if s.name == st.screen {
						sc = s
					}
				}
				root := sc.build()
				t.Cleanup(func() {
					for _, w := range overlay.Widgets() {
						if d, ok := w.(*dialogs.Dialog); ok {
							d.Close()
						}
					}
					core.FireUnmount(root)
				})
				// Lay out once so the hook can find bounds, then drive and redraw.
				draw(root, st.w, st.h, nil)
				if st.hook != nil {
					st.hook(t, root)
				}
				surf := draw(root, st.w, st.h, st.modal)
				if out == "" {
					return
				}
				savePNG(t, filepath.Join(out, fmt.Sprintf("%s-%s-%s.png", st.screen, st.name, mode.name)), surf)
			})
		}
	}
}

// assertBoundRows fails when a Tree in the page has a source but no rows.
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

// TestScreenPageCheck runs the page-level conformance checks on the PARSED
// glimmer files at the desktop size: once as the designer's canvas draws each
// page and once per tab / open section (these pages have none, so that is the
// same page again). Every finding fails the test.
func TestScreenPageCheck(t *testing.T) {
	for _, sc := range screens {
		t.Run(sc.name, func(t *testing.T) {
			findings, err := pagecheck.CheckGlimmerFile(sc.file, pageW, pageH)
			if err != nil {
				t.Fatalf("the designer's reader refuses %s: %v", sc.file, err)
			}
			for _, f := range findings {
				t.Errorf("[%s] %s", f.Rule, f.Message)
			}
			sweepPage(t, sc.file, pageW, pageH, func() core.Widget { return designerPage(t, sc.file) })
		})
	}
}

// TestCompiledPageCheck runs the same rules on the COMPILED pages, which hold
// the real rows instead of the designer's placeholder rows.
func TestCompiledPageCheck(t *testing.T) {
	for _, sc := range screens {
		t.Run(sc.name, func(t *testing.T) {
			withDispatcher(t)
			sweepPage(t, sc.file, pageW, pageH, sc.build)
		})
	}
}

type layoutRect struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Depth int    `json:"depth"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
}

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
