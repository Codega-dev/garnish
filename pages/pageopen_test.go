package pages

import (
	"example.com/garnish/internal/testwait"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
	"github.com/ricochet2200/glimmer/uml"

	"example.com/garnish/cards"
)

// Opening a page is the most-travelled path in the app and was, until these
// tests, the least covered one. Every page-level test built its subject by hand
// and asserted on the model behind it — which passes while the user looks at an
// empty canvas, and says nothing at all about what merely opening the page did
// to the project on disk.
//
// These tests open each page the way the shell does and assert three things a
// hand-built subject cannot check:
//
//  1. it paints something,
//  2. viewing it changes nothing on disk,
//  3. what the widget shows matches the model behind it.
//
// (2) is the one that matters most: opening the UML tab used to run one full
// project save per table, which wrote generated pages into the source tree.

// smokeDSL is the schema the fake server serves during page-open tests. It
// carries every block kind so a page that mishandles one is caught here rather
// than against a developer's live server.
const smokeDSL = kindsFixture

// openPage builds a fresh shell and opens the page whose widget ID is id,
// driving it through MainWindow exactly as cmd/garnish does. Returns the
// shell's window, the page widget, and the viewport.
func openPage(t *testing.T, id string) (*MainPage, core.Widget, render.Rect) {
	t.Helper()
	shell, page, viewport, _ := openPageWindow(t, id)
	return shell, page, viewport
}

// openPageUntil opens the rail page id like openPage, then keeps running the
// app's frame cycle until cond(page) holds or 10s pass. Use it when the page
// fills in from an async source (a fetch from the fake server): openPage's
// fixed 30 frames run back to back and can finish before the fetch does on a
// loaded machine. On timeout it returns anyway, so the caller's own assertion
// reports what the page shows.
func openPageUntil(t *testing.T, id string, cond func(page core.Widget) bool) (*MainPage, core.Widget, render.Rect) {
	t.Helper()
	shell, page, viewport, mw := openPageWindow(t, id)
	testwait.UntilDo(t, 10*time.Second, "the page condition", func() {
		pump(mw, viewport, 1)
	}, func() bool { return cond(page) })
	return shell, page, viewport
}

// openPageUntilPainted is the paint-sweep form of openPageUntil: it opens the rail
// page id like openPage, then keeps pumping frames until distinctColorsIn(shell,
// viewport, page.Bounds()) reaches 4 or 10s pass. openPageUntil's condition only
// receives the page, but the paint condition needs the shell and viewport, so
// this helper performs the same loop here.
func openPageUntilPainted(t *testing.T, id string) (*MainPage, core.Widget, render.Rect) {
	t.Helper()
	shell, page, viewport, mw := openPageWindow(t, id)
	deadline := time.Now().Add(10 * time.Second)
	for distinctColorsIn(shell, viewport, page.Bounds()) < 4 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		pump(mw, viewport, 1)
	}
	return shell, page, viewport
}

// openPageWindow is openPage's body; it also returns the main window so
// openPageUntil can keep pumping frames.
func openPageWindow(t *testing.T, id string) (*MainPage, core.Widget, render.Rect, *mainwindow.MainWindow) {
	t.Helper()
	shell := newTestShell(t)
	viewport := render.Rect{X: 0, Y: 0, W: 1400, H: 900}
	mw := newTestWindow(t, shell)
	mw.MeasureAndLayout(viewport.W, viewport.H)

	rail := mainShellOf(t, shell)
	idx := railIndexOf(rail, id)
	if idx < 0 {
		t.Fatalf("no rail page with id %q", id)
	}
	rail.Select(idx)

	page := rail.PageAt(idx)
	if page == nil {
		t.Fatalf("rail entry %q has no page", id)
	}
	// The app updates and re-lays out every frame (cmd/garnish LayoutF).
	pump(mw, viewport, 30)
	return shell, page, viewport, mw
}

// pump runs n frames of the app's real update+layout cycle.
func pump(mw *mainwindow.MainWindow, viewport render.Rect, n int) {
	for i := 0; i < n; i++ {
		mw.UpdateRoot()
		mw.MeasureAndLayout(viewport.W, viewport.H)
	}
}

