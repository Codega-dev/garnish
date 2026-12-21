package pages

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/garnishemit"
	"github.com/ricochet2200/glimmer/theme"
)

// CreateNewProject scaffolds a new garnish project at the given directory path.
// It creates the canonical folder structure (pages/, widgets/, cards/, app/,
// docs/, configs/), seeds it with a runnable main.go and main_widget pair,
// and an empty project.go.
// The result is a fully functional project that can be opened in garnish or run
// standalone with `go run ./cmd/myproject`.
//
// The scaffold defaults to the side-rail shell; use CreateNewProjectWithShell
// to pick the top-level layout.
//
// If the directory already exists, an error is returned.
// If creation fails partway through, the partial directory is left on disk.
func CreateNewProject(projectPath string) error {
	return CreateNewProjectWithOptions(projectPath, ProjectOptions{Kind: ProjectKindGUIOnly})
}

// CreateNewProjectWithShell scaffolds like CreateNewProject, but the
// main_widget root is an inputs.AppShell wearing the given variant. The
// page set is identical across variants — swapping the variant later
// re-skins the app without touching page code.
func CreateNewProjectWithShell(projectPath, variant string) error {
	return CreateNewProjectWithOptions(projectPath, ProjectOptions{Shell: variant, Kind: ProjectKindGUIOnly})
}

// ProjectOptions carries the New Project wizard choices into the scaffold:
// which AppShell variant the root wears (Shell), which use case (Kind, one
// of the ProjectKind* constants), the server URL for
// ProjectKindExistingServer, the theme snapshot from the wizard's Theme
// step (Theme + HasTheme), and the core omni plugins checked on the
// Plugins step.
type ProjectOptions struct {
	Shell     string
	Kind      int
	ServerURL string
	Theme     theme.Tokens
	HasTheme  bool
	Plugins   []string
}

