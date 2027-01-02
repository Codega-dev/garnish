package pages

import (
	"go/parser"
	"go/token"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/glimmervariantsrc"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/datasetio"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/notify"
	"example.com/garnish/app/projectfuncs"
	"example.com/garnish/app/projectmethods"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/app/tickets"
	"example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/canvas"
	glimcat "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Wire fills the designer page's slots and wires runtime behaviour:
// file explorer, canvas tabs, palette, inspector, signal connector.
// The slots' cards are declared in designer.glimmer.go; Wire finds and
// configures them.
//
// Cross-page events (active-doc change, shell notes,
// raise-me-in-the-nav-rail) are exposed as publishers — callers subscribe
// via SubscribeActiveDocChanged / SubscribeNotified /
// SubscribeRaiseRequested instead of injecting callbacks. registry is the
// shared catalog for widget construction.
func (d *Designer) Wire(registry *catalog.Registry) {
	d.registry = registry

	mustWidget := func(id string) core.Widget {
		w := core.FindByID(d, id)
		if w == nil {
			panic("canvas page missing slot \"" + id + "\"")
		}
		return w
	}
	d.populateExplorer(
		mustWidget("explorer-slot"),
		mustWidget("file-explorer").(*files.FileExplorer),
	)
	d.populateSideTabs()
	d.populateCanvasTabs(mustWidget("canvas-slot"))
	d.populatePalette(mustWidget("palette-slot"))
	d.populateInspector(mustWidget("inspector-slot"))
	d.populateConnector(mustWidget("connector-slot"))
	d.populateVariants(mustWidget("variants-slot"))
	// Optional banner for canvas-file open failures (added in designer.glimmer.go
	// as "Alert1"). Hidden until an open fails; surfaced from OpenCanvasTab.
	if a, ok := core.FindByID(d, "Alert1").(*inputs.NotificationList); ok {
		d.openAlert = a
		d.openAlert.Hide()
	}
	// The side panel's strip overflows automatically on every TabView shape
	// (wheel + edge chevrons whenever headers exceed the grant), so neither
	// the file nor this wiring pins a variant — the canvas, pagecheck, and
	// the live app all read the same five tabs.
}

// populateExplorer fills the canvas page's file browser.
func (d *Designer) populateExplorer(slot core.Widget, fe *files.FileExplorer) {
	tok := theme.Active().Tokens
	bg := tok.SurfaceDim
	slot.SetStyle(&render.Style{
		BackgroundColor: &bg,
		Padding:         render.Box{Left: tok.Space(2), Top: tok.Space(2), Right: tok.Space(2), Bottom: tok.Space(2)},
	})
	root, err := os.Getwd()
	if err != nil {
		root = "."
	}
	if inBrowser() {
		root = "" // there is nothing to see until a project of the server is open
		fe.SetVisible(false)
	}
	// The launch checkout keeps full workspace roots on every return;
	// SetProjectRoot compares switches against it.
	d.homeRoot = root
	fe.ReadDir = readGlimmerOnly
	fe.SubscribeOpenFile(func(e files.FileEntry) {
		if !e.IsDir {
			if _, ok := tickets.ViewFileKind(e.Name); ok {
				// Card/page files open as normal editable canvas
				// tabs — same Build + Data surface as pages.
				d.OpenCanvasTab(e.Path)
				return
			}
		}
		d.OpenCanvasTab(e.Path)
	})
	wireExplorerMutations(fe, "untitled"+docExt, d.mayChange)
	// Explorer renames flow into open canvas tabs through the FileRenamed
	// signal (see handleExplorerFileRenamed): without this a renamed file
	// leaves its tab pointing at the old path under the old label.
	d.explorer = fe
	fe.SubscribeFileRenamed(d.handleExplorerFileRenamed)
	// New File opens the starting-point picker rather than a bare name
	// prompt: the picker asks for the name too, and creating a page is a
	// choice about what the page IS, not just what it is called. The
	// OnNewFile hook below still runs for everything the picker does not
	// handle (a plain file typed into the prompt, or a scripted create).
	fe.OnNewFileRequested = func(parentDir string) bool {
		d.showNewPageDialog(parentDir,
			func(n notify.Note) { d.statusChanged.Publish(n) },
			func(string) { fe.RefreshDir(parentDir) })
		return true
	}
	fe.OnNewFile = func(parentDir, name string) error {
		fullPath := filepath.Join(parentDir, name)
		if err := d.mayChange(fullPath); err != nil {
			return err
		}
		if !strings.HasSuffix(name, docExt) {
			f, err := os.Create(fullPath)
			if err != nil {
				return err
			}
			return f.Close()
		}
		return gowrite.Save(fullPath, models.New(), d.registry)
	}
	if root != "" {
		fe.SetRoots(explorerRoots(root, appsettings.Load().ViewDirs))
	}
}

// mayChange is mayWrite for the explorer, which does not show why a change was refused.
func (d *Designer) mayChange(path string) error {
	err := d.mayWrite(path)
	if err != nil {
		d.statusChanged.Publish(notify.Note{Topic: "explorer", Kind: notify.Error, Text: "Not changed: " + err.Error() + "."})
	}
	return err
}

// glimmerExplorerRoot resolves the glimmer subtree shown as the "glimmer"
// explorer root in dev mode: the checkout root, where the widget packages
// live, so the tree opens directly onto files/, inputs/, … instead of
// stacking anything above them. It returns the display path and the module
// root (for project-containment checks); ok is false only when the checkout
// can't be located. A legacy glimmer/ package directory is preferred when
// present; otherwise the module root itself is the package tree.
func glimmerExplorerRoot() (pkgDir, moduleDir string, ok bool) {
	gr, err := glimmervariantsrc.GlimmerRoot()
	if err != nil {
		return "", "", false
	}
	moduleDir = filepath.Clean(filepath.FromSlash(gr))
	pkgDir = filepath.Join(moduleDir, "glimmer")
	if st, err := os.Stat(pkgDir); err != nil || !st.IsDir() {
		pkgDir = moduleDir
	}
	return pkgDir, moduleDir, true
}

// isGlimmerModuleFile reports whether path sits inside the local glimmer
// checkout: the one tree whose saved bindings would import garnish models
// into glimmer (an import cycle — gowrite.Save refuses them), so data stays
// code-owned there. False when the checkout can't be located or path is
// empty.
func isGlimmerModuleFile(path string) bool {
	if path == "" {
		return false
	}
	gr, err := glimmervariantsrc.GlimmerRoot()
	if err != nil {
		return false
	}
	root := filepath.Clean(filepath.FromSlash(gr))
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	abs = filepath.Clean(abs)
	return abs == root || strings.HasPrefix(abs, root+string(filepath.Separator))
}

// explorerRoots lists the file trees the explorer shows: the project
// working directory, every plugin view folder that exists on disk
// (labelled by plugin name), plus — in dev mode
// (cards.DevEditGlimmerVariants) — the local glimmer checkout, so its
// .glimmer.go files are browsable and openable on
// the canvas alongside the project. It relies on the FileExplorer's multi-root support rather
// than a per-explorer ReadDir hack. The glimmer root is dropped when it
// can't be located, is the project root / already inside it, or has no
// .glimmer.go files.
func explorerRoots(projectRoot string, viewDirs map[string]string) []files.Root {
	roots := []files.Root{
		{Path: projectRoot, Label: projectName(projectRoot)},
	}
	seen := map[string]bool{filepath.Clean(projectRoot): true}
	addRoot := func(path, label string) {
		clean := filepath.Clean(path)
		if seen[clean] {
			return
		}
		seen[clean] = true
		roots = append(roots, files.Root{Path: path, Label: label})
	}
	plugins := make([]string, 0, len(viewDirs))
	for plugin := range viewDirs {
		plugins = append(plugins, plugin)
	}
	sort.Strings(plugins)
	for _, plugin := range plugins {
		dir := viewDirs[plugin]
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		addRoot(dir, plugin)
	}
	// Sibling plugin checkouts (../omni/plugins/*, ../mci) appear
	// automatically, so a fresh install browses plugin glimmer files
	// with no settings.json edit. Configured ViewDirs win: a
	// discovered plugin already listed (by name or path) is skipped, as
	// is a folder inside the project root (already visible in its tree)
	// or one holding no glimmer files.
	discovered := discoverPluginViewDirs(projectRoot)
	auto := make([]string, 0, len(discovered))
	for plugin := range discovered {
		if _, ok := viewDirs[plugin]; ok {
			continue
		}
		auto = append(auto, plugin)
	}
	sort.Strings(auto)
	rootClean := filepath.Clean(projectRoot)
	for _, plugin := range auto {
		dir := discovered[plugin]
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		clean := filepath.Clean(dir)
		if clean == rootClean ||
			strings.HasPrefix(clean, rootClean+string(filepath.Separator)) ||
			!dirHasGlimmerFile(dir) {
			continue
		}
		addRoot(dir, plugin)
	}
	if !cards.DevEditGlimmerVariants {
		return roots
	}
	pkgDir, moduleDir, ok := glimmerExplorerRoot()
	if !ok {
		return roots
	}
	rootClean = filepath.Clean(projectRoot)
	if moduleDir == rootClean ||
		strings.HasPrefix(moduleDir, rootClean+string(filepath.Separator)) ||
		pkgDir == rootClean ||
		!dirHasGlimmerFile(pkgDir) {
		return roots
	}
	return append(roots, files.Root{Path: pkgDir, Label: "glimmer"})
}

// discoverPluginViewDirs names the sibling plugin view folders to list
// alongside the configured ViewDirs: each omni plugin's view root plus
// mci's, keyed by plugin name. A view root is the plugin directory
// itself once it holds cards/ or pages/. It is a variable so tests
// substitute fixture directories for the sibling scan.
var discoverPluginViewDirs = func(projectRoot string) map[string]string {
	return defaultDiscoverPluginViewDirs(projectRoot)
}

// defaultDiscoverPluginViewDirs scans the checkouts beside the project:
// <base>/omni/plugins/* and <base>/mci, where base is the
// parent of the project root plus — when `go list` resolves it — the
// parent of the omni module checkout (which finds the siblings even when
// the open project lives elsewhere). Candidates that don't exist are
// skipped here; glimmer-content and inside-project guards live in
// explorerRoots so both configured and discovered folders read the same.
func defaultDiscoverPluginViewDirs(projectRoot string) map[string]string {
	bases := []string{}
	seenBase := map[string]bool{}
	addBase := func(b string) {
		if b == "" || seenBase[b] {
			return
		}
		seenBase[b] = true
		bases = append(bases, b)
	}
	if abs, err := filepath.Abs(projectRoot); err == nil {
		addBase(filepath.Dir(abs))
	} else {
		addBase(filepath.Dir(projectRoot))
	}
	if omniDir, err := goListModuleDir("example.com/omni"); err == nil && omniDir != "" {
		addBase(filepath.Dir(omniDir))
	}
	out := map[string]string{}
	for _, base := range bases {
		if entries, err := os.ReadDir(filepath.Join(base, "omni", "plugins")); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				pluginRoot := filepath.Join(base, "omni", "plugins", e.Name())
				dir, ok := viewRoot(pluginRoot)
				if !ok {
					continue
				}
				if _, ok := out[e.Name()]; !ok {
					out[e.Name()] = dir
				}
			}
		}
		if dir, ok := viewRoot(filepath.Join(base, "mci")); ok {
			if _, ok := out["mci"]; !ok {
				out["mci"] = dir
			}
		}
	}
	return out
}