// railIndexOf returns the rail index whose page widget has the given ID, or -1.
// Pages are addressed by ID rather than by rail label because the ID is what
// production code looks them up by.
func railIndexOf(rail *inputs.AppShell, id string) int {
	for i := 0; i < rail.PageCount(); i++ {
		if p := rail.PageAt(i); p != nil && p.ID() == id {
			return i
		}
	}
	return -1
}

// railPageIDs lists the widget ID of every destination page in the nav rail.
// Derived from the live shell, so a page added later is covered without
// anybody remembering to extend a list.
//
// The list is computed once per process, from the shared booted shell (see
// bootedShell). Every caller gets the same slice, so none may modify it.
func railPageIDs(t *testing.T) []string {
	t.Helper()
	buildBootedShell(t)
	return railIDs
}

// bootedShell returns the one shell the process builds for tests that only
// read a booted shell's structure: which pages the rail holds and in what
// order, and which parts the constructor wired. It is built once, and
// unmounted as soon as it is built — not at the end of whichever test asked
// first — so its background work (presence probe, watchers, validators) is
// stopped and it cannot disturb another test; its widget tree stays intact.
//
// A caller must leave it exactly as it found it: no Select, no drop, no
// Update, no frames, no field writes. A test that changes a shell, or needs
// one that is live, builds its own with newTestShell.
func bootedShell(t *testing.T) *MainPage {
	t.Helper()
	buildBootedShell(t)
	if bootShell == nil {
		t.Fatal("the shared booted shell was not built: the shell constructor failed in an earlier test")
	}
	return bootShell
}

// buildBootedShell builds the shared booted shell and reads the rail's page
// IDs from it, once per process.
func buildBootedShell(t *testing.T) {
	t.Helper()
	railIDsOnce.Do(func() {
		scope := &cleanupScope{TB: t}
		shell := newTestShell(scope)
		rail := mainShellOf(t, shell)
		for i := 0; i < rail.PageCount(); i++ {
			if p := rail.PageAt(i); p != nil {
				railIDs = append(railIDs, p.ID())
			}
		}
		scope.run()
		bootShell = shell
	})
}

var (
	railIDsOnce sync.Once
	railIDs     []string
	bootShell   *MainPage
)

// cleanupScope is a testing.TB whose cleanups run when run is called, not when
// the test ends. It lets a helper that builds something expensive for a
// process-wide cache release it at once.
type cleanupScope struct {
	testing.TB
	fns []func()
}

func (c *cleanupScope) Cleanup(f func()) { c.fns = append(c.fns, f) }

// run calls the registered cleanups last-in first-out, as testing does.
func (c *cleanupScope) run() {
	for i := len(c.fns) - 1; i >= 0; i-- {
		c.fns[i]()
	}
	c.fns = nil
}

// requirePageArea is the paint sweep's area assertion: an opened page was
// laid out with an area. b is the page's Bounds().
func requirePageArea(t testing.TB, id string, b render.Rect) {
	t.Helper()
	if b.W <= 0 || b.H <= 0 {
		t.Fatalf("%q was laid out with an empty rect %+v", id, b)
	}
}

// requirePagePainted is the paint sweep's paint assertion: n, the page's
// distinctColorsIn count, shows a page that is not blank.
func requirePagePainted(t testing.TB, id string, n int) {
	t.Helper()
	if n < 4 {
		t.Errorf("%q painted only %d distinct colours — the page is blank", id, n)
	}
}

// requireDiskUntouched is the paint sweep's disk assertion for a caller
// that snapshots per page: nothing was added or changed since before.
func requireDiskUntouched(t *testing.T, id string, before treeSnapshot) {
	t.Helper()
	added, changed, _ := before.diff(t)
	if len(added)+len(changed) > 0 {
		t.Errorf("opening %q modified the working tree — added %v, changed %v",
			id, added, changed)
	}
}

