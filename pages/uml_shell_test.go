package pages

import (
	"example.com/garnish/internal/testwait"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
	"github.com/ricochet2200/glimmer/uml"
)

// TestLive_ShellUmlTabDrawsTheDiagram drives the whole shell the way the app
// does — build MainPage, lay it out, select the UML rail tab, run Update frames
// — and renders the result.
//
// The unit tests prove the schema reaches the document. Only this proves it
// reaches the screen: every earlier "no tables" report had a correct document
// behind it, so asserting on the model would have passed while the user looked
// at an empty canvas. It also guards the project directory, because arranging
// the diagram used to run a project save per table and write generated pages
// into pages/ — including clobbering a tracked source file.
//
// Off by default; enable with GARNISH_LIVE_SCHEMA=1.
func TestLive_ShellUmlTabDrawsTheDiagram(t *testing.T) {
	if os.Getenv("GARNISH_LIVE_SCHEMA") == "" {
		t.Skip("set GARNISH_LIVE_SCHEMA=1 to run against the configured omni server")
	}
	theme.SetTheme(themes.Light())

	before := projectDirSnapshot(t)

	shell := newTestShell(t)
	viewport := render.Rect{X: 0, Y: 0, W: 1600, H: 900}
	shell.Measure(render.Constraints{MaxW: viewport.W, MaxH: viewport.H})
	shell.Layout(viewport)

	u, _ := core.FindByID(shell, "uml").(*Uml)
	tabs, _ := core.FindByID(shell, "main-shell").(*inputs.AppShell)
	if u == nil || tabs == nil {
		t.Fatal("shell is missing the uml page or its nav rail")
	}
	for i := 0; i < tabs.PageCount(); i++ {
		if tabs.PageAt(i) == core.Widget(u) {
			tabs.Select(i)
			break
		}
	}
	d, _ := core.FindByID(u, "uml-canvas").(*uml.Diagram)
	if d == nil {
		t.Fatal("no uml-canvas diagram")
	}
	g := d.Graph()

	testwait.UntilDo(t, 30*time.Second, "the graph to be seeded", func() {
		shell.Update()
		u.Update()
		// The app re-lays out every frame (cmd/garnish LayoutF).
		shell.Layout(viewport)
	}, func() bool { return len(g.Nodes()) > 0 })
	for i := 0; i < 5; i++ {
		shell.Update()
		u.Update()
		shell.Layout(viewport)
	}

	t.Logf("doc.Tables=%d graph.Nodes=%d status=%q", len(u.doc.Tables), len(g.Nodes()), umlStatus(u))
	if len(g.Nodes()) != len(u.doc.Tables) {
		t.Errorf("graph holds %d nodes for %d tables — the document is populated but the diagram is not",
			len(g.Nodes()), len(u.doc.Tables))
	}
	if len(g.Nodes()) == 0 {
		t.Fatal("nothing was seeded into the diagram")
	}

	surf := canvas.NewCPUSurface(viewport.W, viewport.H)
	surf.FillRect(image.Rect(0, 0, viewport.W, viewport.H), theme.Active().Tokens.Surface)
	shell.Draw(surf)
	img := surf.Image()

	out := filepath.Join(os.TempDir(), "uml-shell.png")
	if f, err := os.Create(out); err == nil {
		_ = png.Encode(f, img)
		_ = f.Close()
	}

	// A blank canvas is a uniform field. Cards, text and FK arrows are not.
	seen := map[color.RGBA]int{}
	for y := 0; y < viewport.H; y += 3 {
		for x := 0; x < viewport.W; x += 3 {
			seen[img.RGBAAt(x, y)]++
		}
	}
	t.Logf("wrote %s — %d distinct colours", out, len(seen))
	if len(seen) < 32 {
		t.Errorf("only %d distinct colours: the diagram did not paint", len(seen))
	}

	if added := newFilesSince(t, before); len(added) > 0 {
		t.Errorf("opening the UML tab wrote into the project tree: %v", added)
	}
}

// projectDirSnapshot records pages/*.go so the test can tell whether merely
// opening the UML tab wrote generated sources into the repo.
func projectDirSnapshot(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	entries, err := os.ReadDir(".")
	if err != nil {
		return out
	}
	for _, e := range entries {
		out[e.Name()] = true
	}
	return out
}

func newFilesSince(t *testing.T, before map[string]bool) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		return nil
	}
	var added []string
	for _, e := range entries {
		if !before[e.Name()] {
			added = append(added, e.Name())
		}
	}
	return added
}