// viewRoot resolves a plugin directory to its view root: the directory
// itself once it holds cards/ or pages/. ok is false when neither
// exists — plugins ship views as cards/ and pages/ only.
func viewRoot(pluginRoot string) (dir string, ok bool) {
	if isDir(pluginRoot) && (isDir(filepath.Join(pluginRoot, "cards")) ||
		isDir(filepath.Join(pluginRoot, "pages"))) {
		return pluginRoot, true
	}
	return "", false
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

var (
	omniDirOnce sync.Once
	omniDirVal  string
	omniDirErr  error
)

// goListModuleDir resolves a module path to its on-disk directory via
// `go list -m`, cached. It relies on a dev environment (`go` on PATH,
// working directory inside the garnish module); any failure returns an
// error so the caller degrades to the project-relative sibling scan.
func goListModuleDir(modulePath string) (string, error) {
	if modulePath == "example.com/omni" {
		omniDirOnce.Do(func() {
			out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", modulePath).Output()
			if err != nil {
				omniDirErr = err
				return
			}
			omniDirVal = strings.TrimSpace(string(out))
		})
		return omniDirVal, omniDirErr
	}
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", modulePath).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// readGlimmerOnly is a ReadDir wrapper that hides every entry except
// .glimmer.go pages and card/page files, and directories that
// transitively contain either.
func readGlimmerOnly(path string) ([]files.FileEntry, error) {
	entries, err := files.DefaultReadDir(path)
	if err != nil {
		return nil, err
	}
	// Sibling directories are checked concurrently; see walkParallelism.
	keep := make([]bool, len(entries))
	var wg sync.WaitGroup
	for i, e := range entries {
		if e.IsDir {
			if skippedExplorerDirs[e.Name] {
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				keep[i] = dirHasGlimmerFile(e.Path)
			}()
			continue
		}
		keep[i] = hasGoExt(e.Name) || isViewFile(e.Name)
	}
	wg.Wait()
	out := entries[:0]
	for i, e := range entries {
		if keep[i] {
			out = append(out, e)
		}
	}
	return out, nil
}

// isViewFile reports whether name is a plugin card/page file: the <kind>
// it renders, for discovery and open routing.
func isViewFile(name string) bool {
	_, ok := tickets.ViewFileKind(name)
	return ok
}

// skippedExplorerDirs names directories the explorer never enters: version
// control metadata and dependency or cache trees can't hold a user's design
// files, and on a slow mount (a /mnt/c checkout under WSL) walking them
// dominated Designer construction. This is the one place they are named.
var skippedExplorerDirs = map[string]bool{
	".git":          true,
	".hg":           true,
	".svn":          true,
	"node_modules":  true,
	"__pycache__":   true,
	".pytest_cache": true,
}

// walkParallelism bounds concurrent directory reads in dirHasGlimmerFile.
// Directory reads on a network or 9p mount are latency-bound, so reading
// many at once is what makes a large unmatched tree cheap.
const walkParallelism = 32

// dirHasGlimmerFile reports whether dir, or any directory beneath it,
// contains at least one *.glimmer.go page or card/page file. Directories in
// skippedExplorerDirs are not entered. Subdirectories are read concurrently
// and the search stops as soon as any match is found.
func dirHasGlimmerFile(dir string) bool {
	var (
		found atomic.Bool
		wg    sync.WaitGroup
		slots = make(chan struct{}, walkParallelism)
		visit func(string)
	)
	visit = func(path string) {
		defer wg.Done()
		if found.Load() {
			return
		}
		slots <- struct{}{}
		entries, err := os.ReadDir(path)
		<-slots
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if hasGoExt(e.Name()) || isViewFile(e.Name()) {
				found.Store(true)
				return
			}
		}
		for _, e := range entries {
			if e.IsDir() && !skippedExplorerDirs[e.Name()] {
				wg.Add(1)
				go visit(filepath.Join(path, e.Name()))
			}
		}
	}
	wg.Add(1)
	visit(dir)
	wg.Wait()
	return found.Load()
}

// stylePaneTitle applies the "title-small" appearance to a pane header label.
func stylePaneTitle(lbl *inputs.Label) {
	tok := theme.Active().Tokens
	fg := tok.OnSurface
	lbl.SetStyle(&render.Style{
		TextColor: &fg,
		Padding:   render.Box{Left: tok.Space(4), Top: tok.Space(3), Right: tok.Space(4), Bottom: tok.Space(2)},
	})
}

// goPackageNameForDir returns the Go package name for dir.
func goPackageNameForDir(dir string) string {
	entries, err := os.ReadDir(dir)
	if err == nil {
		fset := token.NewFileSet()
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.PackageClauseOnly)
			if err == nil && f.Name != nil && f.Name.Name != "" {
				return f.Name.Name
			}
		}
	}
	return filepath.Base(dir)
}

// cellFieldOptions turns a bound table's columns into the field picker's
// options: each column itself, plus — for a foreign key — the referenced
// table's plain fields as relationship paths (groupRoleId → groupRole.name,
// groupRole.path), so a column can show a related name instead of the raw id.
// The related id and the related table's own FKs are skipped (one level deep,
// no nested ids). schemaFields is the whole project schema keyed by query
// field, used to resolve a FK's target columns.
func cellFieldOptions(cols []schemaColumn, schemaFields map[string][]schemaColumn) []widgets.CellFieldOption {
	var out []widgets.CellFieldOption
	for _, col := range cols {
		out = append(out, widgets.CellFieldOption{
			Name:         col.Name,
			GoType:       dslBaseToGoType(col.Base),
			FilterSource: columnFilterSource(col, schemaFields[col.FKTable]),
		})
		if col.FKTable == "" {
			continue
		}
		// A relationship column displays a field from the related row but filters
		// by the FK id: the picker lists the related table's rows (value=id,
		// label=that field), and the generated binding pushes `FKField _eq id` to
		// the server + marks the column server-filtered (see
		// augmentRelationFilters).
		related := schemaFields[col.FKTable]
		for _, rc := range relationPathFields(related) {
			out = append(out, widgets.CellFieldOption{
				Name:         relationPath(col.Name, rc.Name),
				GoType:       dslBaseToGoType(rc.Base),
				FilterSource: relationSource(col, rc.Name, related),
			})
		}
	}
	return out
}

// columnFilterSource classifies a plain column into its filter value-picker
// source: enum → its schema values (value == label, filtered in memory),
// foreign key → the related table (value = id, label from the related table's
// own columns; the funnel pushes an `FKField _eq id` predicate to the server).
// Anything else → nil (free text). related is the FK target's columns, and is
// what the label is chosen from — a name picked without consulting the schema is
// a query that fails or a row that reads blank.
func columnFilterSource(col schemaColumn, related []schemaColumn) *models.ColumnFilterSource {
	switch {
	case col.Base == "enum" && len(col.EnumValues) > 0:
		return &models.ColumnFilterSource{Kind: "enum", EnumValues: append([]string(nil), col.EnumValues...)}
	case col.IsFK && col.FKTable != "":
		return relationSource(col, relationLabelField(related), related)
	}
	return nil
}

func (d *Designer) populatePalette(slot core.Widget) {
	tok := theme.Active().Tokens
	bg := tok.SurfaceDim
	slot.SetStyle(&render.Style{
		BackgroundColor: &bg,
		Padding:         render.Box{Left: tok.Space(2), Top: tok.Space(2), Right: tok.Space(2), Bottom: tok.Space(2)},
	})
	chrome, ok := core.FindByID(slot, "palette").(*cards.Palette)
	if !ok || chrome == nil {
		panic("designer page missing the declared palette card")
	}
	d.palette, d.paletteTypes = bindPalette(chrome, d.registry, d.emitNote)
}

// emitNote hands n to the shell on the Designer's next frame: Wire runs
// before the shell subscribes, and a Publisher does not replay what it
// published to nobody, so publishing here would drop the note.
func (d *Designer) emitNote(n notify.Note) {
	d.postUI(func() { d.statusChanged.Publish(n) })
}