// CreateNewProjectWithOptions scaffolds like CreateNewProject, honoring the
// wizard's choices: the shell kind drives the main_widget layout (extended
// with one page per selected plugin); GUI-on-existing-server additionally
// records the server URL in configs/server.json so widgets bind to its
// tables from the first screen; the theme snapshot is persisted to
// configs/theme.json with a generated pages/project_theme.go applier wired
// into main.go; each selected plugin gets a page stub plus an entry in
// configs/plugins.json. Live schema import is best-effort and happens on
// project open, not here.
func CreateNewProjectWithOptions(projectPath string, opts ProjectOptions) error {
	// Create root directory
	if err := os.Mkdir(projectPath, 0755); err != nil {
		return fmt.Errorf("create project directory: %w", err)
	}

	// Create subdirectories: pages are routed full views (dialogs
	// included), widgets are domain widgets with their own painting
	// (non-trivial Draw), cards are pure-composition repeatable units.
	dirs := []string{
		"pages", "widgets", "cards", "app", "docs", "configs", "plugins",
	}
	for _, dir := range dirs {
		dirPath := filepath.Join(projectPath, dir)
		if err := os.Mkdir(dirPath, 0755); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
		}
	}

	// Document the plugins convention as a knowledge-base page: one
	// directory per resident plugin, each a self-contained unit (source
	// plus its own glimmer files, so a plugin's faces ship with its logic
	// and the designer loads them from here via the cards/ and pages/
	// folders).
	if err := os.MkdirAll(filepath.Join(projectPath, "docs", "kb"), 0755); err != nil {
		return fmt.Errorf("create docs/kb directory: %w", err)
	}
	if err := os.WriteFile(filepath.Join(projectPath, "docs", "kb", "plugins.md"), []byte(pluginsKbPage), 0644); err != nil {
		return fmt.Errorf("write plugins knowledge page: %w", err)
	}

	// Seed the project's derived-column registry: the convention plus a
	// worked example the dialog offers from the first open. Authors add
	// computations beside it; the registry lists them with no dialog code.
	if err := os.MkdirAll(filepath.Join(projectPath, "app", "computed"), 0755); err != nil {
		return fmt.Errorf("create app/computed directory: %w", err)
	}
	if err := os.WriteFile(filepath.Join(projectPath, "app", "computed", "computed.go"), []byte(computedStub), 0644); err != nil {
		return fmt.Errorf("write computed registry stub: %w", err)
	}

	// Seed the project's own knowledge base: a landing page plus a
	// requirements page. docs/kb is where the project's documentation
	// and requirements live; the index names the project so the folder
	// reads as this project's from the first open.
	if err := os.WriteFile(filepath.Join(projectPath, "docs", "kb", "index.md"), []byte(fmt.Sprintf(projectKbIndex, filepath.Base(projectPath))), 0644); err != nil {
		return fmt.Errorf("write knowledge base index: %w", err)
	}
	if err := os.WriteFile(filepath.Join(projectPath, "docs", "kb", "requirements.md"), []byte(requirementsKbPage), 0644); err != nil {
		return fmt.Errorf("write requirements page: %w", err)
	}

	// Create cmd/<projectname>/main.go
	projectName := filepath.Base(projectPath)
	cmdDir := filepath.Join(projectPath, "cmd", projectName)
	if err := os.MkdirAll(cmdDir, 0755); err != nil {
		return fmt.Errorf("create cmd directory: %w", err)
	}

	// Create cmd/<projectname>/main.go below, after the theme choice is
	// known (the main source applies the project theme when captured).

	// Create an empty project model file (project.go)
	doc := models.New()
	bytes, err := garnishemit.EmitDocument(doc, "main")
	if err != nil {
		return fmt.Errorf("emit empty project: %w", err)
	}
	projectGoPath := filepath.Join(projectPath, "project.go")
	if err := os.WriteFile(projectGoPath, bytes, 0644); err != nil {
		return fmt.Errorf("write project.go: %w", err)
	}

	// Create pages/main_widget.go (the widget implementation)
	mainWidgetGoPath := filepath.Join(projectPath, "pages", "main_widget.go")
	if err := os.WriteFile(mainWidgetGoPath, []byte(newProjectMainWidgetGo), 0644); err != nil {
		return fmt.Errorf("write main_widget.go: %w", err)
	}

	// Create pages/project_window.go (the generated window loader behind
	// pages.ProjectWindow, which main.go reads for the window size the
	// designer picked).
	windowGoPath := filepath.Join(projectPath, "pages", "project_window.go")
	if err := os.WriteFile(windowGoPath, []byte(newProjectWindowGo), 0644); err != nil {
		return fmt.Errorf("write project_window.go: %w", err)
	}

	// Create pages/main_widget.glimmer.go (the UI design, extended with one
	// page per selected plugin)
	plugins := sanitizePlugins(opts.Plugins)
	mainWidgetGlimmerPath := filepath.Join(projectPath, "pages", "main_widget.glimmer.go")
	if err := os.WriteFile(mainWidgetGlimmerPath, []byte(shellGlimmerTemplate(models.NormalizeMainWidgetLayout(opts.Shell), plugins)), 0644); err != nil {
		return fmt.Errorf("write main_widget.glimmer.go: %w", err)
	}

	// Write the project marker the opener resolves the entry page from.
	// The name is display-ready (capitalized at the source): window
	// titles and startup hints read it verbatim.
	if err := WriteProjectMarker(projectPath, displayNameForBase(filepath.Base(projectPath)), "pages/main_widget.glimmer.go"); err != nil {
		return fmt.Errorf("write project marker: %w", err)
	}

	// Create one page stub per selected plugin.
	for _, slug := range plugins {
		stubPath := filepath.Join(projectPath, "pages", "plugin_"+pluginFileSlug(slug)+".go")
		if err := os.WriteFile(stubPath, []byte(pluginPageStub(slug)), 0644); err != nil {
			return fmt.Errorf("write %s: %w", stubPath, err)
		}
	}
	if len(plugins) > 0 {
		manifest, err := json.MarshalIndent(map[string]any{"plugins": plugins}, "", "  ")
		if err != nil {
			return fmt.Errorf("encode plugins manifest: %w", err)
		}
		if err := os.WriteFile(filepath.Join(projectPath, "configs", "plugins.json"), append(manifest, '\n'), 0644); err != nil {
			return fmt.Errorf("write plugins.json: %w", err)
		}
	}

	// Record the existing-server URL so widgets bind to its tables from the
	// first screen. Other kinds get no binding and keep the live global
	// fallback; `omni project-server init` provisions a dev server later
	// (writing server.json when unbound).
	if opts.Kind == ProjectKindExistingServer {
		url := strings.TrimSpace(opts.ServerURL)
		if url == "" {
			return fmt.Errorf("existing-server project needs a server URL")
		}
		raw, err := json.MarshalIndent(map[string]string{"serverURL": url}, "", "  ")
		if err != nil {
			return fmt.Errorf("encode server config: %w", err)
		}
		if err := os.WriteFile(filepath.Join(projectPath, "configs", "server.json"), append(raw, '\n'), 0644); err != nil {
			return fmt.Errorf("write server.json: %w", err)
		}
	}

	// Persist the Theme-step snapshot and generate its applier, wired into
	// main.go below.
	if opts.HasTheme {
		raw, err := json.MarshalIndent(opts.Theme, "", "  ")
		if err != nil {
			return fmt.Errorf("encode theme: %w", err)
		}
		if err := os.WriteFile(filepath.Join(projectPath, "configs", "theme.json"), append(raw, '\n'), 0644); err != nil {
			return fmt.Errorf("write theme.json: %w", err)
		}
		themeGoPath := filepath.Join(projectPath, "pages", "project_theme.go")
		if err := os.WriteFile(themeGoPath, []byte(newProjectThemeGo), 0644); err != nil {
			return fmt.Errorf("write project_theme.go: %w", err)
		}
	}

	// Create cmd/<projectname>/main.go, applying the project theme when the
	// wizard captured one. The window title is the project name, so every
	// role GUI tells itself apart on the taskbar.
	mainGoPath := filepath.Join(cmdDir, "main.go")
	mainGoSrc := strings.Replace(newProjectMainGo,
		"ebiten.SetWindowSize(restoredW, restoredH)",
		"ebiten.SetWindowSize(restoredW, restoredH)\n\tebiten.SetWindowTitle("+strconv.Quote(projectName)+")",
		1)
	if opts.HasTheme {
		mainGoSrc = strings.Replace(mainGoSrc,
			"// Create the main widget\n\tmainWidget := pages.NewMainWidget()",
			"// Apply the theme picked in the New Project wizard.\n\tpages.ApplyProjectTheme()\n\n\t// Create the main widget\n\tmainWidget := pages.NewMainWidget()",
			1)
	}
	if err := os.WriteFile(mainGoPath, []byte(mainGoSrc), 0644); err != nil {
		return fmt.Errorf("write main.go: %w", err)
	}

	// Create README.md
	readmePath := filepath.Join(projectPath, "README.md")
	if err := os.WriteFile(readmePath, []byte(newProjectReadme), 0644); err != nil {
		return fmt.Errorf("write README.md: %w", err)
	}

	// Create .gitignore
	gitignorePath := filepath.Join(projectPath, ".gitignore")
	if err := os.WriteFile(gitignorePath, []byte(newProjectGitignore), 0644); err != nil {
		return fmt.Errorf("write .gitignore: %w", err)
	}

	return nil
}

