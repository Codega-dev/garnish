package conformance

import "path/filepath"

// glimmerWidgetPkgs are the glimmer widget packages scanned at Framework tier.
// Mirrors the glimmer gate's muiColorScanPackages — the dirs that contain
// designer-facing widgets. Non-widget glimmer packages (core, render, theme,
// themes, system, …) are deliberately excluded: render/ and themes/ define the
// raw values the rules forbid elsewhere, and core defines NewBaseWidget (not a
// catalog widget).
var glimmerWidgetPkgs = []string{
	"dialogs", "dock", "editors", "files",
	"graphs", "inputs", "menus", "uml", "datetime", "charts",
}

// garnishWidgetPkgs are the garnish packages scanned at Consumer tier — where
// garnish composes glimmer widgets. Generic painting belongs in glimmer;
// domain widgets with their own Draw stay here (a widget does its own
// painting, a card is pure composition — see docs/kb/pages/plugin-views.md).
// docpage is the document page the Files page mounts, wikipage the wiki client on
// top of it, and chatpanel the chat that cards and other applications show; all are
// held to the same rules.
var garnishWidgetPkgs = []string{"widgets", "cards", "pages", "docpage", "wikipage", "chatpanel"}

// garnishAppUIPkgs are the app/ packages scanned at Consumer tier. These hold
// widget-building or widget-adapting UI code that lives under app/ by
// layering; every other app/ package is designer plumbing or data and is
// listed, with a reason, in the completeness test below.
var garnishAppUIPkgs = []string{
	"app/omniblocks", "app/pagedesign", "app/discussion", "app/server/gqlsource",
	"app/runsfeed", "app/ticketchat", "app/chatbackend", "app/savedfilters",
}

// DefaultConfig builds the standard CI config: every glimmer widget package as a
// Framework root, every garnish widget package as a Consumer root, plus the
// shrink-only exemption maps ported from the glimmer gate. glimmerSrc is the
// glimmer repo root (containing inputs/, ...); garnishRoot is the garnish repo
// root (containing widgets/, pages/).
func DefaultConfig(glimmerSrc, garnishRoot string) Config {
	var roots []Root
	for _, p := range glimmerWidgetPkgs {
		roots = append(roots, Root{
			Dir: filepath.Join(glimmerSrc, p), RepoRoot: glimmerSrc, Repo: "glimmer", Tier: Framework,
		})
	}
	for _, p := range garnishWidgetPkgs {
		roots = append(roots, Root{
			Dir: filepath.Join(garnishRoot, p), RepoRoot: garnishRoot, Repo: "garnish", Tier: Consumer,
		})
	}
	for _, p := range garnishAppUIPkgs {
		roots = append(roots, Root{
			Dir: filepath.Join(garnishRoot, p), RepoRoot: garnishRoot, Repo: "garnish", Tier: Consumer,
		})
	}
	// cmd/ holds the application's main and the repository's Go tools; the
	// rules that apply to any garnish Go code (formatting, raw type, raw
	// colour, named spacing, hand-wiring where widgets are built, ...) scan
	// it like every other Consumer root. A tool that is deliberately not UI
	// code is excluded per rule with a reason, never by dropping cmd/.
	roots = append(roots, Root{
		Dir: filepath.Join(garnishRoot, "cmd"), RepoRoot: garnishRoot, Repo: "garnish", Tier: Consumer,
	})
	return Config{
		Roots:            roots,
		Exemptions:       defaultExemptions(),
		CompositionCalls: handComposeCallsFromSource(glimmerSrc),
	}
}

// customSpacingBacklog is the pre-existing layout-gap / BorderWidth backlog,
// captured when custom-spacing widened (2026-08-01), plus the glimmer sites
// the named-constant extension flags that this plan's garnish worktree
// cannot fix in place (they live in the glimmer worktree): the graph
// world-space GridSpacing and the menubar titlePad. (The analog-clock AM/PM
// gap was the third; glimmer fixed it and its entry is gone.)
// Shrink-only: burn these down file by file (the fix loop's -backlog mode
// targets them); never add. TestExemptionsAreNotStale fails on an entry that
// has been burnt down and not removed, so the list cannot quietly outlive
// the work.
func customSpacingBacklog() []string {
	return []string{
		"graphs/graph_model.go", // GridSpacing = 50: world-space grid, scales with zoom by design
		"inputs/menubar.go",     // titlePad = 12: fixed menu chrome, deliberately not themed
	}
}

// defaultCustomSpacingExemptions is the custom-spacing rule's exemption list:
// the pre-existing glimmer backlog plus the widget-shots screenshot harness,
// a command-line tool rather than UI code whose scene/layout gap literals are
// fixed screenshot geometry (excluded per rule with this reason).
func defaultCustomSpacingExemptions() []string {
	return append(customSpacingBacklog(),
		"cmd/widget-shots/dnd_shots.go",
		"cmd/widget-shots/hidden_shots.go",
		"cmd/widget-shots/main.go",
	)
}

