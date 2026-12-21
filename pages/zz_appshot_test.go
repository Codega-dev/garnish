package pages

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
	"testing"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/popup"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// A photograph of the RUNNING app, not of a tree a test assembled. Everything
// here is the live path: the real MainPage, a real mainwindow (so the pump is
// UpdateRoot and the paint is DrawSurface — what DrawRoot draws, minus the
// ebiten wrapper), and input through the real dispatcher so a click is
// hit-tested exactly as the window hit-tests it.
//
// That last part is the whole point. A test that calls a widget's OnMouseDown
// directly has already decided which widget was clicked, which is the question
// a pointer bug is usually about; this one only knows a screen coordinate.
//
// Env-gated: it drives live data sources and writes a file, so it is a tool,
// not a suite member.
//
//	APPSHOT_OUT=<abs dir> go test ./pages -run TestZZAppShot -v
type appShot struct {
	t    *testing.T
	mw   *mainwindow.MainWindow
	in   *dispatch.ScriptInput
	surf canvas.Surface
	w, h int
	dir  string
	n    int
}

func newAppShot(t *testing.T, root core.Widget, w, h int) *appShot {
	t.Helper()
	theme.SetTheme(themes.Light())
	mw := newTestWindow(t, root)
	in := dispatch.NewScriptInput()
	prev := dispatch.SetInputSource(in)
	t.Cleanup(func() { dispatch.SetInputSource(prev) })
	mw.MeasureAndLayout(w, h)
	return &appShot{t: t, mw: mw, in: in, surf: canvas.NewCPUSurface(w, h),
		w: w, h: h, dir: os.Getenv("APPSHOT_OUT")}
}

// frame runs one whole app frame in the window's own order: ebiten calls
// LayoutF (which measures and lays out) before every Update, and Draw after it.
// Laying out only once at startup is not the same app — a page that was not the
// active tab when that pass ran never gets a second one.
func (a *appShot) frame() {
	a.mw.MeasureAndLayout(a.w, a.h)
	a.mw.UpdateRoot()
	a.surf.FillRect(image.Rect(0, 0, a.w, a.h), theme.Active().Tokens.Surface)
	a.mw.DrawSurface(a.surf)
	a.in.NextFrame()
}

func (a *appShot) frames(n int) {
	for i := 0; i < n; i++ {
		a.frame()
	}
}

// click presses and releases at a screen point, letting the dispatcher decide
// what was hit.
func (a *appShot) click(x, y int) {
	a.in.X, a.in.Y = x, y
	a.frames(2) // move the cursor there first, as a hand does
	a.in.SetButton(core.MouseButtonLeft, true)
	a.frame()
	a.in.SetButton(core.MouseButtonLeft, false)
	a.frames(2)
}

func (a *appShot) shot(name string) {
	a.t.Helper()
	if a.dir == "" {
		return
	}
	a.n++
	path := a.dir + "/" + strconv.Itoa(a.n) + "-" + name + ".png"
	f, err := os.Create(path)
	if err != nil {
		a.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, a.surf.(interface{ Image() *image.RGBA }).Image()); err != nil {
		a.t.Fatal(err)
	}
	img := a.surf.(interface{ Image() *image.RGBA }).Image()
	seen := map[color.RGBA]int{}
	for y := 0; y < a.h; y += 3 {
		for x := 0; x < a.w; x += 3 {
			seen[img.RGBAAt(x, y)]++
		}
	}
	fmt.Printf("SHOT %s (%d distinct colours)\n", path, len(seen))
}

// clickFirstRow finds a body row the way a person does — by aiming down the
// left column and clicking until a row takes the selection — and returns the
// point that worked. It deliberately knows no row geometry: the harness's job
// is to supply a screen coordinate and let the dispatcher decide what it hit.
func (a *appShot) clickFirstRow(tt *inputs.Tree) (int, int, *inputs.TreeNode) {
	a.t.Helper()
	b := tt.Bounds()
	// A quarter across: inside the first column, clear of the top band's
	// left-aligned "Add filter" (whose popup would then cover the rows the sweep
	// still has to reach), and clear of the dropdown cells further right, which
	// own their own clicks and never select a row.
	x := b.X + b.W/4
	for y := b.Y; y < b.Y+b.H; y += 6 {
		a.click(x, y)
		if n := tt.SelectedNode(); n != nil {
			return x, y, n
		}
		// Aiming blind means sometimes hitting chrome. A tree's top band carries
		// "Add filter", and its popup then covers every row below it, so the rest
		// of the sweep lands on the popup and nothing is ever selected. Dismiss
		// whatever opened and carry on, which is what a person does too.
		a.dismissPopups()
	}
	return x, 0, nil
}

// rowsLoaded counts what is actually on screen. Root().Children is the wrong
// question for a source-backed tree — its rows arrive into windowed children,
// so the root can look empty while the body is full.
// dismissPopups closes anything the last click opened, so one stray hit on a
// control cannot wedge the rest of a sweep behind it.
func (a *appShot) dismissPopups() {
	for i := 0; i < 3 && len(popup.Widgets()) > 0; i++ {
		a.in.SetKey(core.KeyEscape, true)
		a.frame()
		a.in.SetKey(core.KeyEscape, false)
		a.frames(2)
	}
}

func rowsLoaded(tt *inputs.Tree) int {
	if tt == nil {
		return 0
	}
	return len(tt.VisibleNodes())
}

// The bugs page's whole loop, photographed: reach the page by clicking its rail
// button, let its sources load from the configured server, click a row, and
// capture the detail panel that click is supposed to fill.
func TestZZAppShot_TicketsRowClick(t *testing.T) {
	if os.Getenv("APPSHOT_OUT") == "" {
		t.Skip("set APPSHOT_OUT to a directory")
	}
	const W, H = 1600, 900
	mp := newTestShell(t)
	a := newAppShot(t, mp, W, H)

	// Reach the Tickets page the way a person does: click its button in the nav
	// rail. Calling Select() would skip whatever the click does on the way —
	// including the appear notification a page's data source waits on.
	rail, _ := core.FindByID(mp, "main-shell").(*inputs.AppShell)
	if rail == nil {
		t.Fatal("no nav rail")
	}
	a.frames(3)
	eb := rail.DestinationBounds(7)
	t.Logf("tickets tab button at %+v", eb)
	a.click(eb.X+eb.W/2, eb.Y+eb.H/2)
	a.frames(5)
	t.Logf("active page = %d", rail.Active())

	ticketsPage, _ := core.FindByID(mp, "tickets").(*Tickets)
	if ticketsPage == nil {
		t.Fatal("no tickets page")
	}
	tree, _ := core.FindByID(ticketsPage, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1")
	}

	// Let the page's own sources load from the live server.
	for i := 0; i < 400; i++ {
		a.frame()
		if rowsLoaded(tree) > 0 {
			break
		}
	}
	t.Logf("rows loaded: %d", rowsLoaded(tree))
	a.shot("before-click")

	x, y, node := a.clickFirstRow(tree)
	if node == nil {
		a.shot("no-row-hit")
		t.Fatalf("%d rows are loaded but no click anywhere down the tree selected one — look at the shot: the rows are not where a pointer can reach them", rowsLoaded(tree))
	}
	t.Logf("clicked (%d,%d) → row %q key=%q", x, y, node.Label, tree.RowKeyOf(node))
	a.frames(200)
	a.shot("after-click")
}
