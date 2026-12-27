// garnish is a WYSIWYG designer for Glimmer UIs. M8 lays out the app
// shell (menu, palette, canvas, inspector) and stubs File →
// New/Open/Save/Save As. M9 wires drag-from-palette and code export.
package main

import (
	"context"
	"log"
	"math"
	"os"
	"runtime/debug"
	"sync"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/authstate"
	"example.com/garnish/app/bugfeed"
	"example.com/garnish/app/fonts"
	"example.com/garnish/app/fontstore"
	"example.com/garnish/app/imageloader"
	"example.com/garnish/app/osclipboard"
	"example.com/garnish/app/session"
	"example.com/garnish/app/themestate"
	"example.com/garnish/cards"
	"example.com/garnish/pages"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/ricochet2200/glimmer/render"
)

// zoomStep / zoomMin / zoomMax bound the Ctrl +/- user zoom. The effective UI
// scale handed to glimmer is DeviceScaleFactor × userZoom.
const (
	zoomStep = 0.1
	zoomMin  = 0.5
	zoomMax  = 3.0
)

type game struct {
	mw *mainwindow.MainWindow
	// userZoom is the user's Ctrl +/- zoom multiplier (1.0 = no zoom).
	userZoom float64
	// appliedScale is the effective UI scale currently in effect, so we only
	// rebuild the theme + relayout when it actually changes.
	appliedScale float64
	// physW/physH are the last physical screen dimensions from LayoutF, used to
	// relayout after a scale change that didn't change the window size.
	physW, physH int
	// maximized flips true on the first Update tick after the OS window
	// exists. Calling MaximizeWindow before RunGame is a no-op on some
	// platforms because the underlying window hasn't been created yet —
	// deferring it to the first Update reliably fills the work area.
	maximized bool
	// reauthing is true while the sign-in page is shown in response to an
	// auth failure; prevents re-entering the sign-in flow on every frame.
	reauthing  bool
	buildShell func()
	// fontsMu guards pendingFonts, the Google Fonts catalog handed back by
	// fontstore.InitAsync on its background goroutine; Update applies it on
	// the UI goroutine to whichever shell is the current root.
	fontsMu      sync.Mutex
	pendingFonts *fontstore.Env
	// exitRequested is set by the unsaved-changes prompt's Save / Discard
	// actions. ebiten reports the OS close request for exactly one frame,
	// so the prompt can't return Termination from its button callbacks —
	// it records the verdict here and the next Update exits.
	exitRequested bool
	// perfLog enables the frame raster + memory diagnostic: every perfWindow ticks
	// the top re-rasterized widgets are logged, so a hot idle window can
	// be attributed instead of guessed at, plus one memory line (GPU texture
	// residency and the Go heap) so growth is seen too. On via --perf or the
	// memory gate; off costs nothing.
	perfLog   bool
	perfTicks int
	// shellBuilt flips true when buildShell has run; the one-time
	// debug.FreeOSMemory release counts ticksSinceShellBuilt from there and
	// runs once per process (freedOSMemory). See memory.go.
	shellBuilt           bool
	ticksSinceShellBuilt int
	freedOSMemory        bool
	// memCheckTicks counts Update ticks toward the 3,600-tick (~1 minute)
	// budget check; lastMemoryWarn gates the over-budget log to at most
	// once every ten minutes. See memory.go.
	memCheckTicks  int
	lastMemoryWarn time.Time
	// memoryGate mirrors --memory-gate: no maximize, a fixed
	// 1920 x 1009 physical window, unfocused start, perf logging on.
	// gateSized flips true once the first Update tick sized the window;
	// the scale factor is only known once the window exists.
	memoryGate bool
	gateSized  bool
}

// perfWindow is the sample window in ticks (~10s at 60 TPS).
const perfWindow = 600

// perfReport logs one raster sample: total re-rasters, the hottest
// widgets with how they got dirty (repaint = bubbling invalidate,
// self = own surface only, bounds = relayout churn), and stacks for the
// top few so the invalidator is named, not guessed at. An idle window should report near-zero; a lone
// spinner shows up as one id with ~600 rasters. It also logs one memory
// sample (GPU texture residency and the Go heap) so a growing window is
// attributed instead of guessed at; see logPerfMemory.
func perfReport(mw *mainwindow.MainWindow) {
	offenders := core.PerfSample()
	fs := mw.TakeFrameStats()
	total := 0
	for _, o := range offenders {
		total += o.Rasts
	}
	top := offenders
	if len(top) > 8 {
		top = top[:8]
	}
	for i, o := range top {
		if i >= 3 || o.Stack == "" {
			break
		}
		log.Printf("garnish: perf %s marked via %s x%d:\n%s", o.ID, o.Mark, o.Marks, o.Stack)
	}
	log.Printf("garnish: perf %d ticks: drew %d frames (skipped %d), laid out %d (skipped %d), %d widget re-rasters (%.0f tps), top: %v",
		perfWindow, fs.Drawn, fs.DrawSkipped, fs.LaidOut, fs.LayoutSkipped, total, ebiten.ActualTPS(), top)
	logPerfMemory()
}