// bindPalette binds the declared palette chrome card to the widget rows
// through the palette Tree's source and drag payload, and returns the
// rows and the flat list of palette-eligible type names for the inspector's
// per-widget pickers. Project widgets/cards/pages are not shown as a
// palette section — users drag their .glimmer.go files from the file
// explorer onto the canvas instead — but they stay in the returned
// type list so search and pickers still resolve them. Shared by the
// Designer and the workflow page's in-place editor so both surfaces
// offer the same widgets.
//
// The search box live-filters the Tree's source: typing narrows the
// source rows (sections plus their matching widget rows) to the
// matching entries, so a search hit drags onto the canvas exactly like
// an unfiltered row. Clearing the search restores the full collapsed
// palette.
//
// Project widget files that fail to load are reported once, through sink
// (nil drops the report), with their paths and the first line of each error.
func bindPalette(chrome *cards.Palette, reg *catalog.Registry, sink notify.Func) (*paletteRows, []string) {
	rows, types := loadPalette(reg, sink)
	chrome.SetWidgetTypes(types)
	bindPaletteRows(chrome, reg, rows)
	return rows, types
}

// loadPalette reads what bindPalette shows: the catalog, and the widgets of the project
// in the working directory.
func loadPalette(reg *catalog.Registry, sink notify.Func) (*paletteRows, []string) {
	allSections := GlimmerSections(reg)
	var widgetSecs, cardSecs, pageSecs []projectwidgets.ProjectSection
	var skipped []projectwidgets.LoadError
	if root, err := os.Getwd(); err == nil {
		if secs, sk, err := projectwidgets.LoadProjectWidgets(root, reg); err == nil {
			widgetSecs = secs
			skipped = append(skipped, sk...)
		}
		if secs, sk, err := projectwidgets.LoadProjectCards(root, reg); err == nil {
			cardSecs = secs
			skipped = append(skipped, sk...)
		}
		if secs, sk, err := projectwidgets.LoadProjectPages(root, reg); err == nil {
			pageSecs = secs
			skipped = append(skipped, sk...)
		}
	}
	notifySkippedProjectWidgets(sink, skipped)
	customSection, hasCustom := CustomPaletteSection(widgetSecs, cardSecs, pageSecs)
	rows := &paletteRows{sections: allSections, custom: customSection, hasCustom: hasCustom}
	return rows, PaletteWidgetTypeNames(reg, widgetSecs, cardSecs, pageSecs)
}

// skippedProjectWidgetsTopic is the notify topic of the load report; a later
// load's report replaces the earlier one.
const skippedProjectWidgetsTopic = "project-widgets:load"

// notifySkippedProjectWidgets tells the user which project widget files
// could not be loaded, with the first line of each file's error, in one
// Note per load. Nothing is posted when every file loaded.
func notifySkippedProjectWidgets(sink notify.Func, skipped []projectwidgets.LoadError) {
	if sink == nil || len(skipped) == 0 {
		return
	}
	var b strings.Builder
	b.WriteString("Project widget files could not be loaded:")
	for _, s := range skipped {
		line := ""
		if s.Err != nil {
			line, _, _ = strings.Cut(s.Err.Error(), "\n")
		}
		b.WriteString("\n" + s.Path)
		if line != "" {
			b.WriteString(": " + line)
		}
	}
	sink.Error(skippedProjectWidgetsTopic, b.String())
}

// bindPaletteRows binds rows as the palette Tree's source, gives each
// widget row its drag payload, and wires the search to filter rows. It
// returns the filter the search applies. bindPalette calls it with the
// catalog's sections; tests call it with fixture sections.
func bindPaletteRows(chrome *cards.Palette, reg *catalog.Registry, rows *paletteRows) func(query string) {
	tree := chrome.Tree()
	tree.SetSource(rows)
	tree.RowPayload = func(nodes []*inputs.TreeNode) *dnd.Payload {
		if len(nodes) == 0 {
			return nil
		}
		typ, _ := nodes[0].Record["type"].(string)
		if typ == "" {
			return nil
		}
		return &dnd.Payload{Type: PaletteMime, Data: typ, Ghost: renderWidgetGhost(reg, typ)}
	}
	applyFilter := func(query string) {
		matched := rows.SetQuery(query)
		if len(matched) == 0 {
			// A cleared search restores the collapsed palette.
			for _, n := range append([]*inputs.TreeNode(nil), tree.VisibleNodes()...) {
				if n != nil && n.Expanded {
					tree.ToggleExpand(n)
				}
			}
		}
		for _, k := range matched {
			tree.ExpandKey(k)
		}
		chrome.Repaint()
	}
	if search, ok := core.FindByID(chrome, "palette-search").(*inputs.ComboBox); ok {
		// Live text narrows the palette as the user types; picking an
		// autocomplete option filters to that widget. Clearing (the × or
		// programmatic ClearSelection) publishes Changed with an empty
		// Value while blanking the trigger silently (setTriggerText
		// publishes nothing), so the empty event must fall back to the
		// trigger text — which the clear just blanked — to restore the
		// full palette. Ignoring empty Values left the stale filter up.
		if trigger := search.Trigger(); trigger != nil {
			trigger.SubscribeChanged(func(text string) { applyFilter(text) })
		}
		search.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
			q := ev.Value
			if strings.TrimSpace(q) == "" {
				if trigger := search.Trigger(); trigger != nil {
					q = trigger.Text()
				}
			}
			applyFilter(q)
		})
	}
	return applyFilter
}

// renderWidgetGhost constructs a default instance of typ, measures it,
// lays it out, and rasterizes it to an off-screen image — the cursor
// follower the user sees under their hand between drop targets. Sized
// so the ghost reads as the widget without being so big it covers the
// canvas; returns nil when typ is unknown or fails to construct.
func renderWidgetGhost(reg *catalog.Registry, typ string) canvas.Surface {
	entry := reg.Get(typ)
	if entry == nil {
		return nil
	}
	w := sourcetrip.Construct(entry.ConstructKey(), "ghost-"+typ, reg.DefaultProps(typ))
	if w == nil {
		return nil
	}
	const maxW, maxH = 240, 160
	sz := w.Measure(render.Constraints{MaxW: maxW, MaxH: maxH})
	if sz.W <= 0 {
		sz.W = 120
	}
	if sz.H <= 0 {
		sz.H = 36
	}
	w.Layout(render.Rect{W: sz.W, H: sz.H})
	// A backend-neutral offscreen surface: an ebiten image live (so the dnd
	// overlay blits it on the GPU) or a CPU surface headless. Keeps this page
	// package free of a direct gpu/ebiten import.
	surf := core.NewOffscreenSurface(sz.W, sz.H)
	w.Draw(surf)
	return surf
}

// populateCanvasTabs wires the designer page's TabView so the explorer
// can open files into new canvas tabs. Each tab carries its own *widgets.Canvas +
// *models.Document; the active tab's Canvas is mirrored on d.canvas via
// activateCanvasTab. Boots with one untitled tab.
func (d *Designer) populateCanvasTabs(slot core.Widget) {
	tok := theme.Active().Tokens
	canvasBg := tok.SurfaceDim
	slot.SetStyle(&render.Style{
		BackgroundColor: &canvasBg,
		Padding:         render.Box{Left: tok.Space(3), Top: tok.Space(2), Right: tok.Space(3), Bottom: tok.Space(3)},
	})
	tabsW := core.FindByID(slot, "designer-canvas-tabs")
	if tabsW == nil {
		panic("designer page missing slot \"designer-canvas-tabs\"")
	}
	tabs, ok := tabsW.(*inputs.TabView)
	if !ok {
		panic("designer-canvas-tabs is not a *TabView")
	}
	d.canvasTabs = tabs
	d.canvasPlaceholder, _ = core.FindByID(slot, "designer-placeholder").(*inputs.Label)
	tabs.SubscribeTabChanged(d.activateCanvasTab)
	// Open files keep stacking tabs onto this strip and there's no
	// upper bound — once seven or eight files are open the rightmost
	// tab would clip off the strip at typical window widths. Overflow
	// pans automatically (wheel + edge arrows), so no variant opt-in.
	// Closable must be set before any AddTab call so each tab gets its own
	// close-button slot. OnTabClose owns the path-bookkeeping cleanup;
	// TabView leaves RemoveTab to us when OnTabClose is set.
	tabs.Closable = true
	tabs.SubscribeTabClose(d.closeCanvasTab)
	// Right-clicking a tab header offers Rename, which moves the tab's
	// file on disk (see showCanvasTabMenu). Untitled tabs have no file,
	// so they get no menu.
	tabs.SubscribeDesignerRowMenu(func(ev inputs.DesignerRowMenuEvent) { d.showCanvasTabMenu(ev.Index, ev.Pos) })
	// Boot: open one untitled tab so d.canvas is populated.
	d.OpenCanvasTab("")
}

// addCanvasTab appends a tab to the canvas strip and returns its index.
// It is the single AddTab site for the strip: file tabs (OpenCanvasTab)
// and design tabs (OpenDesignTab) both go through it.
func (d *Designer) addCanvasTab(label string, page core.Widget) int {
	idx := d.canvasTabs.Stack().Count()
	d.canvasTabs.AddTab(label, page)
	return idx
}