const newProjectMainGo = `package main

import (
	"log"
	"math"

	"github.com/ricochet2200/glimmer/mainwindow"
	"github.com/hajimehoshi/ebiten/v2"

	"pages"
)

type game struct {
	mw *mainwindow.MainWindow
}

func (g *game) Update() error {
	g.mw.UpdateRoot()
	return nil
}

func (g *game) Draw(s *ebiten.Image) {
	g.mw.DrawRoot(s)
}

func (g *game) Layout(outsideW, outsideH int) (int, int) {
	return outsideW, outsideH
}

func (g *game) LayoutF(outsideW, outsideH float64) (float64, float64) {
	ds := ebiten.Monitor().DeviceScaleFactor()
	if ds <= 0 {
		ds = 1
	}
	physW, physH := outsideW*ds, outsideH*ds
	g.mw.MeasureAndLayout(int(math.Round(physW)), int(math.Round(physH)))
	return physW, physH
}

func main() {
	// Create the main widget
	mainWidget := pages.NewMainWidget()

	// Wrap it in a MainWindow and run
	mw := mainwindow.NewMainWindow(mainWidget)
	// Restore the window size the designer picked (configs/window.json) —
	// a 1024x768 window when no choice was saved yet.
	restoredW, restoredH, windowFullscreen := pages.ProjectWindow()
	mw.MeasureAndLayout(restoredW, restoredH)
	ebiten.SetWindowSize(restoredW, restoredH)
	if windowFullscreen {
		ebiten.SetFullscreen(true)
	}
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	g := &game{mw: mw}
	if err := ebiten.RunGame(g); err != nil {
		log.Fatal(err)
	}
}
`