// TestPageOpen_PaintsAndLeavesDiskAlone opens every page in the nav rail and
// asserts it draws something and writes nothing.
//
// Two tiers. The full tier is this test. Under -short it is skipped and
// TestShell_IsFreedWhenItsTestEnds is the stand-in: it runs the same area,
// paint and disk assertions on the shells it already opens.
func TestPageOpen_PaintsAndLeavesDiskAlone(t *testing.T) {
	if testing.Short() {
		t.Skip("TestPageOpen_PaintsAndLeavesDiskAlone opens a fresh shell per page and is full-tier only; " +
			"under -short TestShell_IsFreedWhenItsTestEnds keeps the promise: it opens every rail page in a fresh shell " +
			"and requires the same area, the same paint and an untouched working tree for each")
	}
	theme.SetTheme(themes.Light())
	// One walk per page, not two: the tree a page's check leaves behind is the
	// "before" of the next page, so each diff's rescan is carried forward.
	// Anything a page's cleanup writes after its own check lands in the next
	// page's diff rather than going unseen.
	before := snapshotTree(t)
	for _, id := range railPageIDs(t) {
		t.Run(id, func(t *testing.T) {
			f := newFakeOmni(t, smokeDSL)
			useFakeOmni(t, f)

			shell, page, viewport := openPageUntilPainted(t, id)

			added, changed, now := before.diff(t)
			before = now
			if len(added)+len(changed) > 0 {
				t.Errorf("opening %q modified the working tree — added %v, changed %v",
					id, added, changed)
			}
			requirePageArea(t, id, page.Bounds())
			requirePagePainted(t, id, distinctColorsIn(shell, viewport, page.Bounds()))
		})
	}
}

// recordingTB is a testing.TB that records Errorf and Fatalf instead of
// failing, so a test can show an assertion helper rejects a bad input.
type recordingTB struct {
	testing.TB
	errors, fatals []string
}

func (r *recordingTB) Helper() {}
func (r *recordingTB) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}
func (r *recordingTB) Fatalf(format string, args ...any) {
	r.fatals = append(r.fatals, fmt.Sprintf(format, args...))
}

// TestOpenedPageChecks_RejectAnEmptyOrBlankPage: the area and paint
// assertions both tiers of the paint sweep share fail on an empty rect and
// on fewer than 4 colours, and pass at the boundary.
func TestOpenedPageChecks_RejectAnEmptyOrBlankPage(t *testing.T) {
	rec := &recordingTB{TB: t}
	requirePageArea(rec, "p", render.Rect{W: 0, H: 10})
	requirePageArea(rec, "p", render.Rect{W: 10, H: 0})
	if len(rec.fatals) != 2 || !strings.Contains(rec.fatals[0], "empty rect") {
		t.Errorf("an empty rect must fail twice, got %v", rec.fatals)
	}
	requirePagePainted(rec, "p", 3)
	if len(rec.errors) != 1 || !strings.Contains(rec.errors[0], "the page is blank") {
		t.Errorf("3 colours must fail once, got %v", rec.errors)
	}

	ok := &recordingTB{TB: t}
	requirePageArea(ok, "p", render.Rect{W: 1, H: 1})
	requirePagePainted(ok, "p", 4)
	if len(ok.errors)+len(ok.fatals) != 0 {
		t.Errorf("a 1x1 page with 4 colours must pass, got %v %v", ok.errors, ok.fatals)
	}
}