// OpenCanvasTab opens path in a new canvas tab. If a tab is already open
// for path, it activates that tab instead. Pass "" for an untitled tab.
// Publishes raiseRequested so listeners (typically MainPage) can surface
// the designer entry on the nav-rail.
func (d *Designer) OpenCanvasTab(path string) {
	if d.canvasTabs == nil {
		return
	}
	// Clear any lingering open-failure banner; a fresh open attempt starts clean.
	if d.openAlert != nil {
		d.openAlert.Hide()
	}
	stack := d.canvasTabs.Stack()
	if path != "" {
		for i := 0; i < stack.Count(); i++ {
			if c, ok := widgets.CanvasIn(stack.PageAt(i)); ok && c.Path == path {
				d.statusChanged.Publish(notify.Note{Topic: openTopic + path, Kind: notify.Info})
				d.canvasTabs.Select(i)
				d.raise()
				return
			}
		}
	}
	var doc *models.Document
	variants := false
	if path == "" {
		doc = models.New()
	} else {
		dd, fresh, err := d.readPage(path)
		if err != nil {
			d.statusChanged.Publish(notify.Note{Topic: openTopic + path, Kind: notify.Error, Text: "Open failed: " + err.Error()})
			if d.openAlert != nil {
				d.openAlert.ShowError("Couldn't open " + filepath.Base(path) + ": " + err.Error())
			}
			return
		}
		doc, variants = dd, fresh
	}
	idx := d.canvasTabs.Stack().Count()
	// c must be declared before the closure so the closure can capture it by
	// reference. The frame makes it in the next statement; by the time the
	// closure fires c will have its assigned value.
	var c *widgets.Canvas
	frame := widgets.NewCanvasFrame(d.registry, doc, d.onCanvasSelect, func() {
		d.refreshInspector()
		d.ensureSchemaColumnHooks()
		d.refreshCanvasDirtyTab(idx)
		d.refreshParts()
		// The Theme page's tiles get their live colors / labels from
		// PreviewThemePage, seeded once when the tab opens. A structural edit
		// (move, duplicate, undo/redo) rebuilds the canvas tree from the doc via
		// Canvas.Reset, which re-materializes the tiles blank — so re-seed here,
		// otherwise dragging a tile leaves every swatch white and textless.
		if c.Doc() != nil && c.Doc().Root.Type == "ThemePage" {
			PreviewThemePage(c)
		}
		// Keep the SignalConnector's doc pointer in sync after undo/redo, which
		// swaps c.doc for a snapshot. Without this the connector mutates a stale
		// doc and wire changes are silently dropped on the next save.
		if d.canvas == c && d.signalConnector != nil {
			d.signalConnector.UpdateDocument(c.Doc())
		}
	})
	frame.SetContentWidth(d.pageWidth(path))
	c, _ = widgets.CanvasIn(frame)
	c.Path = path
	if d.tabs != nil {
		d.tabs.opened(c, variants)
	}
	// The Theme page's colors/labels/sizes are applied at runtime by
	// NewThemePage.populate; the designer builds nodes from the doc instead, so
	// seed the materialized tiles directly for an accurate (live-colored)
	// preview rather than blank, unsized swatches.
	if doc != nil && doc.Root.Type == "ThemePage" {
		PreviewThemePage(c)
	}
	// Wire double-click → open source. A canvas tab can request another
	// .glimmer.go file be opened (used for the drill-in affordance on
	// project widgets); routing through OpenCanvasTab reuses tab dedup.
	c.OnOpenSource = d.OpenCanvasTab
	c.LookupProjectWidgetPath = func(typeName string) string {
		return projectwidgets.BuilderSourcePaths[typeName]
	}
	// The gear the canvas overlays on bindable widgets (Tree family +
	// stamping containers) opens the Configure data dialog.
	c.OpenBindingWizard = d.openBindingWizard
	// Feed the column kebab the bindable fields of the object a data-bound
	// table is bound to (its dataset's query), so each column can pick a field
	// and the cell-type picker can filter by the field's type. The project DSL
	// is scanned once per tab and reused.
	var schemaFields map[string][]schemaColumn
	schemaLoaded := false
	c.CellFieldOptions = func(nodeID string) []widgets.CellFieldOption {
		doc := c.Doc()
		if doc == nil {
			return nil
		}
		var op interface{ QueryField() string }
		for i := range doc.Datasets {
			if doc.Datasets[i].Target != nodeID {
				continue
			}
			op, _ = doc.Datasets[i].Op.(interface{ QueryField() string })
			break
		}
		if op == nil {
			return nil
		}
		if !schemaLoaded {
			startDir := "."
			if c.Path != "" {
				startDir = filepath.Dir(c.Path)
			}
			schemaFields = projectSchemaFields(startDir)
			schemaLoaded = true
		}
		cols := schemaFields[op.QueryField()]
		if len(cols) == 0 {
			return nil
		}
		return cellFieldOptions(cols, schemaFields)
	}
	d.addCanvasTab(canvasTabLabel(path), frame)
	dot := inputs.NewBadge(d.canvasTabs.ID() + "_dirty_" + strconv.Itoa(idx))
	dot.SetDot()
	dot.SetColor(theme.Active().Tokens.Primary)
	dot.SetVisible(false)
	d.canvasTabs.SetTabBadge(idx, dot)
	d.canvasTabs.Select(idx)
	d.activateCanvasTab(idx)
	d.syncCanvasPlaceholder()
	if path != "" {
		// The tab itself shows the opened file, so no note carries the
		// success; Clear retires any earlier failure on the topic.
		d.statusChanged.Publish(notify.Note{Topic: openTopic + path, Kind: notify.Info})
	}
	d.raise()
}

func (d *Designer) raise() {
	if !d.quiet {
		d.raiseRequested.Publish(struct{}{})
	}
}

// canvasTabLabel returns the visible label for a tab opened on path.
func canvasTabLabel(path string) string {
	if path == "" {
		return "Untitled"
	}
	return filepath.Base(path)
}

// pageWidth is the width that the file at path is drawn for: that of a window for a page,
// which is also what the picture of its draft has, and none for a card or a widget.
func (d *Designer) pageWidth(path string) int {
	if _, file, ok := d.linkTarget(path); ok && linkKind(file) == "page" {
		return 1200
	}
	return 0
}

// activateCanvasTab is the SubscribeTabChanged hook. Updates d.canvas and
// publishes activeDocChanged so listeners (typically MainPage's UML
// binder) can sync to the active doc.
func (d *Designer) activateCanvasTab(idx int) {
	if d.canvasTabs == nil {
		return
	}
	c, _ := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(idx))
	if c == nil {
		d.canvas = nil
		d.activeDocChanged.Publish(ActiveDocEvent{})
		d.syncSideTabsForActiveTab()
		d.refreshLinkBar()
		return
	}
	d.canvas = c
	if f, ok := d.canvasTabs.Stack().PageAt(idx).(*widgets.CanvasFrame); ok {
		f.SetContentWidth(d.pageWidth(c.Path)) // a tab gets its path when it is first saved
	}
	d.frontVariants()
	d.activeDocChanged.Publish(ActiveDocEvent{Doc: c.Doc(), Path: c.Path})
	if _, _, ok := d.linkTarget(c.Path); ok {
		if fn := d.ensureFileNotes(); fn != nil {
			fn.SetOverlay(c.Overlay())
			d.bindCanvasOverlayHandlers(fn)
			if fn.HasDesign() {
				d.loadFileNotesBundle(fn.TicketID())
				d.showSendRow()
				d.refreshFileNotes()
			}
		}
	} else {
		d.hideSendRow()
	}
	d.refreshLinkBar()
	if d.signalConnector != nil {
		d.signalConnector.UpdateDocument(c.Doc())
	}
	d.refreshClickFuncNames(c.Path)
	d.refreshPageHandlers(c.Path, c.Doc().Root.Type)
	// Switching documents is a selection-context change: re-point every panel at
	// the newly-active canvas, not just the inspector. Without the connector
	// refresh it kept the stale source node.
	d.refreshInspector()
	d.ensureSchemaColumnHooks()
	d.warnStaleBindings()
	d.refreshConnector(c.Selected())
	d.refreshVariants(d.currentSelectedNode())
	d.syncSideTabsForActiveTab()
}

// refreshClickFuncNames re-scans the open project for same-package nullary
// func() names the active document's Buttons can subscribe their OnClick to.
func (d *Designer) refreshClickFuncNames(docPath string) {
	d.clickFuncNames = nil
	if docPath == "" {
		return
	}
	root, err := os.Getwd()
	if err != nil {
		return
	}
	byPkg := projectfuncs.Scan(root)
	d.clickFuncNames = byPkg[goPackageNameForDir(filepath.Dir(docPath))]
}

// refreshPageHandlers re-scans the .glimmer.go file's directory for methods
// on the page receiver type and package-level functions, then pushes them into
// the signal connector so wires to handlers become offerable. It also scans
// for Subscribe* methods on the root type (the core.Publisher[T] pattern) and
// stores them as signals on the catalog overlay entry, so the connector can
// show them when the root node itself is selected as a signal source. No-op
// when the doc is untitled or has no recognised root type.
func (d *Designer) refreshPageHandlers(docPath, rootType string) {
	if d.signalConnector == nil {
		return
	}
	if docPath == "" || rootType == "" {
		d.signalConnector.SetPageHandlers(nil)
		return
	}
	dir := filepath.Dir(docPath)
	byRecv := projectmethods.Scan(dir)
	d.signalConnector.SetPageHandlers(byRecv[rootType])

	// A project widget dropped on this page is an opaque atom, so a method call
	// is the only way the page can drive it — and until its methods reach the
	// catalog entry, the connector offers nothing at all for such a node and the
	// connection has to be hand-written somewhere the designer can't see it.
	// Same cadence as the page-handler scan: re-read on tab change, so a method
	// added to a widget shows up without a restart.
	if root, err := os.Getwd(); err == nil {
		projectwidgets.InstallWireableMethods(d.registry, root)
	}
	d.settleRecordFieldOptions()

	// Populate root-type signals via Subscribe* scanning so the connector
	// shows them when the root node is selected. Get returns the live overlay
	// pointer for root stand-ins, so the mutation persists until the next scan.
	if e := d.registry.Get(rootType); e != nil {
		bySig := projectmethods.ScanSignals(dir)
		e.Signals = bySig[rootType]
	}
}

