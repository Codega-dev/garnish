package pages

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/action"
	gcatalog "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/mainwindow"
)

// newTestShell builds the full top-level garnish UI. Use this only for
// tests that genuinely exercise cross-page routing or the MainPage shell
// (Ctrl+S keymap, file.saveAll fan-out across canvases+editors, layout
// slot wiring). Tests that only care about Canvas or Designer behaviour
// should use newTestCanvas / newTestDesigner instead.
//
// The shell is unmounted when the test ends. A shell starts goroutines (the
// presence probe, a file watcher, one validator per editor) and they hold it:
// before this cleanup every shell a test built stayed in memory until the
// test binary exited, and the package's live heap reached 3 GB.
func newTestShell(t testing.TB) *MainPage {
	t.Helper()
	return newTestShellWithProject(t, "")
}

// shellBuilds counts every full shell a test builds. It is read by the -short
// shell-build budget (shell_budget_test.go), which is why every test-side
// construction of a shell goes through newTestShell or newTestShellWithProject.
var shellBuilds atomic.Int64

// newTestShellWithProject is newTestShell for a shell that opens
// startupProject ("" is the default, which newTestShell uses). It is the one
// place a test constructs a MainPage, so the build counter sees every shell.
func newTestShellWithProject(t testing.TB, startupProject string) *MainPage {
	t.Helper()
	shellBuilds.Add(1)
	restoreVariantsAtEnd(t)
	var s *MainPage
	inFixtureDir(nil, func() {
		if startupProject == "" {
			s = NewMainPage()
		} else {
			s = NewMainPageWithProject(startupProject)
		}
	})
	t.Cleanup(func() { core.FireUnmount(s) })
	return s
}

// nextTestShell does what cmd/garnish does before a frame of a shell that is Outdated.
func nextTestShell(t testing.TB, old *MainPage) *MainPage {
	t.Helper()
	shellBuilds.Add(1)
	s := old.Successor()
	core.FireUnmount(old)
	t.Cleanup(func() { core.FireUnmount(s) })
	return s
}

// restoreVariantsAtEnd puts the process-global variant registry back as it was
// when the test ends. Saving a .glimmer.go writes the session's custom variants
// beside it (the shipped ChatTabsPanel "Planning" among them) and opening one
// re-registers them under that project's owner, so the next project switch in
// any test unregisters them process-wide. A test that outlives that switch
// (the next -count iteration, say) would then find its chat variant gone.
// Registered before the shell's unmount cleanup, so it runs after it.
func restoreVariantsAtEnd(t testing.TB) {
	t.Helper()
	before := catalog.CustomVariants()
	prevDir := loadedVariantsDir
	t.Cleanup(func() {
		if loadedVariantsDir != prevDir && loadedVariantsDir != "" {
			catalog.UnregisterOwner(projectOwner(loadedVariantsDir))
		}
		for _, v := range before {
			catalog.RegisterVariant(v)
		}
		loadedVariantsDir = prevDir
	})
}

// unmountAtEnd unmounts w when the test ends, and returns w. Every page or
// widget tree a test builds goes through it (the helpers below do it for
// their callers): a widget that is never unmounted keeps its theme-change
// hooks, and a hook keeps the widget, its whole tree, and every surface the
// tree painted reachable until the test binary exits.
func unmountAtEnd[W core.Widget](t testing.TB, w W) W {
	t.Helper()
	t.Cleanup(func() { core.FireUnmount(w) })
	return w
}

// newTestWindow builds a MainWindow for root and closes it when the test
// ends. Use it instead of mainwindow.NewMainWindow in tests: a window that is
// never closed keeps its theme-change hook, and the hook keeps the window and
// everything under root reachable for the life of the test binary.
func newTestWindow(t testing.TB, root core.Widget) *mainwindow.MainWindow {
	t.Helper()
	mw := mainwindow.NewMainWindow(root)
	t.Cleanup(mw.Close)
	return mw
}

// designerOf walks the shell's widget tree to find the Designer sub-page.
// MainPage doesn't hold sub-pages as fields; production code captures
// them in closures at boot. Tests that need to inspect Designer state
// (active canvas, inspector body, etc.) walk the tree the same way.
func designerOf(t *testing.T, s *MainPage) *Designer {
	t.Helper()
	d, ok := core.FindByID(s, "designer").(*Designer)
	if !ok || d == nil {
		t.Fatalf("designer page not found in shell")
	}
	return d
}

// mainShellOf returns main-shell, the window's AppShell in its Rail chrome
// (the app's primary nav: destinations, areas and the page stack in one
// widget).
func mainShellOf(t *testing.T, s *MainPage) *inputs.AppShell {
	t.Helper()
	shell, ok := core.FindByID(s, "main-shell").(*inputs.AppShell)
	if !ok || shell == nil {
		t.Fatalf("main-shell not found in shell")
	}
	return shell
}