// TestPageOpen_UmlShowsEveryTable is the regression for the original report:
// the UML page reached a state where its document held every table and its
// diagram held none, while the status line reported success. Asserting on the
// document alone passes in exactly that state, so assert on the widget.
func TestPageOpen_UmlShowsEveryTable(t *testing.T) {
	theme.SetTheme(themes.Light())
	f := newFakeOmni(t, smokeDSL)
	useFakeOmni(t, f)

	// The schema arrives asynchronously from the fake server; wait for the
	// load to settle (tables imported, or the status leaves "Loading schema…")
	// instead of trusting a fixed frame count.
	_, page, _ := openPageUntil(t, "uml", func(p core.Widget) bool {
		u, ok := p.(*Uml)
		return !ok || len(u.doc.Tables) > 0 || umlStatus(u) != "Loading schema…"
	})
	u, ok := page.(*Uml)
	if !ok {
		t.Fatalf("UML tab holds %T, want *Uml", page)
	}
	d, _ := core.FindByID(u, "uml-canvas").(*uml.Diagram)
	if d == nil {
		t.Fatal("no uml-canvas diagram")
	}
	nodes := len(d.Graph().Nodes())
	tables := len(u.doc.Tables)

	if tables == 0 {
		t.Fatalf("no tables imported from the fake server (status: %q)", umlStatus(u))
	}
	if nodes != tables {
		t.Errorf("diagram shows %d node(s) for %d table(s) — status says %q",
			nodes, tables, umlStatus(u))
	}
	// Every kind in the fixture must be drawable, ticket blocks included.
	for _, want := range []string{"Users", "Bugs", "Requirements", "Files", "PluginHealth"} {
		if d.Graph().Node(want) == nil {
			t.Errorf("no node for %q — a block kind was dropped on the way to the diagram", want)
		}
	}
}

// revisitAndCount switches the rail away from the page with the given id and
// back, runs the frames the app runs, and returns how many distinct colours
// the page then paints. It is the one revisit step of both tiers.
func revisitAndCount(shell *MainPage, mw *mainwindow.MainWindow, rail *inputs.AppShell, id string, viewport render.Rect) int {
	idx := railIndexOf(rail, id)
	other := 0
	if idx == 0 {
		other = 1
	}
	rail.Select(other)
	pump(mw, viewport, 5)
	rail.Select(idx)
	pump(mw, viewport, 25)
	return distinctColorsIn(shell, viewport, rail.PageAt(idx).Bounds())
}

// TestPageOpen_SurvivesRevisiting switches away from each page and back. A page
// that only works the first time it is shown is a page whose setup ran in a
// constructor and whose teardown ran on hide; the user meets that as a tab that
// goes blank the second time they click it.
//
// Two tiers. The full tier is this test: two revisits on a fresh shell per
// page. Under -short it is skipped and the revisit subtest of
// TestPageOpen_LaysOutAtEverySize is the stand-in: one revisit, the same
// frames and the same threshold, on the shell the size sweep opened.
func TestPageOpen_SurvivesRevisiting(t *testing.T) {
	if testing.Short() {
		t.Skip("TestPageOpen_SurvivesRevisiting builds a fresh shell per page and is full-tier only; " +
			"under -short the revisit subtest of TestPageOpen_LaysOutAtEverySize keeps the promise: " +
			"it switches away from each opened page and back on the shared shell and requires it to paint")
	}
	theme.SetTheme(themes.Light())
	for _, id := range railPageIDs(t) {
		t.Run(id, func(t *testing.T) {
			f := newFakeOmni(t, smokeDSL)
			useFakeOmni(t, f)

			shell := newTestShell(t)
			viewport := render.Rect{X: 0, Y: 0, W: 1400, H: 900}
			mw := newTestWindow(t, shell)
			mw.MeasureAndLayout(viewport.W, viewport.H)
			rail := mainShellOf(t, shell)

			var first, second int
			for round := 0; round < 2; round++ {
				n := revisitAndCount(shell, mw, rail, id, viewport)
				if round == 0 {
					first = n
				} else {
					second = n
				}
			}
			if second < 4 {
				t.Errorf("%q painted only %d distinct colours on a revisit (%d the first time) — it goes blank when reopened",
					id, second, first)
			}
		})
	}
}