// settleRecordFieldOptions brings every record scope's field bindings into line
// with the schema when a document is opened.
//
// It exists because there is no other moment that can. A binding written before
// foreign-key fields carried an option source has none, and neither re-pick
// reaches it: a ComboBox publishes nothing when the value chosen is the value
// already selected, and re-picking the bound table is a no-op for the same
// reason. So an existing form's key fields would render empty forever, with the
// fix one click away and that click doing nothing.
//
// Idempotent, and a no-op when the schema can't be read — so opening a document
// with the server down never strips what is already there.
func (d *Designer) settleRecordFieldOptions() {
	if d.canvas == nil {
		return
	}
	doc := d.canvas.Doc()
	if doc == nil {
		return
	}
	for i := range doc.RecordBindings {
		target := doc.RecordBindings[i].Target
		cols := d.schemaColumnsFor(doc.RecordBindings[i].QueryField())
		refreshRecordFieldOptions(doc, target, cols, d.schemaColumnsFor)
	}
}

// rowSourcesInScope returns the names of the `func() data.PagedSource[data.Row]`
// functions offerable as a "Function Call" binding source for nodeID. It mirrors
// the handler discovery (a directory scan of the page's sibling .go files),
// scoped the way record binding resolves its enclosing scope: the offerable
// receivers are the target widget's own type, each of its ancestors' types (the
// root's type is the page struct, where a page's own source methods live), and
// package-level functions (the empty-string receiver key). In a flat .glimmer.go
// only the root carries a backing Go type, so this reduces to "the page's source
// methods + package functions"; the ancestor walk generalises it to nested
// project-widgets that carry their own methods.
// actionMethodNames lists the methods an action column's button can call: the
// page receiver's own methods plus the package-level functions beside the
// design — the same vocabulary the signal connector offers a wire. The action
// model treats an empty Receiver as the page receiver, so bare names suffice.
func (d *Designer) actionMethodNames() []string {
	if d.canvas == nil || d.canvas.Path == "" {
		return nil
	}
	doc := d.canvas.Doc()
	if doc == nil {
		return nil
	}
	byRecv := projectmethods.Scan(filepath.Dir(d.canvas.Path))
	var out []string
	for _, m := range byRecv[doc.Root.Type] {
		out = append(out, m.Name)
	}
	for _, m := range byRecv[""] {
		out = append(out, m.Name)
	}
	sort.Strings(out)
	return out
}

// syncValueFuncs scans the open page's package for pure scalar functions
// and publishes them to the value-function registry, so both binding
// wizards' function offerings reflect the author's current helpers. It
// runs on every binding-wizard open — cheap (one dir, skipped tests) and
// always current. Explicit init registrations (page helpers) persist
// independently; the scan only adds, keyed by name, so a scanned helper
// never overrides an explicit one. Methods register under "page" with
// their declared receiver recorded; emit rejects a method on the wrong
// page.
func (d *Designer) syncValueFuncs() {
	if d.canvas == nil || d.canvas.Path == "" {
		return
	}
	for _, vf := range projectmethods.ScanValueFuncs(filepath.Dir(d.canvas.Path)) {
		recv := ""
		if vf.Recv != "" {
			recv = "page"
		}
		datasetio.RegisterFunc(datasetio.FuncDef{
			Name: vf.Name, Args: vf.Args, Returns: vf.Returns,
			GoName: vf.Name, Recv: recv, RecvType: vf.Recv,
		})
	}
}

func (d *Designer) rowSourcesInScope(nodeID string) []models.FuncSource {
	if d.canvas == nil || d.canvas.Path == "" {
		return nil
	}
	doc := d.canvas.Doc()
	if doc == nil {
		return nil
	}
	dir := filepath.Dir(d.canvas.Path)
	byRecv := projectmethods.ScanRowSources(dir)
	scope := map[string]bool{"": true} // package-level functions are always in scope
	if n := doc.FindByID(nodeID); n != nil {
		if n.Type == "PropertyGrid" {
			byRecv = projectmethods.ScanPropertySources(dir)
		}
		scope[n.Type] = true
	}
	for _, id := range nodeAncestors(doc, nodeID) {
		if n := doc.FindByID(id); n != nil {
			scope[n.Type] = true
		}
	}
	recvs := make([]string, 0, len(scope))
	for r := range scope {
		recvs = append(recvs, r)
	}
	sort.Strings(recvs) // deterministic; "" (package funcs) sorts first
	seen := map[string]bool{}
	var out []models.FuncSource
	for _, recv := range recvs {
		for _, name := range byRecv[recv] {
			if seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, models.FuncSource{Recv: recv, Name: name})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// funcSourceColumns returns the columns the function row-source (recv, name)
// declares statically — its `<Source>Columns` literal — for the binding
// wizard's Columns step. Scans the page's package (cached per-dir like
// schemaColumnsFor); nil when the source declares no schema or the scan is
// unavailable.
func (d *Designer) funcSourceColumns(recv, name string) []funcColumn {
	if d.canvas == nil || d.canvas.Path == "" {
		return nil
	}
	dir := filepath.Dir(d.canvas.Path)
	if !d.funcColsDone || d.funcColsDir != dir {
		d.funcColsCache = projectmethods.ScanRowSourceColumns(dir)
		d.funcColsDir = dir
		d.funcColsDone = true
	}
	src := d.funcColsCache[recv][name]
	if len(src) == 0 {
		return nil
	}
	out := make([]funcColumn, len(src))
	for i, c := range src {
		out[i] = funcColumn{Name: c.Name, Field: c.Field, CellType: c.CellType, Kind: c.Kind}
	}
	return out
}

// closeCanvasTab is the tab strip's close hook. A dirty tab prompts for
// Save / Discard / Cancel instead of closing; a clean tab closes at once.
func (d *Designer) closeCanvasTab(idx int) {
	if d.canvasTabs == nil {
		return
	}
	if c, _ := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(idx)); c != nil && d.closeLoses(c) {
		d.confirmCloseCanvasTab(c)
		return
	}
	d.removeCanvasTab(idx)
}

// canvasIndex is the place of c's tab, -1 when it is closed.
func (d *Designer) canvasIndex(c *widgets.Canvas) int {
	at := -1
	d.eachCanvas(func(i int, tab *widgets.Canvas) {
		if tab == c {
			at = i
		}
	})
	return at
}

// removeCanvas is removeCanvasTab for c's tab, if it is still there.
func (d *Designer) removeCanvas(c *widgets.Canvas) {
	if i := d.canvasIndex(c); i >= 0 {
		d.removeCanvasTab(i)
	}
}

// removeCanvasTab drops the tab at idx and restores the placeholder label
// when the last tab closes. It is the shared tail of the direct close and
// the confirm dialog's Save / Discard actions.
func (d *Designer) removeCanvasTab(idx int) {
	if d.canvasTabs == nil {
		return
	}
	if c, _ := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(idx)); c != nil {
		if d.tabs != nil {
			d.tabs.closed(c)
		}
		if fn := d.fileNotes[c]; fn != nil {
			fn.Clear()
			delete(d.fileNotes, c)
		}
		d.draftClosed(c)
	}
	if panel, ok := d.canvasTabs.Stack().PageAt(idx).(*cards.DesignTicketPanel); ok && panel != nil {
		for id, p := range d.designTabs {
			if p == panel {
				delete(d.designTabs, id)
			}
		}
	}
	d.canvasTabs.RemoveTab(idx)
	if d.canvasTabs.Stack().Count() == 0 {
		d.canvas = nil
		d.activeDocChanged.Publish(ActiveDocEvent{})
		d.inspectorBaseline = nil
		d.refreshInspector() // it would go on showing a widget of the page that is gone
	}
	d.syncCanvasPlaceholder()
	d.syncSideTabsForActiveTab()
}

// syncCanvasPlaceholder shows the declared empty-canvas label exactly while
// no canvas tab is open.
func (d *Designer) syncCanvasPlaceholder() {
	if d.canvasPlaceholder == nil || d.canvasTabs == nil {
		return
	}
	d.canvasPlaceholder.SetVisible(d.canvasTabs.Stack().Count() == 0)
}

// refreshCanvasDirtyTab toggles the dirty Badge on tab idx. The badge
// is created at AddTab time in OpenCanvasTab, so we just flip visibility
// and ask the tab strip to repaint.
func (d *Designer) refreshCanvasDirtyTab(idx int) {
	if d.canvasTabs == nil {
		return
	}
	c, _ := widgets.CanvasIn(d.canvasTabs.Stack().PageAt(idx))
	if c == nil {
		return
	}
	if b := d.canvasTabs.TabBadge(idx); b != nil {
		b.SetVisible(d.tabUnsaved(c))
		d.canvasTabs.Repaint()
	}
	if dt := d.draftOf(c); dt != nil {
		d.showDraftBar(c, dt)
	}
}

// refreshDirtyTabs is refreshCanvasDirtyTab for all tabs: those of one folder share its
// variants.
func (d *Designer) refreshDirtyTabs() {
	d.eachCanvas(func(i int, _ *widgets.Canvas) { d.refreshCanvasDirtyTab(i) })
}