// setRoot replaces the window root. The previous root is unmounted with
// core.FireUnmount when it exists and differs from the new one, so its pages
// stop their data watches, pollers, timers and theme-change subscriptions
// instead of leaking another full shell on every re-auth. The root is then
// assigned and laid out when the physical window size is known.
func (g *game) setRoot(root core.Widget) {
	if old := g.mw.Root; old != nil && old != root {
		if mp, ok := old.(*pages.MainPage); ok {
			mp.ApplyWindowTitle = nil
		}
		core.FireUnmount(old)
	}
	g.mw.Root = root
	if g.physW > 0 && g.physH > 0 {
		g.mw.MeasureAndLayout(g.physW, g.physH)
	}
}

// stageFonts is the InitAsync callback: it runs on the fontstore goroutine
// and only publishes the fetched catalog for the UI goroutine to apply.
func (g *game) stageFonts(env *fontstore.Env) {
	if env == nil {
		return
	}
	g.fontsMu.Lock()
	g.pendingFonts = env
	g.fontsMu.Unlock()
}

// applyPendingFonts runs on the UI goroutine from Update and applies a staged
// font catalog to whichever shell is the current root. A catalog staged while
// the sign-in gate is up waits for the next shell.
func (g *game) applyPendingFonts() {
	g.fontsMu.Lock()
	env := g.pendingFonts
	g.pendingFonts = nil
	g.fontsMu.Unlock()
	if env == nil || g.mw == nil {
		return
	}
	shell, ok := g.mw.Root.(interface{ SetFonts(*fontstore.Env) })
	if !ok {
		g.fontsMu.Lock()
		if g.pendingFonts == nil {
			g.pendingFonts = env
		}
		g.fontsMu.Unlock()
		return
	}
	if env.Registry != nil {
		installFontLoader(env.Registry)
		env.Registry.RegisterBundled(fonts.Files)
	}
	shell.SetFonts(env)
}

func (g *game) Update() error {
	if ebiten.IsWindowBeingClosed() {
		if g.requestWindowClose() {
			return ebiten.Termination
		}
	}
	if g.exitRequested {
		return ebiten.Termination
	}
	if g.memoryGate {
		// Size the window so its physical (framebuffer) size is 1920 x 1009:
		// the logical size is physical divided by the device scale factor.
		// Deferred to the first Update like maximized: ebiten.Monitor is
		// nil until the window exists, so the factor is only known here.
		if !g.gateSized {
			ds := deviceScale()
			ebiten.SetWindowSize(int(math.Round(1920/ds)), int(math.Round(1009/ds)))
			g.gateSized = true
		}
	} else if !g.maximized {
		ebiten.MaximizeWindow()
		g.maximized = true
	}
	g.handleZoomKeys()
	g.applyScaleIfChanged()
	// If any data source detected a 401, the stale API key has already been
	// cleared by authstate.Fail(). Only show the sign-in page when there is
	// genuinely no token left. In the browser another shell comes instead: it has a
	// sign-in page of its own, and gets the edits of whoever was signed in (ServerProject).
	if authstate.Failed() && !g.reauthing {
		authstate.Reset()
		if !g.hasGate() && pages.DesktopAuthSupported() && appsettings.Load().DataToken() == "" {
			g.reauthing = true
			g.setRoot(pages.NewAuthPage(func() {
				g.reauthing = false
				g.buildShell()
			}))
		}
	}
	// In the browser each sign-in has a shell of its own.
	if mp, ok := g.mw.Root.(*pages.MainPage); ok && mp.Outdated() {
		g.buildShell()
	}
	g.applyPendingFonts()
	g.mw.UpdateRoot()
	if g.perfLog {
		g.perfTicks++
		if g.perfTicks >= perfWindow {
			g.perfTicks = 0
			perfReport(g.mw)
		}
	}
	g.maybeFreeOSMemory()
	g.maybeWarnMemory(time.Now())
	return nil
}

// inBrowser says that this is the browser build. It is a variable for the tests.
var inBrowser = appsettings.InBrowser