// TestPageOpen_LaysOutAtEverySize opens each page at sizes from a small laptop
// window up to a wide monitor and asserts nothing escapes its parent.
//
// Clipping is the defect class this catches: a child laid out past its parent's
// edge draws over its neighbours and steals their clicks, and it only shows up
// at the sizes nobody develops at. layout's contract is that a child's bounds
// are contained in the area its parent arranged it into, so this is a real
// invariant, not a heuristic.
//
// Two tiers. The full tier opens a fresh shell at each size (a shell per page
// per size), so a page that lays out differently when first opened at a size
// than after a resize is caught. Under -short the stand-in is this same test
// laying out one opened shell at all three sizes: the page is opened at the
// first size asked for and resized to each further one, with the same
// assertions, which cuts the shell builds from one per page per size to one
// per page. The size subtests carry the same names in both tiers. Under -short
// each page also gets a revisit subtest, the stand-in of
// TestPageOpen_SurvivesRevisiting.
func TestPageOpen_LaysOutAtEverySize(t *testing.T) {
	theme.SetTheme(themes.Light())
	sizes := []render.Rect{
		{W: 1000, H: 700},
		{W: 1400, H: 900},
		{W: 1920, H: 1080},
	}
	for _, id := range railPageIDs(t) {
		if testing.Short() {
			t.Run(id, func(t *testing.T) { layOutOneShellAtSizes(t, id, sizes) })
			continue
		}
		for _, size := range sizes {
			t.Run(fmt.Sprintf("%s/%dx%d", id, size.W, size.H), func(t *testing.T) {
				f := newFakeOmni(t, smokeDSL)
				useFakeOmni(t, f)

				shell := newTestShell(t)
				mw := newTestWindow(t, shell)
				mw.MeasureAndLayout(size.W, size.H)
				rail := mainShellOf(t, shell)
				rail.Select(railIndexOf(rail, id))
				pump(mw, size, 20)

				checkPageLayout(t, rail.PageAt(railIndexOf(rail, id)), id, size)
			})
		}
	}
}

// layOutOneShellAtSizes is the -short stand-in of TestPageOpen_LaysOutAtEverySize
// for one page. The shell, its window and the fake server belong to t, the
// page's scope, and are released after its size checks. The first size checked
// opens the page; each later one resizes the same window and runs the same
// frames, then asserts what the full tier asserts. After the sizes, the
// revisit subtest switches away from the page and back on the same shell, at
// the last size, and requires it to paint (revisitAndCount).
func layOutOneShellAtSizes(t *testing.T, id string, sizes []render.Rect) {
	f := newFakeOmni(t, smokeDSL)
	useFakeOmni(t, f)

	shell := newTestShell(t)
	mw := newTestWindow(t, shell)
	rail := mainShellOf(t, shell)
	opened := false
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.W, size.H), func(t *testing.T) {
			if !opened {
				mw.MeasureAndLayout(size.W, size.H)
				rail.Select(railIndexOf(rail, id))
				pump(mw, size, 20)
				opened = true
			} else {
				resizeAndPump(mw, size)
			}
			checkPageLayout(t, rail.PageAt(railIndexOf(rail, id)), id, size)
		})
	}
	last := sizes[len(sizes)-1]
	t.Run("revisit", func(t *testing.T) {
		if n := revisitAndCount(shell, mw, rail, id, last); n < 4 {
			t.Errorf("%q painted only %d distinct colours on a revisit — it goes blank when reopened", id, n)
		}
	})
}

// resizeAndPump lays an open window out at size and runs the frames the app
// runs after a resize. It is the one resize step both the shared-shell sweep
// and the hand-made-tree test use.
func resizeAndPump(mw *mainwindow.MainWindow, size render.Rect) {
	mw.MeasureAndLayout(size.W, size.H)
	pump(mw, size, 20)
}

// checkPageLayout is the assertion of the layout sweep: the page has an area,
// and nothing in it escapes its parent.
func checkPageLayout(t *testing.T, page core.Widget, id string, size render.Rect) {
	t.Helper()
	if b := page.Bounds(); b.W <= 0 || b.H <= 0 {
		t.Fatalf("%q got an empty rect %+v at %dx%d", id, b, size.W, size.H)
	}
	for _, v := range containmentViolations(page) {
		t.Errorf("at %dx%d: %s", size.W, size.H, v)
	}
}