func (d *Designer) populateInspector(slot core.Widget) {
	tok := theme.Active().Tokens
	inspectorBg := tok.SurfaceDim
	slot.SetStyle(&render.Style{
		BackgroundColor: &inspectorBg,
	})

	chrome, ok := core.FindByID(slot, "inspector").(*cards.Inspector)
	if !ok || chrome == nil {
		panic("designer page missing the declared inspector card")
	}
	d.inspectorChrome = chrome
	// The header gear routes data-bound selections (Tree/ComboBox) to the same
	// configure-data wizard as the canvas right-click, and mints doc-unique IDs
	// when the popover adds a child-node item (Stepper step, StackedWidget page).
	chrome.SetOnConfigureData(d.openBindingWizard)
	chrome.SetNewChildNode(d.canvas.NewChildNode)
	// The MainWidget root's layout picker re-skins the root chrome for the
	// picked kind. The canvas is resolved at fire time (tabs may have
	// switched since the hook was installed); the mutation shape mirrors
	// ConvertNodeType (clone, Reset, snapshot, mutate).
	chrome.SetOnLayoutVariant(func(kind string) {
		c := d.ActiveCanvas()
		if c == nil {
			return
		}
		doc := c.Doc()
		if doc == nil {
			return
		}
		pre := doc.Clone()
		if err := ReskinRootShell(doc, kind, d.registry); err != nil {
			return
		}
		c.Reset(doc)
		c.RecordSnapshot(pre, "Switch layout")
		c.FireMutate()
	})
	// The gear edits a MainWidget shell's page list through its host/nav
	// adapter: the root or a stack host inside one resolves to live host,
	// nav, and wires so adds/renames/reorders/removes keep Select wires in
	// lockstep. Tab hosts resolve too (reusing the tab adapter at root
	// level); plain hosts outside a shell resolve nil and keep their own.
	chrome.SetShellPagesFor(func(nodeID string) *cards.ShellPages {
		c := d.ActiveCanvas()
		if c == nil {
			return nil
		}
		doc := c.Doc()
		if doc == nil {
			return nil
		}
		if doc.Root.Type != "MainWidget" {
			return nil
		}
		if doc.FindByID(nodeID) == nil {
			return nil
		}
		host := findPageHost(&doc.Root)
		if host == nil {
			return nil
		}
		// The root owns the whole page list; a host node owns it when it
		// IS the shell host (compared by ID — doc-unique). Anything else
		// (a page, a nav button, chrome) owns no list.
		if nodeID != doc.Root.ID && nodeID != host.ID {
			return nil
		}
		if host.Type == "TabView" {
			return &cards.ShellPages{Host: host}
		}
		nav := findNavContainerExcluding(&doc.Root, host)
		return &cards.ShellPages{Host: host, Nav: nav, Wires: &doc.Wires}
	})
	chrome.SetSharedListFor(d.canvas.StaticDatasetForNode)
	chrome.SetOnShareList(func(id string) { d.canvas.ShareWidgetList(id) })
	chrome.SetQueryBound(d.canvas.QueryBoundTarget)
	chrome.SetLiveWidgetFor(func(id string) core.Widget {
		if cn := d.canvas.FindCanvasNode(id); cn != nil {
			return cn.Widget
		}
		return nil
	})
	// A child of an auto-fit grid shows a Span control: the inspector asks for
	// the parent node and the parent's live grid column count.
	chrome.SetGridParentFor(func(nodeID string) (*models.NodeJSON, int) {
		c := d.ActiveCanvas()
		if c == nil || c.Doc() == nil {
			return nil, 0
		}
		cn := c.FindCanvasNode(nodeID)
		if cn == nil || cn.ParentNodeID == "" {
			return nil, 0
		}
		parent := c.Doc().FindByID(cn.ParentNodeID)
		if parent == nil {
			return nil, 0
		}
		cols := 0
		if pn := c.FindCanvasNode(cn.ParentNodeID); pn != nil && pn.Widget != nil {
			if g, ok := pn.Widget.Base().LayoutEngine().(*layout.GridLayout); ok {
				cols = g.Columns()
			}
		}
		return parent, cols
	})
	// Record-bound properties render as free-solo bind combos in the Fields
	// tree: the reader reports the feeding column or function as the
	// display text, the options reader lists the scope's bindable columns
	// and ƒ functions, and a commit binds (column/ƒ), sets the static
	// value (literal), or unbinds ("").
	chrome.SetOnFieldBound(func(nodeID, field string) (string, bool) {
		if d.canvas == nil {
			return "", false
		}
		doc := d.canvas.Doc()
		scope := enclosingRecordScope(doc, nodeID)
		if scope == nil {
			return "", false
		}
		first := ""
		if n := doc.FindByID(nodeID); n != nil {
			first = primaryProperty(n.Type)
		}
		col, fn, ok := fieldBindingFor(scope, nodeID, field, first)
		if !ok {
			return "", false
		}
		if fn != nil {
			return funcCallLabel(*fn), true
		}
		return col, true
	})
	chrome.SetOnFieldScope(func(nodeID string) (string, string) {
		if d.canvas == nil {
			return "", ""
		}
		scope := enclosingRecordScope(d.canvas.Doc(), nodeID)
		if scope == nil {
			return "", ""
		}
		return scope.Target, scope.QueryField()
	})
	chrome.SetOnBindOptions(func(nodeID, field string) []string {
		if d.canvas == nil {
			return nil
		}
		doc := d.canvas.Doc()
		scope := enclosingRecordScope(doc, nodeID)
		if scope == nil {
			return nil
		}
		n := doc.FindByID(nodeID)
		if n == nil || !propBindable(n.Type, field) {
			return nil
		}
		bindType := bindTypeFor(n.Type, field)
		cols := d.schemaColumnsFor(scope.QueryField())
		options, _ := propertyBindOptionsFor(bindType, cols, d.schemaColumnsFor)
		return options
	})
	// Field conditions: the store is the document's instance conditions; the
	// ref provider is scoped by where the field lives (conditionSchema).
	chrome.SetConditionHost(
		func(nodeID, field string) []glimcat.Conditional {
			if d.canvas == nil {
				return nil
			}
			return d.canvas.Doc().ConditionsFor(nodeID, field)
		},
		func(nodeID, field string, rows []glimcat.Conditional) {
			if d.canvas == nil {
				return
			}
			d.canvas.Doc().SetConditions(nodeID, field, rows)
			// A per-row field previews on the canvas (the table repaints
			// its rows with the new list); widget-level conditions don't —
			// the canvas shows each widget's plain value.
			d.canvas.RefreshSelectedWidget()
		},
		func(nodeID, field string, perRow bool) predicate.Schema { return d.conditionSchema(nodeID, perRow) },
	)
	// Tab rail edits from the options editor move tabBadges inside the
	// node; the TabBadgeCount bindings indexed by rail live in the doc, so
	// retarget them here where the document is in hand.
	chrome.SetOnTabRailEdit(func(nodeID, op string, from, to int) {
		if d.canvas == nil {
			return
		}
		doc := d.canvas.Doc()
		switch op {
		case "insert":
			nodeops.RetargetTabBadgeBindingsInsert(doc, nodeID, from)
		case "delete":
			nodeops.RetargetTabBadgeBindingsDelete(doc, nodeID, from)
		case "move":
			nodeops.RetargetTabBadgeBindingsMove(doc, nodeID, from, to)
		}
	})
	chrome.SetOnCommitField(func(nodeID, field, value string) {
		if d.canvas == nil {
			return
		}
		doc := d.canvas.Doc()
		scope := enclosingRecordScope(doc, nodeID)
		if scope == nil {
			return
		}
		cols := d.schemaColumnsFor(scope.QueryField())
		if !commitPropertyValue(doc, scope, nodeID, field, value, cols, d.schemaColumnsFor) {
			return
		}
		d.canvas.RefreshSelectedWidget()
		d.canvas.FireMutate()
		d.refreshInspector()
	})
	body, _ := core.FindByID(chrome, "inspector-body").(*inputs.Container)
	if body == nil {
		body = inputs.NewContainer("inspector-body")
	}
	// Field rows are flat (BaseWidget layout, not carded), so they need
	// explicit vertical spacing to read as separate items — the .glimmer.go
	// scaffold sets 0 by default and garnish's visual editor doesn't yet
	// expose layout-spacing knobs.
	body.SetLayout(layout.NewVerticalLayout(tok.Space(3)))
	transparent := color.RGBA{}
	body.SetStyle(&render.Style{
		BackgroundColor: &transparent,
		Padding:         render.Box{Left: tok.Space(4), Top: tok.Space(2), Right: tok.Space(4), Bottom: tok.Space(4)},
	})
	// The custom-fields slot is a plain Container; left unstyled it paints the
	// default container card — a second surface nested inside the panel that
	// wastes width. Make it transparent and padding-free so the per-widget
	// fields sit flush on the inspector body, not inside a redundant inner card.
	if cf, ok := core.FindByID(chrome, "custom-fields").(*inputs.Container); ok {
		cf.SetStyle(&render.Style{BackgroundColor: &transparent, BorderColor: &transparent, Padding: render.Box{}})
	}
	d.inspectorBody = body
	d.refreshInspector()
}