// defaultExemptions ports the glimmer gate's shrink-only exemption lists, keyed
// by rule. New violations may not be added — fix them or move the constants
// into themes/build.go. Runtime keys (min-size-floor, clipping) are widget
// Names.
//
// The lists are checked in both directions by TestExemptionsAreNotStale: an
// entry whose file is gone, or whose rule no longer fires, fails the test. An
// exemption that excuses nothing is not harmless — it goes on excusing that
// file, and the next regression there lands silently.
func defaultExemptions() map[string][]string {
	return map[string][]string{
		ruleRawColor: {
			"inputs/colorutil.go", // swatch-cursor tones + transparency checkerboard
			// Command-line shot and diagnostic harnesses are tools, not UI code:
			// they paint test imagery (heatmap overlays, screenshot surface
			// fills and ghost tints) whose colours are deliberately fixed for
			// visual comparison, not themeable app chrome.
			"cmd/dnd-region-shots/main.go",  // drop-region heatmap overlay palette
			"cmd/widget-shots/dnd_shots.go", // 50% white drag-ghost tint for the screenshot
			"cmd/widget-shots/main.go",      // screenshot surface fill fallback before a theme installs
		},
		ruleHandDrawing: {
			// The designer canvas is a legitimate compositor — it blits the
			// document being edited; it is not a widget repainting itself.
			"widgets/canvas.go",
			// Pre-existing direct drawing in a garnish page. MIGRATE: lift
			// the affordance into a glimmer widget when it is generic;
			// domain-specific painting may stay as a garnish widget.
			"pages/theme_panel.go",
			// Thumbnail renderer: legitimate offscreen compositor — fills the
			// letterbox background then draws the materialised page to a CPU
			// surface; it is not a widget repainting itself. Exempted
			// 2026-11-27 when the scan widened to app/ UI packages.
			"app/pagedesign/thumb.go",
			// Command-line screenshot/diagnostic harnesses draw their test
			// imagery offscreen: heatmap overlays over a rendered canvas, a
			// CPU page rasterizer's output image, and widget-shot surface fills
			// and ghost compositing. They are tools, not widget UI code.
			"cmd/dnd-region-shots/main.go",
			"cmd/page-render/main.go",
			"cmd/widget-shots/dnd_shots.go",
			"cmd/widget-shots/main.go",
		},
		// The drop-region heatmap harness draws its diagnostic rounded outline
		// with a fixed pixel radius (not UI geometry); a tool, not UI code.
		ruleMagicGeometry: {
			"cmd/dnd-region-shots/main.go",
		},
		// custom-spacing's old render.Box entries were fixed by the 2026-08-01
		// conformance-fixes merge, and *.glimmer.go files are now skipped by
		// the rule itself (generated — fix gowrite, not its output). The
		// layout-gap entries below are the pre-existing backlog surfaced when
		// the rule widened to layout constructor gaps and Style.BorderWidth.
		// (magic-geometry's tree.go entry was burnt down by the Plan 137
		// styling-rules pass, so that rule carries no exemptions.)
		ruleCustomSpacing: defaultCustomSpacingExemptions(),
		RuleCatalogDrift: {
			// Stage displays a widget tree the caller hands it at a size the
			// caller chooses — it has no meaning without both, so a palette
			// entry would drop an empty box on the canvas. It is composed in
			// code (the bug-shot embed), not authored in the designer.
			"inputs/stage.go",
		},
		ruleChildrenDraw: {
			// BaseNode is an editor document-tree node, not a BaseWidget-derived
			// widget — its Children() is the document model, rendered by the
			// editor's own pass, so the no-Draw() rule does not apply.
			"editors/node.go",
		},
		ruleLiteralShapeRole: {
			// Editor embed cards are painted by the document pass, not from a
			// widget, so there is no w.Shape() to resolve the role from: the
			// card's outline and its focus ring are fixed-role decorations.
			// MIGRATE: give the card a shape role (or a widget) and burn this
			// entry down.
			"editors/embed_card.go",
		},
		ruleRedundantChrome: {
			// The shared menu paper: rounded surface with vertical-only
			// padding wrapping full-bleed row highlights. The paper is
			// load-bearing (elevation shadow + surface separation), so
			// deletion is wrong; the proper fix is a menu-row geometry
			// rework (inset rows, radius-matched highlights) across
			// dropdown/popover/menu. MIGRATE: lift that rework out of the
			// backlog and burn this entry down with it.
			"inputs/dropdown.go",
		},
		// Keyed by widget Name (runtime check). These have no intrinsic min —
		// they are flexible spacers, pure layout primitives sized entirely by
		// their content, transient overlays positioned by the system, thin
		// dividers, or content-sized placeholders. Forcing a min on them would
		// break layout flexibility. Everything else with a real intrinsic
		// dimension sets Hints.Min in its constructor instead.
		RuleMinSize: {
			"BaseWidget",                 // the base type, not a widget
			"Spacer",                     // flexible by design
			"Container", "StackedWidget", // pure layout primitives
			"Splitter",           // content-sized layout
			"Backdrop",           // full-bleed scrim
			"OpenFileDialog",     // size to content (set body mins internally)
			"Drawer", "DockArea", // overlay/dock panels
			"Separator",   // divider — intentionally thin
			"ProgressBar", // 4dp track that stretches to fill — thin by design
			"Skeleton",    // loading placeholder, stands in for content
			"Image",       // content-sized (0 with no image)
		},
		// Keyed by widget Name (runtime check). Scroll viewports legitimately
		// lay their (preview-populated) content past their own bounds and clip
		// it at draw time — so a row extending below a short viewport is
		// expected scrolling, not an overflow bug. Cell-level truncation inside
		// a column is a separate concern (a future cell-fit check), not this
		// whole-widget containment walk.
		RuleClipping: {
			"Tree", // NewTable/NewList are *Tree variants, not entries of their own
		},
		// Keyed by widget Name (runtime check). These fill their host's height
		// by design: a full-bleed scrim and a side drawer spanning its host.
		// A host that wants any other widget to fill gives it a vertical
		// stretch weight instead of the widget claiming the offered height.
		RuleClaimsHeight: {
			"Backdrop", // full-bleed scrim fills its host's height by design
			"Drawer",   // side drawer spans its host's height by design
		},
	}
}