// TestLaysOutAtEverySize_ResizeCatchesAnEscape: the shared-shell path of the
// layout sweep still sees an escape that appears only after a resize. A
// fixed-width child sits in a container that is wide enough at the first size
// and too narrow at the second, and the tree is laid out through the same
// resize step the sweep uses.
func TestLaysOutAtEverySize_ResizeCatchesAnEscape(t *testing.T) {
	theme.SetTheme(themes.Light())
	root := inputs.NewContainer("escape-root")
	root.SetLayout(layout.NewHorizontalLayout(0))
	holder := inputs.NewContainer("escape-holder")
	holder.SetStretch(1, 0)
	holder.SetLayout(layout.NewVerticalLayout(0))
	child := inputs.NewContainer("escape-child")
	child.SetFixedSize(600, 40)
	holder.AddChild(child)
	// A fixed-width spacer takes most of a narrow window, so the stretching
	// holder is squeezed below its fixed-width child.
	spacer := inputs.NewContainer("escape-spacer")
	spacer.SetFixedSize(500, 40)
	root.AddChild(spacer)
	root.AddChild(holder)
	unmountAtEnd(t, root)
	mw := newTestWindow(t, root)

	wide := render.Rect{W: 1400, H: 700}
	narrow := render.Rect{W: 1000, H: 700}

	resizeAndPump(mw, wide)
	if v := containmentViolations(root); len(v) != 0 {
		t.Fatalf("at %dx%d nothing should escape, got %v", wide.W, wide.H, v)
	}
	resizeAndPump(mw, narrow)
	if v := containmentViolations(root); len(v) == 0 {
		t.Errorf("at %dx%d the 600px child no longer fits its holder, but no escape was reported (child %+v in holder %+v)",
			narrow.W, narrow.H, child.Bounds(), holder.Bounds())
	}
}

// TestClipsChildrenUsesEffectiveOverflow: the containment check reads what a
// container does here, not the raw field. A fresh container holds
// OverflowDefault on both axes, which resolves to Visible on unfixed axes, so
// it is still held to containment; a fixed axis with no explicit choice
// derives a scroll, and its content is reachable by wheel, so it is exempt.
func TestClipsChildrenUsesEffectiveOverflow(t *testing.T) {
	unfixed := inputs.NewContainer("unfixed")
	if clipsChildren(unfixed) {
		t.Errorf("a default container with no fixed axis resolves Visible on both axes and must stay held to containment")
	}

	fixed := inputs.NewContainer("fixed")
	fixed.SetFixedSize(0, 100)
	if !clipsChildren(fixed) {
		t.Errorf("a fixed-height container derives a scroll on its fixed axis and must be exempt from containment")
	}

	explicit := inputs.NewContainer("explicit")
	explicit.OverflowY = inputs.OverflowAuto
	if !clipsChildren(explicit) {
		t.Errorf("an explicit Auto still reads as a scroll viewport")
	}
}

// TestTreeClipExcuseIsPerAxis: a default Tree scrolls sideways but, with no
// height bound, not vertically, so rows laid past its bottom edge are a
// vertical containment violation; giving it a vertical stretch weight makes
// it scroll vertically too and excuses the same rows.
func TestTreeClipExcuseIsPerAxis(t *testing.T) {
	build := func(stretchV int) *inputs.Tree {
		tt := inputs.NewTree("per-axis-tree")
		tt.SetColumns([]inputs.TreeColumn{{Title: "Name"}, {Title: "State"}})
		tt.HideRoot = true
		tt.SuppressHierarchy = true
		tt.CellFor = func(n *inputs.TreeNode, col int) core.Widget {
			return inputs.NewLabel(n.Label, n.Label)
		}
		items := make([]inputs.Row, 0, 50)
		for i := 0; i < 50; i++ {
			items = append(items, inputs.Row{Key: inputs.RowKey(fmt.Sprintf("row%d", i)), Label: fmt.Sprintf("row %d", i)})
		}
		tt.SetSource(&inputs.SliceSource[inputs.Row]{
			Items: items,
			Key:   func(r inputs.Row) inputs.RowKey { return r.Key },
			Row:   func(r inputs.Row) inputs.Row { return r },
		})
		tt.Refresh()
		if stretchV > 0 {
			tt.SetStretch(0, stretchV)
		}
		unmountAtEnd(t, tt)
		tt.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 200})
		return tt
	}

	unbounded := build(0)
	if !unbounded.ScrollsX() || unbounded.ScrollsY() {
		t.Fatalf("premise: default Tree ScrollsX=%v ScrollsY=%v, want true/false", unbounded.ScrollsX(), unbounded.ScrollsY())
	}
	if v := containmentViolations(unbounded); len(v) == 0 {
		t.Errorf("a content-sized Tree with rows past its bottom edge was not reported; bounds %+v children %d", unbounded.Bounds(), len(unbounded.Children()))
	}

	stretched := build(1)
	if !stretched.ScrollsY() {
		t.Fatal("premise: a Tree with a vertical stretch weight must ScrollsY")
	}
	if v := containmentViolations(stretched); len(v) != 0 {
		t.Errorf("a vertically scrolling Tree must excuse rows past its bottom edge, got %v", v)
	}
}

