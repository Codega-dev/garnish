package pages

import (
	"image"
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

// TestLive_ShellUmlTabDrawsTheDiagram stops pumping the moment the graph has
// nodes, which is the FIRST import landing. The app doesn't stop there: it
// keeps running frames, the OnAppear refetch lands too, and the user switches
// tabs. This drives that longer session and asserts the thing the report was
// actually about — cards visible in the viewport — rather than nodes existing.
//
// Off by default; enable with GARNISH_LIVE_SCHEMA=1.
func TestLive_UmlDiagramStaysVisible(t *testing.T) {
	if os.Getenv("GARNISH_LIVE_SCHEMA") == "" {
		t.Skip("set GARNISH_LIVE_SCHEMA=1 to run against the configured omni server")
	}
	theme.SetTheme(themes.Light())

	shell := newTestShell(t)
	viewport := render.Rect{X: 0, Y: 0, W: 1838, H: 1001} // the reporter's window
	shell.Measure(render.Constraints{MaxW: viewport.W, MaxH: viewport.H})
	shell.Layout(viewport)

	u, _ := core.FindByID(shell, "uml").(*Uml)
	tabs, _ := core.FindByID(shell, "main-rail").(*inputs.TabView)
	if u == nil || tabs == nil {
		t.Fatal("shell is missing the uml page or its nav rail")
	}
	umlIdx := -1
	for i := 0; i < tabs.RailLen(); i++ {
		if tabs.Stack().PageAt(i) == core.Widget(u) {
			umlIdx = i
			break
		}
	}
	if umlIdx < 0 {
		t.Fatal("no uml rail entry")
	}
	d, _ := core.FindByID(u, "uml-canvas").(*uml.Diagram)
	if d == nil {
		t.Fatal("no uml-canvas diagram")
	}
	g := d.Graph()

	frame := func() {
		shell.Update()
		u.Update()
		shell.Layout(viewport) // the app re-lays out every frame (cmd/garnish LayoutF)
	}
	// Run frames for d, the way the app does while the user looks at it.
	settle := func(d time.Duration) {
		deadline := time.Now().Add(d)
		for time.Now().Before(deadline) {
			frame()
			time.Sleep(10 * time.Millisecond)
		}
	}

	tabs.Select(umlIdx)
	settle(6 * time.Second) // long enough for BOTH the ctor fetch and the OnAppear refetch

	report := func(stage string) {
		visible, total := visibleNodeCount(d)
		t.Logf("%s: tables=%d nodes=%d visible=%d zoom=%.3f pan=(%.1f,%.1f) bounds=%+v status=%q",
			stage, len(u.doc.Tables), total, visible, g.Zoom, g.PanX, g.PanY, g.Bounds(), umlStatus(u))
		if total == 0 {
			t.Errorf("%s: the diagram holds no nodes", stage)
			return
		}
		if visible == 0 {
			t.Errorf("%s: all %d node(s) are outside the visible canvas — an empty grid under %q",
				stage, total, umlStatus(u))
			shot(t, shell, viewport, stage) // so the failure can be looked at
		}
	}
	report("after first view")

	// Away and back, as a user browsing the app does.
	tabs.Select((umlIdx + 1) % tabs.RailLen())
	settle(500 * time.Millisecond)
	tabs.Select(umlIdx)
	settle(6 * time.Second)
	report("after revisiting")
}

func shot(t *testing.T, root core.Widget, viewport render.Rect, stage string) {
	t.Helper()
	surf := canvas.NewCPUSurface(viewport.W, viewport.H)
	surf.FillRect(image.Rect(0, 0, viewport.W, viewport.H), theme.Active().Tokens.Surface)
	root.Draw(surf)
	out := filepath.Join(os.TempDir(), "uml-"+stage+".png")
	f, err := os.Create(out)
	if err != nil {
		return
	}
	defer f.Close()
	_ = png.Encode(f, surf.Image())
	t.Logf("wrote %s", out)
}