// populateVariants fills the Variants tab: the canvasRoot closure supplies
// the live doc + project root, and the undo/mutate onChange is armed against
// doc.Variants via variantsBaseline.
func (d *Designer) populateVariants(slot core.Widget) {
	tok := theme.Active().Tokens
	bg := tok.SurfaceDim
	slot.SetStyle(&render.Style{BackgroundColor: &bg})

	panel, ok := core.FindByID(slot, "variants").(*cards.Variants)
	if !ok || panel == nil {
		panic("designer page missing the declared variants card")
	}
	panel.SetProjectRoot(func() string {
		// Project root for the custom-widget field scanner.
		if d.canvas == nil {
			return ""
		}
		if d.canvas.Path == "" {
			if cwd, err := os.Getwd(); err == nil {
				return cwd
			}
			return ""
		}
		return filepath.Dir(d.canvas.Path)
	})
	panel.OnChange = func() {
		// Variants are project configuration, not canvas content: an edit marks
		// the project dirty (so Ctrl+S persists it) but is NOT on the canvas undo
		// stack — the live catalog registry is the single source of truth.
		if d.canvas != nil {
			page := d.canvas.IsDirty()
			d.canvas.FireMutate()
			if d.tabs != nil && !page {
				d.canvas.MarkSaved() // the variants are counted, see variantsUnsaved
			}
			// Rebuild the selected widget so it re-applies the edited variant
			// — a per-row condition previews on the canvas table at once.
			d.canvas.RefreshSelectedWidget()
		}
		variantsTouched()
		d.refreshDirtyTabs()
		// A Show-list edit changes which fields/styles the inspector surfaces for
		// the selected instance. The inspector's Fields/Style trees page from the
		// live catalog, so re-seed the current selection to re-run that filter now
		// rather than only on the next reselect.
		if d.inspectorChrome != nil {
			sel := d.currentSelectedNode()
			d.inspectorChrome.SetSelection(sel)
			d.inspectorChrome.SetRootSelected(d.isDocRoot(sel))
		}
	}
	// A variant's per-row conditions pick from the selected table's columns —
	// the instance the author is looking at while styling its variant.
	panel.RowSchema = func() predicate.Schema {
		if sel := d.currentSelectedNode(); sel != nil {
			return d.conditionSchema(sel.ID, true)
		}
		return nil
	}
	d.variantsPanel = panel
	d.refreshVariants(d.currentSelectedNode())
}

// refreshVariants points the Variants tab at the currently-selected widget's
// type so it shows that type's variants (like the inspector). "" (no selection)
// shows the empty-state stub. No-op when the panel isn't mounted yet.
func (d *Designer) refreshVariants(node *models.NodeJSON) {
	if d.variantsPanel == nil {
		return
	}
	base := ""
	if node != nil {
		base = node.Type
	}
	d.variantsPanel.SetBase(base)
}

// currentSelectedNode returns the canvas's currently-selected NodeJSON,
// or nil. Helper for the populate-time initial render.
func (d *Designer) currentSelectedNode() *models.NodeJSON {
	if d.canvas == nil {
		return nil
	}
	return d.canvas.SelectedNode()
}

// isDocRoot reports whether node is the open document's root. The root is a
// layout host whatever its type, so the inspector surfaces the Container
// Layout row for it and for nothing else.
func (d *Designer) isDocRoot(node *models.NodeJSON) bool {
	if node == nil || d.canvas == nil {
		return false
	}
	return node.ID == d.canvas.Doc().Root.ID
}

// selectedTabHeader returns the parent TabView/SidebarTabs NodeJSON and
// the rail index when the canvas's current selection is a synthetic
// tab-header ID. Nil-safe wrapper for the inspector dispatch.
func (d *Designer) selectedTabHeader() (*models.NodeJSON, int, bool) {
	if d.canvas == nil {
		return nil, 0, false
	}
	return d.canvas.SelectedTabHeader()
}

func (d *Designer) populateConnector(slot core.Widget) {
	tok := theme.Active().Tokens
	bg := tok.SurfaceDim
	slot.SetStyle(&render.Style{
		BackgroundColor: &bg,
	})

	// Initial doc is whatever's currently active (untitled at boot).
	var initialDoc *models.Document
	if d.canvas != nil {
		initialDoc = d.canvas.Doc()
	}
	sc, ok := core.FindByID(slot, "signal-connector").(*cards.SignalConnector)
	if !ok || sc == nil {
		panic("designer page missing the declared signal-connector card")
	}
	sc.SetRegistry(d.registry)
	if initialDoc != nil {
		sc.UpdateDocument(initialDoc)
	}
	// Wire changes mark the tab dirty (and record an undo step) exactly like
	// inspector / data edits — they persist on the next save (Ctrl+S), not
	// immediately. Auto-saving here would clear the dirty bit the instant it was
	// set, so the tab's dirty badge could never reflect a connector edit.
	sc.OnWireAdded = func(_ models.Wire) {
		if d.canvas == nil {
			return
		}
		pre := d.canvas.Doc().Clone()
		if n := len(pre.Wires); n > 0 {
			pre.Wires = pre.Wires[:n-1]
		}
		d.canvas.RecordSnapshot(pre, "Edit wires")
		d.canvas.FireMutate()
	}
	sc.OnWireRemoved = func(pre []models.Wire) {
		if d.canvas == nil {
			return
		}
		preDoc := d.canvas.Doc().Clone()
		preDoc.Wires = pre
		d.canvas.RecordSnapshot(preDoc, "Edit wires")
		d.canvas.FireMutate()
	}
	sc.OnWireEdited = func(pre []models.Wire) {
		if d.canvas == nil {
			return
		}
		preDoc := d.canvas.Doc().Clone()
		preDoc.Wires = pre
		d.canvas.RecordSnapshot(preDoc, "Edit wires")
		d.canvas.FireMutate()
	}
	d.signalConnector = sc

	// populateCanvasTabs runs before populateConnector, so the initial
	// activateCanvasTab → refreshPageHandlers call found signalConnector nil
	// and returned early. Backfill now that the connector exists.
	if d.canvas != nil {
		d.refreshPageHandlers(d.canvas.Path, d.canvas.Doc().Root.Type)
	}
}

func (d *Designer) onCanvasSelect(id string) {
	d.refreshParts() // a dialog comes into view with what is selected in it
	d.refreshInspector()
	d.ensureSchemaColumnHooks()
	d.refreshConnector(id)
	d.refreshVariants(d.currentSelectedNode())
	// The inspector already reflects the selection, so no shell note.
}

// refreshConnector updates the signal connector panel when the canvas
// selection changes. Synthetic selections (tab-header / tree-column
// IDs) route to the underlying real node so Connect lands on something
// it can enumerate signals for: a tab-header selection surfaces the
// parent TabView's signals; a tree-column selection surfaces the
// Tree's. Without this hop SetSource gets a synthetic ID, FindByID
// returns nil, and Connect goes blank.
func (d *Designer) refreshConnector(nodeID string) {
	if d.signalConnector == nil {
		return
	}
	if nodeID == "" || d.canvas == nil {
		d.signalConnector.SetSource("", "")
		return
	}
	node := d.canvas.SelectedNode()
	if node == nil {
		d.signalConnector.SetSource("", "")
		return
	}
	d.signalConnector.SetSource(node.ID, node.Type)
}