// containmentViolations lists every place a visible child is laid out past its
// parent's edge — content the user cannot see or click.
//
// Two cases are deliberately not violations:
//
//   - An invisible or zero-area parent. A hidden banner keeps whatever bounds it
//     had when it was last shown, and comparing against a rect nothing was
//     arranged into says nothing about what the user sees.
//   - The graph node frame boundary. A Graph paints each node's widget into an
//     offscreen cache at the widget's natural size and blits that scaled by the
//     camera, so a card's children are positioned in card-local coordinates
//     while the frame's bounds are in screen coordinates. The two rects are not
//     comparable. Everything *inside* the card is still checked, which is how
//     the cropped Default column was found.
func containmentViolations(root core.Widget) []string {
	var out []string
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		pb := w.Bounds()
		// A Tree excuses an escape only on an axis it scrolls: sideways
		// escapes need ScrollsX, top/bottom escapes need ScrollsY. Every
		// other parent is excused wholesale by clipsChildren.
		tree, isTree := w.(*inputs.Tree)
		checkChildren := w.Base().IsVisible() && pb.W > 0 && pb.H > 0 &&
			!strings.HasPrefix(w.ID(), graphNodeFramePrefix) &&
			(isTree || !clipsChildren(w))
		for _, c := range w.Children() {
			if c == nil {
				continue
			}
			cb := c.Bounds()
			if checkChildren && c.Base().IsVisible() && cb.W > 0 && cb.H > 0 {
				escapesX := cb.X < pb.X || cb.X+cb.W > pb.X+pb.W
				escapesY := cb.Y < pb.Y || cb.Y+cb.H > pb.Y+pb.H
				escapes := escapesX || escapesY
				if isTree {
					escapes = (escapesX && !tree.ScrollsX()) ||
						(escapesY && !tree.ScrollsY())
				}
				if escapes {
					out = append(out, fmt.Sprintf("%q %+v escapes parent %q %+v",
						c.ID(), cb, w.ID(), pb))
				}
			}
			walk(c)
		}
	}
	walk(root)
	return out
}

// graphNodeFramePrefix is the ID prefix glimmer's Graph gives the frame it wraps
// each node widget in.
const graphNodeFramePrefix = "__graph_node_"

// clipsChildren reports whether w confines its content to its own rect on some
// axis — a scrolling or hidden overflow. Content taller than a scroll viewport
// is the whole point of scrolling, not a layout fault, so those parents are not
// held to containment.
func clipsChildren(w core.Widget) bool {
	switch c := w.(type) {
	case *inputs.Container:
		// A container clips or scrolls on an axis by its effective mode:
		// an explicit Auto/Hidden/Scroll always clips, and a fixed axis
		// with no explicit choice derives a scroll (Auto), so both are a
		// self-contained viewport.
		return c.EffectiveOverflowX() != inputs.OverflowVisible || c.EffectiveOverflowY() != inputs.OverflowVisible
	case *cards.ReviewPanel:
		// The extracted review card: a container subclass, so the switch
		// above misses it. Same self-scrolling contract — content taller
		// than the panel is reachable by wheel, not clipped.
		return c.Container.EffectiveOverflowX() != inputs.OverflowVisible || c.Container.EffectiveOverflowY() != inputs.OverflowVisible
	case *files.FileExplorer:
		// A Tree embedder with the same self-scrolling contract: it drives
		// ScrollY itself under the OverflowVisible model (see Tree's Overflow
		// docs), so rows past its bounds are reachable by wheel, not clipped.
		return true
	case *inputs.TabView:
		// An overflowing strip holds its tabs at natural width and pans
		// them (wheel + edge arrows); a tab outside the strip is still
		// reachable. A fitting strip shows every tab, so there is nothing
		// to excuse — and nothing escapes either.
		return c.StripOverflows()
	}
	return false
}