const newProjectMainWidgetGo = `package pages

import (
	"github.com/ricochet2200/glimmer/core"
)

// MainWidget is the root widget for the application.
type MainWidget struct {
	*core.BaseWidget
}

// NewMainWidget creates and returns a new MainWidget.
func NewMainWidget() *MainWidget {
	mw := &MainWidget{BaseWidget: core.NewBaseWidget("main")}
	mw.Build()
	return mw
}

// Build constructs the widget tree. This method is called by the glimmer
// designer and should not be edited manually — all layout changes go in
// main_widget.glimmer.go instead.
func (m *MainWidget) Build() {
	// Placeholder: the real layout lives in main_widget.glimmer.go's Build method.
	// For now, just add a simple welcome message.
	m.AddChild(inputs.Vertical(
		inputs.Label("Welcome to your new project"),
	))
}
`

// shellGlimmerTemplate returns the main_widget.glimmer.go source for the
// given AppShell variant, extended with one page per selected plugin. Every
// variant hosts the same pages (Home, Settings, plus plugins) — the root is
// inputs.NewAppShell("main-shell") with the picked variant applied
// (catalog.ApplyVariant(shell, "AppShell", <name>)) — so swapping the
// variant re-skins the app without touching page code.
func shellGlimmerTemplate(variant string, plugins []string) string {
	var b strings.Builder
	b.WriteString(`// main_widget.glimmer.go — the UI layout for the main page.
// Authored in the designer. The Build() method below is called by the
// garnish generator and should not be edited by hand.

package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// Build installs the app shell: a navigation chrome around the app's
// pages, one shown at a time. The chrome is the ` + variant + ` variant
// of glimmer's AppShell; to re-skin, change the variant
// catalog.ApplyVariant is called with — the pages stay the same.
func (m *MainWidget) Build() {
	m.SetLayout(layout.NewVerticalLayout(0))
	alert := inputs.NewNotificationList("main-alert")
	catalog.ApplyVariant(alert, "NotificationList", "Stack")
	alert.MaxVisible = 1
	alert.Open = false
	m.AddChild(alert)
	shell := inputs.NewAppShell("main-shell")
	catalog.ApplyVariant(shell, "AppShell", ` + strconv.Quote(variant) + `)
	shell.SetStretch(1, 1)
	home := inputs.NewContainer("home-page")
	home.SetLayout(layout.NewVerticalLayout(8))
	homeLabel := inputs.NewLabel("home-page-label", "Welcome to your new project")
	home.AddChild(homeLabel)
	shell.AddPage("Home", "home", home)
	settings := inputs.NewContainer("settings-page")
	settings.SetLayout(layout.NewVerticalLayout(8))
	settingsLabel := inputs.NewLabel("settings-page-label", "Edit pages/main_widget.glimmer.go to design your UI")
	settings.AddChild(settingsLabel)
	shell.AddPage("Settings", "settings", settings)
	m.AddChild(shell)
}
`)
	src := b.String()
	if len(plugins) > 0 {
		var pages strings.Builder
		for _, slug := range plugins {
			// goread requires AddPage's page as a bare identifier, so bind
			// the constructor first — an inline New…() call is rejected.
			varName := "plugin" + strings.ReplaceAll(pluginExport(slug), " ", "")
			fmt.Fprintf(&pages, "\t%s := New%s()\n\tshell.AddPage(%q, \"extension\", %s)\n", varName, pluginType(slug), pluginTitle(slug), varName)
		}
		anchor := "\tshell.AddPage(\"Settings\", \"settings\", settings)\n"
		src = strings.Replace(src, anchor, anchor+pages.String(), 1)
	}
	return src
}