// mustRunAction runs id through the shell's action registry from the
// focused widget (or the shell when nothing is focused). It fails the test
// when the action does not resolve, so callers assert registration
// implicitly.
func mustRunAction(t *testing.T, s *MainPage, id string) {
	t.Helper()
	from := core.Widget(s)
	if f := dispatch.Focused(); f != nil {
		from = f
	}
	if _, err := s.commands.Run(context.Background(), from, id, action.EmptyArgs()); err != nil {
		t.Fatalf("%s did not run: %v", id, err)
	}
}

// mustRunActionFrom runs id through the shell's registry from a specific
// widget, so focus-scoped routing is explicit (Files vs designer).
func mustRunActionFrom(t *testing.T, s *MainPage, from core.Widget, id string) {
	t.Helper()
	if from == nil {
		from = core.Widget(s)
	}
	if _, err := s.commands.Run(context.Background(), from, id, action.EmptyArgs()); err != nil {
		t.Fatalf("%s did not run from %T: %v", id, from, err)
	}
}

// mustRunActionWith runs id through the shell's registry like mustRunAction,
// passing named argument values. The Args are built against an action that
// declares the optional string "path" parameter (the file actions' only
// parameter), so an unknown name or a wrong value type fails the test.
func mustRunActionWith(t *testing.T, s *MainPage, id string, values map[string]any) {
	t.Helper()
	decl := action.Action{ID: id, Params: []action.Param{{
		Name: "path", Type: gcatalog.FieldString,
	}}}
	args, err := action.NewArgs(decl, values)
	if err != nil {
		t.Fatalf("%s args: %v", id, err)
	}
	from := core.Widget(s)
	if f := dispatch.Focused(); f != nil {
		from = f
	}
	if _, err := s.commands.Run(context.Background(), from, id, args); err != nil {
		t.Fatalf("%s did not run: %v", id, err)
	}
}

// newTestCanvas builds a single Canvas backed by a fresh registry and an
// empty models.Document. No SidebarTabs, no commands, no sub-pages —
// the minimum a Canvas-level test needs. onSelect / onMutate are wired
// to no-ops; tests that care about either can install their own hooks
// directly on the returned Canvas.
func newTestCanvas(t *testing.T) *widgets.Canvas {
	t.Helper()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	return unmountAtEnd(t, widgets.NewCanvas(reg, models.New(), func(string) {}, func() {}))
}

// newTestDesigner builds a Designer page (with its canvas, inspector,
// palette, connector subtree) without the surrounding MainPage. Use it
// for tests that need Designer-level state (inspectorBaseline,
// signalConnector, canvas tabs) but don't exercise cross-page routing.
//
// The Designer's publishers have no subscribers attached; the registry is
// fresh and project widgets are registered. NewDesigner() runs Build()
// to install the layout, so all slot widgets exist by the time this
// returns.
func newTestDesigner(t *testing.T) *Designer {
	t.Helper()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	d := unmountAtEnd(t, NewDesigner())
	inFixtureDir(t, func() { d.Wire(reg) })
	return d
}

// fixtureRoot is the one directory this test process keeps its fixtures in,
// made on first use. Each fixture used to be a directory of its own in the temp
// dir and none was removed: 15,000 of them lay there on 2026-12-17.
var fixtureRoot = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "garnish-fixture-")
	if err == nil {
		fixtureRootMade.Store(&dir)
	}
	return dir, err
})

// fixtureRootMade is fixtureRoot's directory, nil while no test has asked for
// one, so that removing it never makes it.
var fixtureRootMade atomic.Pointer[string]

// removeFixtures deletes fixtureRoot; TestMain calls it after the last test.
func removeFixtures() {
	if dir := fixtureRootMade.Load(); dir != nil {
		_ = os.RemoveAll(*dir)
	}
}

// inFixtureDir runs build with the working directory pointing at a small
// temporary project rather than pages/ itself. The explorer roots at the
// working directory and scans its sibling checkouts, so a fixture that holds
// one design file and sits under the temp dir keeps those scans small; the
// explorer code that runs is exactly what a user's launch runs. The previous
// directory is restored before returning. The built explorer keeps reading the
// fixture lazily, so it stays until the test process ends: TestMain removes
// fixtureRoot with everything in it.
func inFixtureDir(t *testing.T, build func()) {
	prev, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	root, err := fixtureRoot()
	if err != nil {
		panic(err)
	}
	// A parent of its own: the explorer scans the project's siblings.
	parent, err := os.MkdirTemp(root, "")
	if err != nil {
		panic(err)
	}
	dir := filepath.Join(parent, "project")
	if err := os.Mkdir(dir, 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fixture.glimmer.go"), []byte("package fixture\n"), 0o644); err != nil {
		panic(err)
	}
	if err := os.Chdir(dir); err != nil {
		panic(err)
	}
	defer func() {
		if err := os.Chdir(prev); err != nil {
			panic(err)
		}
	}()
	build()
}