// hasGate reports whether the shell shows the sign-in page itself.
func (g *game) hasGate() bool {
	_, shell := g.mw.Root.(*pages.MainPage)
	return shell && inBrowser()
}

// requestWindowClose handles one OS close request. It reports whether the
// window may close now: true when nothing is unsaved (or no designer shell
// is up yet), false when the unsaved-changes prompt took over — the
// prompt's Save / Discard actions flip exitRequested and the next Update
// exits, while Cancel leaves the app running.
func (g *game) requestWindowClose() bool {
	mp, ok := g.mw.Root.(*pages.MainPage)
	if !ok || mp == nil || !mp.HasUnsavedChanges() {
		return true
	}
	mp.ConfirmUnsavedClose(func() { g.exitRequested = true })
	return false
}

// Draw paints only frames that could differ from the one on screen; an idle
// window keeps its last image and costs the GPU nothing. main turns off
// ebiten's per-frame screen clear, which is what keeps that image.
func (g *game) Draw(s *ebiten.Image) { g.mw.DrawRootIfChanged(s) }

// Layout is required by ebiten.Game but unused: LayoutF below takes precedence
// and drives the physical-resolution screen sizing.
func (g *game) Layout(outsideW, outsideH int) (int, int) { return outsideW, outsideH }

// LayoutF sizes the screen image to the physical framebuffer (outside DIPs ×
// DeviceScaleFactor) so glyphs and vectors rasterize at native resolution
// instead of being upscaled (the cause of blurry text on high-DPI displays).
// The widget tree is laid out in that same physical-pixel space, which is also
// the space ebiten.CursorPosition reports in — so hit-testing stays aligned.
func (g *game) LayoutF(outsideW, outsideH float64) (float64, float64) {
	ds := deviceScale()
	physW, physH := outsideW*ds, outsideH*ds
	g.physW, g.physH = int(math.Round(physW)), int(math.Round(physH))
	// ebiten asks for layout every tick; only a size change or an invalidation
	// since the last pass can move anything.
	g.mw.LayoutIfChanged(g.physW, g.physH)
	return physW, physH
}

// deviceScale returns the current monitor's device scale factor, floored at 1.
func deviceScale() float64 {
	ds := ebiten.Monitor().DeviceScaleFactor()
	if ds <= 0 {
		ds = 1
	}
	return ds
}

// applyScaleIfChanged recomputes the effective UI scale (DPI × zoom) and, when
// it changed, pushes it into glimmer: SetUIScale rescales fonts, rebuilding the
// theme rescales token geometry (and fires the repaint hook), then we relayout
// at the current physical size.
func (g *game) applyScaleIfChanged() {
	eff := deviceScale() * g.userZoom
	if math.Abs(eff-g.appliedScale) < 0.0001 {
		return
	}
	g.appliedScale = eff
	themestate.SetUIScale(eff)
	if g.physW > 0 && g.physH > 0 {
		g.mw.MeasureAndLayout(g.physW, g.physH)
	}
}

// handleZoomKeys maps Ctrl +/- to user zoom and Ctrl+0 to reset. The actual
// scale application happens in applyScaleIfChanged later this same frame.
func (g *game) handleZoomKeys() {
	if !ebiten.IsKeyPressed(ebiten.KeyControl) {
		return
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEqual), inpututil.IsKeyJustPressed(ebiten.KeyKPAdd):
		g.setZoom(g.userZoom + zoomStep)
	case inpututil.IsKeyJustPressed(ebiten.KeyMinus), inpututil.IsKeyJustPressed(ebiten.KeyKPSubtract):
		g.setZoom(g.userZoom - zoomStep)
	case inpututil.IsKeyJustPressed(ebiten.Key0), inpututil.IsKeyJustPressed(ebiten.KeyKP0):
		g.setZoom(1.0)
	}
}

func (g *game) setZoom(z float64) {
	g.userZoom = math.Max(zoomMin, math.Min(zoomMax, z))
}