// sanitizePlugins trims, drops empties and duplicates, and keeps wizard
// order for the scaffold.
func sanitizePlugins(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range in {
		slug := strings.TrimSpace(p)
		if slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true
		out = append(out, slug)
	}
	return out
}

// pluginExport turns a slug ("hello-world") into joined title case
// ("HelloWorld") for Go identifiers.
func pluginExport(slug string) string {
	parts := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]))
		b.WriteString(p[1:])
	}
	if b.Len() == 0 {
		return "Plugin"
	}
	return b.String()
}

// pluginTitle turns a slug ("hello-world") into a nav title ("Hello World").
func pluginTitle(slug string) string {
	parts := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' })
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	if len(parts) == 0 {
		return slug
	}
	return strings.Join(parts, " ")
}

// pluginType returns the page widget type for a plugin slug.
func pluginType(slug string) string {
	return "Plugin" + pluginExport(slug) + "Page"
}

// pluginFileSlug returns the filename fragment for a plugin slug.
func pluginFileSlug(slug string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(slug)), "-", "_")
}

// pluginPageStub returns the page stub source for one omni plugin: a page
// carrying the plugin's name with a TODO for its client wiring.
func pluginPageStub(slug string) string {
	typ := pluginType(slug)
	title := pluginTitle(slug)
	return `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// ` + typ + ` is the ` + slug + ` omni plugin page, generated by the New
// Project wizard's Plugins step. TODO: wire its client to configs/plugins.json.
type ` + typ + ` struct {
	*core.BaseWidget
}

// New` + typ + ` creates and returns a new ` + typ + `.
func New` + typ + `() *` + typ + ` {
	p := &` + typ + `{BaseWidget: core.NewBaseWidget("plugin-` + slug + `")}
	p.Build()
	return p
}

// Build lays out the ` + title + ` plugin page.
func (p *` + typ + `) Build() {
	p.SetLayout(layout.NewVerticalLayout(8))
	p.AddChild(inputs.NewLabel("plugin-` + slug + `-title", "` + title + `"))
	p.AddChild(inputs.NewLabel("plugin-` + slug + `-body", "Connect this page to the ` + slug + ` omni plugin."))
}
`
}

// newProjectThemeGo is the generated theme applier: it loads the Theme-step
// snapshot from configs/theme.json and installs it as the live theme before
// the main widget builds, so the picked theme is what the app opens with.
const newProjectThemeGo = `package pages

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// ApplyProjectTheme loads the theme snapshot the New Project wizard wrote to
// configs/theme.json and installs it as the live theme. Missing or invalid
// files are ignored so the app still opens on the default theme.
func ApplyProjectTheme() {
	path := filepath.Join("configs", "theme.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var tokens theme.Tokens
	if err := json.Unmarshal(raw, &tokens); err != nil {
		return
	}
	theme.SetTheme(themes.Build(tokens))
}
`

const newProjectReadme = `# My Project

A garnish project built with Glimmer.

## Running the project

From the project root:

    cd cmd/myproject
    go run main.go

This launches the UI in a window.

## Designing the UI

Open this project in garnish to visually design your UI:

    garnish

Then open ` + "`project.go`" + ` from the file browser.

## Project structure

- **pages/** — Routed full views, dialogs included (each composes widgets,
  cards, and layouts and owns its viewport, fetching, and commands)
- **widgets/** — Domain widgets with their own painting (non-trivial Draw)
- **cards/** — Pure-composition repeatable units (row templates stamped in
  trees, boards, graphs, and radios — the card itself, never its host layout)
- **app/** — Application logic (models, operations, etc.)
- **docs/** — Documentation
- **configs/** — Configuration files
- **plugins/** — Resident plugins, one directory each (see plugins/README.md)
- **project.go** — The domain model (tables, references) — edit this in garnish
`