// refreshInspector replaces the inspector body's children with rows for
// the currently-selected node. Arms a fresh undo baseline.
func (d *Designer) refreshInspector() {
	if d.inspectorBody == nil {
		return
	}
	// Re-entrancy guard: an inspector-initiated prop edit calls
	// fireMutate() (to flip the canvas-dirty bit and update the tab
	// indicator), which routes back here via the NewCanvas onMutate
	// wiring. Rebuilding the panel mid-edit would destroy the live
	// NumberInput / TextInput the user is typing into. Canvas-side
	// mutations (add row, drag, rename) leave the flag false and so still
	// trigger a refresh.
	if d.inspectorEditing {
		return
	}
	// A ColorField's modal colour picker is a screen-rooted overlay, not part of
	// the inspector tree. Rebuilding the inspector while one is open (e.g. a
	// canvas mutation fires onMutate → here) discards the field that owns the
	// dialog: its OK then commits onto the detached field, the freshly-built
	// visible field never re-seeds, and its swatch keeps the old colour. Defer
	// the rebuild until the picker closes — the same protection inspectorEditing
	// gives a text field mid-keystroke.
	if inspectorHasOpenColorPicker(d.inspectorBody) {
		return
	}
	if d.canvas != nil {
		d.inspectorBaseline = d.canvas.Doc().Clone()
	}
	// The scaffold persists across selections — no ClearChildren. Chrome is
	// bound in place; only the dynamic slots are refilled (below).
	var node, parent *models.NodeJSON
	var live, liveParent core.Widget
	if d.canvas != nil {
		node = d.canvas.SelectedNode()
		if cn := d.canvas.FindCanvasNode(d.canvas.Selected()); cn != nil {
			live = cn.Widget
			if cn.ParentNodeID != "" {
				parent = d.canvas.Doc().FindByID(cn.ParentNodeID)
				if pcn := d.canvas.FindCanvasNode(cn.ParentNodeID); pcn != nil {
					liveParent = pcn.Widget
				}
			}
		}
	}
	editFn := func() {
		if d.canvas == nil {
			return
		}
		// Arm the re-entrancy guard BEFORE any work that can route back
		// through the NewCanvas onMutate wiring → refreshInspector. Both
		// RecordSnapshot (history-changed fires synchronously) and FireMutate
		// land on onMutate; without the guard already set, the first edit
		// rebuilds the inspector mid-keystroke and destroys the live
		// NumberInput / TextInput the user is typing into (focus lost, and a
		// half-finished value commits). See the matching guard at the top of
		// refreshInspector.
		d.inspectorEditing = true
		defer func() { d.inspectorEditing = false }()
		if d.inspectorBaseline != nil {
			d.canvas.RecordSnapshot(d.inspectorBaseline)
			d.inspectorBaseline = nil
		}
		d.canvas.RefreshSelectedWidget()
		d.canvas.FireMutate()
	}
	onRename := func(oldID, newID string) bool {
		if d.canvas == nil {
			return false
		}
		// Suppress the FireMutate→refreshInspector round-trip so the
		// focused ID text input isn't destroyed mid-keystroke.
		d.inspectorEditing = true
		ok := d.canvas.RenameNode(oldID, newID)
		d.inspectorEditing = false
		if !ok {
			return false
		}
		if d.mayWrite(d.canvas.Path) == nil {
			_ = d.fileStep(func() error { return renameInCompanionGoFile(d.canvas.Path, oldID, newID) })
		}
		// Naming a control after a column is how the record convention is
		// meant to be used. The panel showing the new binding waits for the
		// next inspector rebuild rather than forcing one here, because the
		// ID field still has focus and a rebuild would destroy it.
		seedRenamedRecordField(d.canvas.Doc(), d.registry, oldID, newID, d.schemaColumnsFor)
		return true
	}
	onConvert := func(id, newType string) {
		if d.canvas != nil {
			d.canvas.ConvertNodeType(id, newType)
		}
	}

	// Tab-header / no-selection are non-widget selections: the scaffold's fixed
	// chrome doesn't apply, so hide it and render the specialized body into the
	// custom-fields slot. A normal widget selection binds the persistent scaffold
	// in place. (Tree columns are authored in the configure-data wizard, not by
	// selecting a column on the canvas — see clickSelectionID.)
	if tabParent, idx, ok := d.selectedTabHeader(); ok {
		var liveTabParent core.Widget
		if cn := d.canvas.FindCanvasNode(tabParent.ID); cn != nil {
			liveTabParent = cn.Widget
		}
		var tabDoc *models.Document
		var tabCols func(table string) []schemaColumn
		if d.canvas != nil {
			tabDoc = d.canvas.Doc()
			tabCols = d.schemaColumnsFor
		}
		d.showSpecialInspectorBody(renderTabHeaderInspectorBodyCtx(tabDoc, tabCols, tabParent, idx, liveTabParent, editFn, d.clickFuncNames, func(id string) {
			if d.canvas != nil {
				d.canvas.SelectNode(id)
			}
		}))
		// Sync the persistent Inspector chrome to the rail's parent: the
		// special body owns the custom-fields slot, but header, gear,
		// variant combo, and Fields trees otherwise keep showing the
		// previous selection (stale gear + stale variant picker after a
		// rail click, persisting until an unrelated rebuild).
		if d.inspectorChrome != nil {
			d.inspectorChrome.SetOnChange(editFn)
			d.inspectorChrome.WindowDir = ""
			d.inspectorChrome.SetSelection(tabParent)
			d.inspectorChrome.SetRootSelected(d.isDocRoot(tabParent))
		}
	} else if node == nil {
		// Drain the last selection's chrome subscriptions, then let the inspector
		// render its own empty state (a hint + collapsed body).
		for _, u := range d.inspectorChromeUnsub {
			if u != nil {
				u()
			}
		}
		d.inspectorChromeUnsub = nil
		if d.inspectorChrome != nil {
			d.inspectorChrome.SetSelection(nil)
			// Empty the declared sections too. The scaffold persists across
			// selections, so a section body built for the last selection
			// otherwise stays on screen under the "select a widget" hint — a
			// live control still wired to a node the user is no longer looking
			// at.
			d.inspectorChrome.ClearSections()
		}
	} else {
		d.fillInspectorScaffold(node, parent, live, liveParent, editFn, onRename, onConvert)
		// fillInspectorScaffold binds the header/ID/variant chrome, but the Fields
		// and Style trees are bound to FieldsSource/StyleSource — reactive sources
		// that page from the inspector's own selected node. Hand it the selection so
		// they populate (and re-page when the variant changes).
		if d.inspectorChrome != nil {
			d.inspectorChrome.SetOnChange(editFn)
			// The MainWidget root's Window rows read the open project's
			// configs/window.json — feed the directory before the sources
			// page, and blank it for every other selection.
			if node != nil && parent == nil && node.Type == "MainWidget" {
				d.inspectorChrome.WindowDir = d.ProjectRoot()
			} else {
				d.inspectorChrome.WindowDir = ""
			}
			d.inspectorChrome.SetSelection(node)
			d.inspectorChrome.SetRootSelected(node != nil && parent == nil)
		}
	}
	d.inspectorBody.Repaint()
}

// fillInspectorScaffold binds the persistent glimmer scaffold to a selected
// widget node: the common chrome (type / ID / Variant) is bound in place and
// the declared sections take the selection's bodies via SetSections. The
// chrome's prior subscriptions are drained first — the widgets persist, so
// re-subscribing without draining would stack stale closures (see
// bindCommonChrome).
func (d *Designer) fillInspectorScaffold(node, parent *models.NodeJSON, live, liveParent core.Widget, editFn func(), onRename func(oldID, newID string) bool, onConvert func(id, newType string)) {
	root := d.inspectorBody
	for _, u := range d.inspectorChromeUnsub {
		if u != nil {
			u()
		}
	}
	d.inspectorChromeUnsub = bindCommonChrome(root, d.registry, node, live, onRename, onConvert, editFn)

	var fieldsDoc *models.Document
	var fieldsCols func(table string) []schemaColumn
	if d.canvas != nil {
		fieldsDoc = d.canvas.Doc()
		fieldsCols = d.schemaColumnsFor
	}
	secs := inspectorSectionsFor(fieldsDoc, fieldsCols, d.registry, node, parent, live, liveParent, editFn, d.clickFuncNames)
	// The data/record sections reveal follow-up combos on change (Record →
	// master → trigger), which needs the inspector rebuild editFn's
	// re-entrancy guard suppresses. These are click-driven combos, not
	// mid-keystroke text fields, so rebuilding after the guard clears is
	// safe — refresh explicitly once editFn returns.
	structEdit := func() { editFn(); d.refreshInspector() }
	// Inline Data source picker for a Tree/Table/List (needs Designer state,
	// so it lives here rather than in inspectorSectionsFor).
	if d.canvas != nil && dataReadyNodeType(node.Type) {
		if s := buildDataSourceSection(d.canvas.Doc(), node, d.queryTableNames(), structEdit); s != nil {
			secs.Data = s
		}
	}
	// Record scope: a container can bind to one row; a value-sink widget
	// inside a record scope binds a field to a column. Per-property
	// binds live in the Fields tree's free-solo cells (wired above),
	// not here. Both need Designer schema state, so they live here
	// alongside the Data source picker.
	if d.canvas != nil {
		doc := d.canvas.Doc()
		if s := buildRecordSection(doc, node, d.registry, d.queryTableNames(), d.schemaColumnsFor, structEdit); s != nil {
			secs.Record = s
		}
		if scope := enclosingRecordScope(doc, node.ID); scope != nil {
			cols := d.schemaColumnsFor(scope.QueryField())
			if s := buildFieldBindSection(doc, node, d.registry, scope, cols, d.schemaColumnsFor, structEdit); s != nil {
				secs.FieldBind = s
			}
		}
	}
	if d.inspectorChrome != nil {
		d.inspectorChrome.SetSections(secs)
		d.inspectorChrome.SetSyntheticProps(syntheticPropRows(node, live), func(ev inputs.PropertyEdited) {
			if applySyntheticEdit(node, ev) {
				editFn()
			}
		})
	}
	// Sizing and Style are NOT filled here: both are rows in the Inspector's own
	// Fields / Style trees, paged from FieldsSource / StyleSource against the
	// selection this function's caller hands over. The scaffold used to carry an
	// "ip-sizing" / "ip-style" Accordion each and fill them from
	// buildSizeSection / buildStyleSection; those accordions no longer exist in
	// inspector.glimmer.go, so the lookups resolved to nil and the branches were
	// inert.
}

// showSpecialInspectorBody hides the scaffold's fixed chrome (type / ID /
// Variant) — which doesn't apply to a special (non-widget) selection like a
// tab header — empties the per-widget sections, and renders the standalone
// body into the declared special section.
func (d *Designer) showSpecialInspectorBody(body core.Widget) {
	root := d.inspectorBody
	for _, u := range d.inspectorChromeUnsub {
		if u != nil {
			u()
		}
	}
	d.inspectorChromeUnsub = nil
	for _, id := range []string{"ip-header", "ip-header-convert", "ip-id-input", "ed_fld_Variant"} {
		setVisibleByID(root, id, false)
	}
	if d.inspectorChrome != nil {
		d.inspectorChrome.ShowSpecialSection(body)
	}
}

// inspectorHasOpenColorPicker reports whether any ColorField in the inspector
// subtree currently has its modal picker open — the signal refreshInspector
// uses to defer a rebuild that would orphan a field mid-pick.
func inspectorHasOpenColorPicker(w core.Widget) bool {
	if w == nil {
		return false
	}
	if cf, ok := w.(*inputs.ColorField); ok && cf.DialogOpen() {
		return true
	}
	for _, ch := range w.Children() {
		if inspectorHasOpenColorPicker(ch) {
			return true
		}
	}
	return false
}

// clearInspectorBaseline disarms the inspector undo baseline.
func (d *Designer) clearInspectorBaseline() { d.inspectorBaseline = nil }

// ActiveCanvas returns the currently-active canvas, or nil if no tab is open.
func (d *Designer) ActiveCanvas() *widgets.Canvas { return d.canvas }

// CanvasTabs returns the TabView of open canvases.
func (d *Designer) CanvasTabs() *inputs.TabView { return d.canvasTabs }

// RefreshInspector forces a re-render of the inspector panel against the
// currently-selected node.
func (d *Designer) RefreshInspector() { d.refreshInspector() }

// ClearInspectorBaseline disarms the inspector undo baseline. Called by
// undo/redo after they refresh so a freshly-armed baseline doesn't turn
// the next edit into a redundant step against a state just navigated to
// via undo.
func (d *Designer) ClearInspectorBaseline() { d.clearInspectorBaseline() }

// RefreshCanvasDirtyTab toggles the dirty badge on tab idx.
func (d *Designer) RefreshCanvasDirtyTab(idx int) { d.refreshCanvasDirtyTab(idx) }