// --- disk guard --------------------------------------------------------------

// treeSnapshot records size+modtime per file so a test can prove that merely
// looking at a page left the repo untouched.
type treeSnapshot map[string]string

// guardedRoots are the directories a page could plausibly write into during a
// test: the package directory (which is the process working directory under
// `go test`, and therefore the default project directory) and the repo root.
func guardedRoots(t *testing.T) []string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return []string{wd, filepath.Dir(wd)}
}

// skipDir keeps the walk cheap and free of churn the app does not cause.
func skipDir(name string) bool {
	switch name {
	case ".git", "node_modules", "docs", "testdata", ".claude", "dist", "build":
		return true
	}
	return false
}

func snapshotTree(t *testing.T) treeSnapshot {
	t.Helper()
	snap := treeSnapshot{}
	for _, root := range guardedRoots(t) {
		walkGuarded(root, func(path string, info fs.FileInfo) {
			snap[path] = fmt.Sprintf("%d/%d", info.Size(), info.ModTime().UnixNano())
		})
	}
	return snap
}

// diff reports files that appeared or changed since the snapshot, and returns
// the tree as it is now so the caller can diff the next step against it.
func (s treeSnapshot) diff(t *testing.T) (added, changed []string, now treeSnapshot) {
	t.Helper()
	now = snapshotTree(t)
	for path, stamp := range now {
		prev, existed := s[path]
		switch {
		case !existed:
			added = append(added, filepath.Base(path))
		case prev != stamp:
			changed = append(changed, filepath.Base(path))
		}
	}
	sort.Strings(added)
	sort.Strings(changed)
	return added, changed, now
}

// walkGuarded visits regular files under root, one level of recursion into the
// package directory and none into skipped directories.
//
// Directories are read concurrently: the walk is bound by stat latency (the
// checkout may sit on a slow mount), not by CPU. visit is called under a lock,
// so it may write to a map.
func walkGuarded(root string, visit func(string, fs.FileInfo)) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	var walk func(dir string)
	walk = func(dir string) {
		defer wg.Done()
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, d := range entries {
			path := filepath.Join(dir, d.Name())
			if d.IsDir() {
				if skipDir(d.Name()) {
					continue
				}
				// Only the roots themselves and their immediate children matter;
				// deeper trees belong to other packages.
				if rel, _ := filepath.Rel(root, path); strings.Count(rel, string(filepath.Separator)) > 1 {
					continue
				}
				wg.Add(1)
				go walk(path)
				continue
			}
			info, err := d.Info()
			if err != nil {
				continue
			}
			mu.Lock()
			visit(path, info)
			mu.Unlock()
		}
	}
	wg.Add(1)
	walk(root)
	wg.Wait()
}

// --- render probe ------------------------------------------------------------

// distinctColorsIn draws the window and counts distinct colours inside rect. A
// page that failed to paint is a flat field; a real one has chrome, text and
// borders. Cheap, and it fails for the right reason.
func distinctColorsIn(root core.Widget, viewport, rect render.Rect) int {
	surf := canvas.NewCPUSurface(viewport.W, viewport.H)
	surf.FillRect(image.Rect(0, 0, viewport.W, viewport.H), theme.Active().Tokens.Surface)
	root.Draw(surf)
	img := surf.Image()

	seen := map[color.RGBA]bool{}
	for y := rect.Y; y < rect.Y+rect.H && y < viewport.H; y += 2 {
		for x := rect.X; x < rect.X+rect.W && x < viewport.W; x += 2 {
			if x < 0 || y < 0 {
				continue
			}
			seen[img.RGBAAt(x, y)] = true
		}
	}
	return len(seen)
}