const pluginsKbPage = `# Plugins

This project hosts resident plugins — one directory per plugin under
plugins/. Each plugin is a self-contained unit: its source plus its own
glimmer files, so a plugin's faces ship with its logic instead of
drifting across the project. This page is the contract both sides rely
on; keep it current when the layout changes.

Why faces live with plugins: installing a plugin installs its UI, and
removing it removes the UI with nothing to hide or feature-flag. The
shell never names a plugin's columns — it renders what the plugin
serves, and degrades to a note for anything unknown.

How serving works: the designer loads a plugin's card and page files
straight from its cards/ and pages/ folders (edit the file, refresh the
view — no rebuild). Anywhere without a filesystem, the live plugin
serves the same bytes over its views.describe handler, including
per-state variant faces. Card and page files carry
` + "`//go:build ignore`" + ` so headless plugin binaries never compile
them — they are configuration, parsed and never executed.

Plugin shape: at most one page (read and placed by the main widget),
any number of cards, no widgets — plugins compose catalog widgets
only and never paint their own.

What it costs: an uninstalled plugin contributes nothing — no cards, no
pages, no nav entries, no bytes at runtime. The widget toolkit itself is
the only shared payload, and every screen needs it anyway.
`

// computedStub seeds the new project's derived-column registry: the
// convention plus one worked example, byte-identical to what the dialog
// offers from the first open. Authors add computations beside it.
const computedStub = `// Package computed is this project's derived-column registry: named
// batch resolvers the Configure Data dialog offers beside plain columns,
// each feeding a glimmer ComputedCache.
//
// A new computation means one Entry: a name the dialog shows, a doc
// string the dialog shows beside it, and a Resolve func taking row keys
// to display strings in ONE call (batching is mandatory — per-row calls
// would N+1 every table). Pure display logic lives here; domain math
// lives behind whatever service Resolve calls. Register in init, the
// same way the host registers its widgets.
//
// **invariant:** Resolve never blocks on UI state; unknown keys resolve
// to "" rather than erroring the batch.
package computed

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/ricochet2200/glimmer/data"
)

// Entry is one named computation. Resolve is a glimmer BatchFunc, so
// an entry plugs straight into a data.ComputedCache with no adapter.
type Entry struct {
	// Name is the dialog key, e.g. "upper".
	Name string
	// Doc is the one-line dialog help, e.g. "Uppercase title (example)".
	Doc string
	// Resolve maps row keys to display strings in one call.
	Resolve data.BatchFunc[string, string]
}

var (
	mu       sync.Mutex
	registry = map[string]Entry{}
)

// Register publishes an Entry; a duplicate name keeps the first, so
// init order across files never decides silently.
func Register(e Entry) {
	if strings.TrimSpace(e.Name) == "" || e.Resolve == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if _, seen := registry[e.Name]; !seen {
		registry[e.Name] = e
	}
}

// List returns the registry in name order — the dialog offering.
func List() []Entry {
	mu.Lock()
	defer mu.Unlock()
	out := make([]Entry, 0, len(registry))
	for _, e := range registry {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func init() {
	// upper is the worked example: pure, synchronous-looking, no
	// dependencies. Delete it once the first real computation lands.
	Register(Entry{
		Name: "upper",
		Doc:  "Uppercase text (worked example — delete me)",
		Resolve: func(ctx context.Context, keys []string) (map[string]string, error) {
			out := make(map[string]string, len(keys))
			for _, k := range keys {
				out[k] = strings.ToUpper(k)
			}
			return out, nil
		},
	})
}
`

const projectKbIndex = `# %s knowledge base

This folder is this project's documentation and requirements. Start
here; follow the pages below as they grow.

- [Requirements](requirements.md) — what the project must do, in
  checkbox form so progress reads at a glance.
- [Plugins](plugins.md) — the resident-plugin convention: one
  directory per plugin under plugins/, faces beside source.

Once the project has an omni server, the durable requirements move to
its ticket trees and this page tracks the decision; until then the
checkboxes here are the record.
`

const requirementsKbPage = `# Requirements

What this project must do. Keep each requirement a checkbox so progress
reads at a glance; promote durable ones to the project's omni ticket
trees once a server is bound (see configs/server.json), and strike them
here with a pointer to the ticket.

- [ ] Describe the first requirement.
- [ ] Describe the second requirement.

## Open questions

- What is still undecided?
`

const newProjectGitignore = `.DS_Store
*.swp
*.tmp
# Local dev-server binding written by omni project-server init —
# machine-local, never committed: PORT and DATABASE_URL in the ini overlay,
# secrets (PGPASSWORD, storage keys) in .env.
configs/*.local.ini
.env
`