func main() {
	// Collect sooner. Measured on the ticket board, same build, thirty
	// seconds after start:
	//
	//	|                              | default | GOGC=50 + one debug.FreeOSMemory() 12s in |
	//	|------------------------------|---------|--------------------------------------------|
	//	| Go memory held from the OS   | 388 MB  | 304 MB                                     |
	//	| process private memory       | 572 MB  | 481 MB                                     |
	//	| process working set          | 475 MB  | 380 MB                                     |
	//	| collections in thirty secs  | 54      | 102                                        |
	//
	// garnish takes the percent the runtime already derived from GOGC
	// instead of reading the environment: the runtime default 100 is
	// lowered to 50, and any other value (including GOGC=off, -1) is kept.
	// An explicit GOGC=100 cannot be told apart from unset and gets 50; to
	// keep the runtime default, set GOGC to anything other than 100
	// (e.g. GOGC=101). See startupGCPercent.
	if prev := debug.SetGCPercent(50); startupGCPercent(prev) != 50 {
		debug.SetGCPercent(startupGCPercent(prev))
	}

	// --memory-gate runs the real program against the memory budget: no
	// sign-in page, a fixed 1920 x 1009 physical window opened unfocused,
	// perf logging on. See docs/kb/tools/perf.md. The program itself does
	// not read the GARNISH_MEMORY_GATE environment variable.
	memoryGate := memoryGateRequested(os.Args[1:])

	osclipboard.Install()
	initBrowser()
	// themestate owns the active theme as an editable, scale-independent
	// source of truth; Init activates it at the current UI scale.
	// EnablePersistence (before Init) makes Theme-page edits save immediately and
	// reload here on the next launch.
	themestate.EnablePersistence()
	themestate.Init()

	// Restore the developer's place across restarts. Opt-in for the same reason
	// as themestate: only the real app should read or write the user's session.
	session.EnablePersistence()

	// --project <name-or-path> (or a bare `garnish <name-or-path>`) opens
	// that project instead of the session's last one, so two windows can
	// sit on two projects. Names match remembered projects by folder or
	// garnish.json name; paths open directly. Supervision forwards argv
	// to the child, so the flag survives a review rebuild.
	startupProject := pages.ParseStartupProject(os.Args[1:])
	if startupProject != "" {
		log.Printf("garnish: opening project %q", startupProject)
	}

	// Give the (cgo-free) font registry both halves of the live window's
	// fonts: the GPU faces through ebiten text/v2, and the CPU sources
	// built over the go-text font ebiten already parsed, so each custom
	// font file parses once per cut for both backends. Headless tools
	// leave both nil and get CPU-only faces parsed per cut. The two
	// halves share one ebiten-source cache (gpuFontCuts): installing only
	// one would leave the backends parsing independently.
	gpuFonts := newGPUFontCuts()
	fontstore.GPUFaceProvider = gpuFonts.face
	fontstore.SharedSourceProvider = gpuFonts.shared

	// Register bundled fonts globally before building any page so the sign-in
	// gate — shown before the shell exists — has glyphs to render with.
	bundledEnv := fontstore.NewBundledEnv(fonts.Files)
	installFontLoader(bundledEnv.Registry)
	render.CustomFaceResolver = bundledEnv.Registry.Face

	mw := mainwindow.NewMainWindow(nil)
	// Frame raster tracing for hot-idle diagnosis: --perf or the memory
	// gate logs the top re-rasterized widgets every ~10s. Zero
	// overhead when off (one atomic load per raster, no map traffic).
	perfOn := perfTracingOn(os.Args[1:], memoryGate)
	if perfOn {
		core.SetPerfTracing(true)
		log.Print("garnish: perf tracing on — raster top-8 every ~10s")
	}
	g := &game{mw: mw, userZoom: 1.0, appliedScale: 1.0, perfLog: perfOn, memoryGate: memoryGate}

	// buildShell constructs the main designer shell and installs it as the
	// window root. Built lazily — after sign-in — so its data sources capture
	// the per-user API key rather than the empty pre-login token.
	//
	// **invariant:** the root is always a shell hosting the full page set
	// with exactly one page active; navigation goes through AppShell page
	// indices so the chrome (rail / top-tabs / drawer) can be re-skinned
	// without touching page code.
	g.buildShell = func() {
		// Wire the process-wide image loader so a inputs.Image's Source string
		// (local path / http(s):// / omni://) resolves through the right
		// backend. Built here (post-sign-in) so the omni backend captures the
		// per-user data token; re-runs on re-auth pick up a fresh one.
		omniFS, _, _ := cards.NewFileSource(cards.SourceOmniFiles)
		res := imageloader.New(omniFS, func() string {
			if mp, ok := g.mw.Root.(*pages.MainPage); ok && mp != nil {
				return mp.ProjectRoot()
			}
			return ""
		})
		inputs.SetDefaultImageLoader(res.Load, res)

		var shell *pages.MainPage
		if old, ok := g.mw.Root.(*pages.MainPage); ok && old.Outdated() {
			shell = old.Successor()
		} else {
			shell = pages.NewMainPageWithProject(startupProject)
		}
		shell.SetFonts(bundledEnv)
		if problem := themestate.PendingLoadProblem(); problem != "" {
			shell.NotifyThemeLoadProblem(problem)
		}
		// The window title follows the open project (MainPage computes,
		// main applies — pages must not import the ebiten driver). The
		// constructor runs before this assignment, so refresh explicitly;
		// apply only while this shell is still the current root so a shell
		// replaced by re-auth cannot clobber the new title.
		shell.ApplyWindowTitle = func(title string) {
			if g.mw.Root == shell {
				ebiten.SetWindowTitle(title)
			}
		}
		g.setRoot(shell)
		shell.RefreshWindowTitle()
		// If a Google Fonts API key is configured in settings.json
		// (googleFontsAPIKey), upgrade to the full catalog in the
		// background, preserving the bundled registry. The callback only
		// stages the result; Update applies it to the current shell on the
		// UI goroutine.
		if key := appsettings.Load().GoogleFontsAPIKey; key != "" {
			fontstore.InitAsync(key, fontstore.DefaultCacheDir(), g.stageFonts)
		}
		// Say at startup whether the bugs page will have anything in it.
		//
		// The review loop now reads bugs straight from the ticket store, so an
		// unconfigured or unreachable server means an empty page rather than a
		// stale local copy of one. That is the honest behaviour, but only if it
		// is said out loud: an empty page that looks identical whether there
		// are no bugs, no server, or no token is exactly the silence this loop
		// exists to avoid. In a goroutine because an unreachable server must
		// not delay the window.
		go func() {
			feed := bugfeed.FromAppSettings()
			if !feed.Configured() {
				log.Print("garnish: no ticket server configured, so the bugs page will be empty " +
					"(set a server and token in Settings)")
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), bugfeed.Timeout)
			defer cancel()
			bugs, err := feed.Open(ctx)
			if err != nil {
				log.Printf("garnish: could not read bugs from the ticket store, so the bugs page will be empty: %v", err)
				return
			}
			q, v := bugfeed.Waiting(bugs)
			if q == 0 && v == 0 {
				log.Print("garnish: no bugs are waiting on you")
				return
			}
			log.Printf("garnish: %d bug question(s) waiting for your answer, %d fix(es) waiting for your Verify", q, v)
		}()

	}
	// The one-time start-up release counts from the first shell build.
	origBuildShell := g.buildShell
	g.buildShell = func() {
		origBuildShell()
		g.noteShellBuilt()
	}

	// Default window title before the shell boots: MainPage refreshes it
	// to the open project (if any) through ApplyWindowTitle during
	// buildShell below, so this must run first or it clobbers that.
	ebiten.SetWindowTitle("Garnish")
	// Startup gate: on native builds with no usable data token at all, show
	// the sign-in page; it builds the shell once a key is saved. DataToken()
	// is the per-user SSO key, so without one the designer starts at
	// sign-in. On wasm (no loopback flow) we always boot to the shell.
	// The memory gate also boots straight to the shell so no token is
	// needed.
	if memoryGate {
		g.buildShell()
	} else if pages.DesktopAuthSupported() && appsettings.Load().DataToken() == "" {
		g.setRoot(pages.NewAuthPage(g.buildShell))
	} else {
		g.buildShell()
	}

	// 1280x800 is the size the window restores to when the user un-maximizes.
	// The actual on-open size is the OS work area (screen minus taskbar) —
	// the game's first Update calls MaximizeWindow once the window exists.
	// The memory gate instead sizes the window on its first Update tick to
	// a 1920 x 1009 physical window (logical size is physical divided by
	// the device scale factor, which is only known once the window exists)
	// and never maximizes.
	const restoredW, restoredH = 1280, 800
	mw.MeasureAndLayout(restoredW, restoredH)
	ebiten.SetWindowSize(restoredW, restoredH)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	// Draw skips unchanged frames (DrawRootIfChanged), so the screen must keep
	// its last image between draws instead of being cleared every frame.
	ebiten.SetScreenClearedEveryFrame(false)
	// Take over window closing so unsaved work prompts instead of
	// vanishing: Update sees IsWindowBeingClosed and routes through
	// requestWindowClose (prompt) or exits clean when clean.
	ebiten.SetWindowClosingHandled(true)
	if memoryGate {
		if err := ebiten.RunGameWithOptions(g, &ebiten.RunGameOptions{InitUnfocused: true}); err != nil {
			log.Fatal(err)
		}
	} else if err := ebiten.RunGame(g); err != nil {
		log.Fatal(err)
	}
}
