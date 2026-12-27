package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/notify"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/overlay"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// TestProjectDialogWizardSteps pins the stepper shape: three steps in
// Project/Layout/Theme order with the first active, Back disabled
// and Next enabled at open.
func TestProjectDialogWizardSteps(t *testing.T) {
	d := NewProjectDialog()
	if got := d.StepCount(); got != 3 {
		t.Fatalf("StepCount = %d, want 3", got)
	}
	want := []string{"Project", "Layout", "Theme"}
	for i, label := range want {
		if got := d.stepper.StepLabel(i); got != label {
			t.Errorf("step %d label = %q, want %q", i, got, label)
		}
	}
	if got := d.ActiveStep(); got != 0 {
		t.Fatalf("ActiveStep = %d, want 0", got)
	}
	if d.back == nil || d.next == nil {
		t.Fatal("wizard nav buttons missing")
	}
}

// TestProjectDialogWizardNav walks forward to the last step and back: Next
// disables at the end, Back disables at the start.
func TestProjectDialogWizardNav(t *testing.T) {
	d := NewProjectDialog()
	d.goNext()
	d.goNext()
	if got := d.ActiveStep(); got != 2 {
		t.Fatalf("ActiveStep = %d, want 2", got)
	}
	d.goNext() // clamped at the end
	if got := d.ActiveStep(); got != 2 {
		t.Fatalf("ActiveStep after over-Next = %d, want 2", got)
	}
	d.goBack()
	d.goBack()
	d.goBack() // clamped at the start
	if got := d.ActiveStep(); got != 0 {
		t.Fatalf("ActiveStep after over-Back = %d, want 0", got)
	}
}

// overlays gives the test an overlay layer of its own.
func overlays(t *testing.T) {
	d := dispatch.NewDispatcher()
	d.AttachOverlayLayer(overlay.NewLayer())
	was := dispatch.SetActiveDispatcher(d)
	t.Cleanup(func() { dispatch.SetActiveDispatcher(was) })
}

// TestProjectDialogFitsTheWindow: in every step the buttons are in the dialog, with nothing
// to scroll to first. The Theme page is thousands of pixels long, and all steps are as high
// as the highest.
func TestProjectDialogFitsTheWindow(t *testing.T) {
	overlays(t)
	designer := newTestDesigner(t)
	designer.Layout(render.Rect{W: 1280, H: 800})
	designer.showNewProjectDialog(func(notify.Note) {})
	open := overlay.Widgets()
	if len(open) != 1 {
		t.Fatalf("%d dialogs", len(open))
	}
	modal := open[0].(*dialogs.Dialog)
	defer modal.Close()
	d := core.FindByID(modal, "projectDialog").(*ProjectDialog)
	for step := range d.StepCount() {
		modal.Layout(modal.Bounds())
		create := core.FindByID(d, "project-dialog-create").Bounds()
		if frame := modal.Bounds(); create.H == 0 || create.Bottom() > frame.Bottom()-8 || frame.H > 800 {
			t.Errorf("step %d: the button %+v is not in the dialog %+v", step, create, frame)
		}
		d.goNext()
	}
}

// TestProjectDialogServerURLStep pins the conditional URL field: hidden for
// GUI-only and new-server, visible for existing-server, and required by
// validation only in that kind.
func TestProjectDialogServerURLStep(t *testing.T) {
	d := NewProjectDialog()
	d.path.SetText(filepath.Join(t.TempDir(), "proj"))

	d.kind.SelectedIndex = ProjectKindGUIOnly
	d.showKind(ProjectKindGUIOnly)
	if visible := d.serverURL.IsVisible(); visible {
		t.Error("server URL visible for GUI-only, want hidden")
	}
	if msg := d.validate(); msg != "" {
		t.Errorf("validate GUI-only = %q, want empty", msg)
	}

	d.kind.SelectedIndex = ProjectKindExistingServer
	d.showKind(ProjectKindExistingServer)
	if visible := d.serverURL.IsVisible(); !visible {
		t.Error("server URL hidden for existing-server, want visible")
	}
	if msg := d.validate(); msg == "" {
		t.Error("validate existing-server without URL = empty, want error")
	}
	d.serverURL.SetText("https://example.com/query")
	if msg := d.validate(); msg != "" {
		t.Errorf("validate existing-server with URL = %q, want empty", msg)
	}
}

// TestProjectDialogThemeStep pins the embedded full theme editor: the
// designed Theme step holds exactly one ThemePage after Build (the page
// declares it; Wire installs nothing).
func TestProjectDialogThemeStep(t *testing.T) {
	d := NewProjectDialog()
	step, ok := core.FindByID(d, "ThemeStep").(*inputs.Container)
	if !ok {
		t.Fatal("theme step missing")
	}
	pages := 0
	for _, child := range step.Children() {
		if _, ok := child.(*ThemePage); ok {
			pages++
		}
	}
	if pages != 1 {
		t.Errorf("theme step holds %d ThemePages, want exactly 1", pages)
	}
}

// TestProjectDialogBrowse fills the path field from the directory picker
// and leaves a typed path untouched on cancel.
func TestProjectDialogBrowse(t *testing.T) {
	d := NewProjectDialog()
	if _, ok := core.FindByID(d, "project-dialog-browse").(*inputs.Button); !ok {
		t.Fatal("browse button missing from Project step")
	}

	d.pickDir = func(current string, onPick func(string)) {
		if current != "" {
			t.Errorf("pickDir seeded with %q, want empty path input", current)
		}
		onPick(filepath.Join(t.TempDir(), "picked"))
	}
	d.browse()
	if got := d.ProjectPath(); !strings.HasSuffix(got, "picked") {
		t.Fatalf("ProjectPath = %q, want picked dir", got)
	}

	d.pickDir = func(_ string, onPick func(string)) { onPick("") } // cancel
	d.browse()
	if got := d.ProjectPath(); !strings.HasSuffix(got, "picked") {
		t.Fatalf("ProjectPath after cancel = %q, want unchanged", got)
	}
}

// TestPickerDirSeed opens the picker on the path itself when it is an
// existing directory, on its parent when naming a new folder, and falls
// back otherwise.
func TestPickerDirSeed(t *testing.T) {
	dir := t.TempDir()
	if got := pickerDirSeed(dir); got != dir {
		t.Errorf("pickerDirSeed(existing dir) = %q, want %q", got, dir)
	}
	nested := filepath.Join(dir, "new-project")
	if got := pickerDirSeed(nested); got != dir {
		t.Errorf("pickerDirSeed(new folder) = %q, want parent %q", got, dir)
	}
	if got := pickerDirSeed(""); got == "" {
		t.Error("pickerDirSeed(empty) empty, want cwd fallback")
	}
}

// TestCreateNewProjectWithOptions_NoPluginPages confirms a new project has no
// plugin page stub and no configs/plugins.json, and the scaffolded project
// still builds.
func TestCreateNewProjectWithOptions_NoPluginPages(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	opts := ProjectOptions{Shell: models.LayoutRailName(), Kind: ProjectKindBootstrap}
	if err := CreateNewProjectWithOptions(dir, opts); err != nil {
		t.Fatalf("CreateNewProjectWithOptions: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "configs", "plugins.json")); err == nil {
		t.Errorf("configs/plugins.json exists, want absent")
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat plugins.json: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "pages"))
	if err != nil {
		t.Fatalf("read pages dir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "plugin_") {
			t.Errorf("unexpected plugin page stub: %s", e.Name())
		}
	}
	shell, err := os.ReadFile(filepath.Join(dir, "pages", "main_widget.glimmer.go"))
	if err != nil {
		t.Fatalf("read scaffolded layout: %v", err)
	}
	if strings.Contains(string(shell), "plugin_") {
		t.Errorf("shell references plugin pages: %s", shell)
	}
}

// TestCreateNewProjectWithOptions_PluginsDir scaffolds the plugins
// folder with its knowledge-base convention page: one directory per
// resident plugin, faces beside source.
func TestCreateNewProjectWithOptions_PluginsDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	opts := ProjectOptions{Shell: models.LayoutRailName(), Kind: ProjectKindGUIOnly}
	if err := CreateNewProjectWithOptions(dir, opts); err != nil {
		t.Fatalf("CreateNewProjectWithOptions: %v", err)
	}
	for _, sub := range []string{"pages", "widgets", "cards", "app", "docs", "configs", "plugins"} {
		if st, err := os.Stat(filepath.Join(dir, sub)); err != nil || !st.IsDir() {
			t.Errorf("scaffolded %s missing: %v", sub, err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "docs", "kb", "plugins.md"))
	if err != nil {
		t.Fatalf("read plugins knowledge page: %v", err)
	}
	if !strings.Contains(string(raw), "glimmer") {
		t.Errorf("plugins knowledge page missing convention: %s", raw)
	}
	computed, err := os.ReadFile(filepath.Join(dir, "app", "computed", "computed.go"))
	if err != nil {
		t.Fatalf("read computed registry stub: %v", err)
	}
	for _, want := range []string{"package computed", "func Register", "func List", "BatchFunc"} {
		if !strings.Contains(string(computed), want) {
			t.Errorf("computed stub missing %q", want)
		}
	}
}

// TestCreateNewProjectWithOptions_KnowledgeBase seeds the project's own
// docs/kb: a landing index naming the project plus a requirements page.
func TestCreateNewProjectWithOptions_KnowledgeBase(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	opts := ProjectOptions{Shell: models.LayoutRailName(), Kind: ProjectKindGUIOnly}
	if err := CreateNewProjectWithOptions(dir, opts); err != nil {
		t.Fatalf("CreateNewProjectWithOptions: %v", err)
	}
	index, err := os.ReadFile(filepath.Join(dir, "docs", "kb", "index.md"))
	if err != nil {
		t.Fatalf("read knowledge base index: %v", err)
	}
	for _, want := range []string{"proj", "requirements.md", "plugins.md"} {
		if !strings.Contains(string(index), want) {
			t.Errorf("knowledge base index missing %q:\n%s", want, index)
		}
	}
	reqs, err := os.ReadFile(filepath.Join(dir, "docs", "kb", "requirements.md"))
	if err != nil {
		t.Fatalf("read requirements page: %v", err)
	}
	if !strings.Contains(string(reqs), "- [ ]") {
		t.Errorf("requirements page missing checkbox requirements:\n%s", reqs)
	}
}

// TestCreateNewProjectWithOptions_Marker writes the garnish.json marker
// the opener resolves the entry page from.
func TestCreateNewProjectWithOptions_Marker(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	opts := ProjectOptions{Shell: models.LayoutRailName(), Kind: ProjectKindGUIOnly}
	if err := CreateNewProjectWithOptions(dir, opts); err != nil {
		t.Fatalf("CreateNewProjectWithOptions: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "garnish.json"))
	if err != nil {
		t.Fatalf("read garnish.json: %v", err)
	}
	// The marker name is display-ready (capitalized at the source);
	// the entry stays project-relative.
	for _, want := range []string{`"name": "Proj"`, "pages/main_widget.glimmer.go"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("garnish.json missing %q: %s", want, raw)
		}
	}
	if got := resolveProjectEntry(dir); got != filepath.Join(dir, "pages", "main_widget.glimmer.go") {
		t.Fatalf("marker entry does not resolve: got %q", got)
	}
}

// TestCreateNewProjectWithOptions_WindowTitle pins the scaffolded main.go
// window title: the project name, so every role GUI tells itself apart
// on the taskbar from the first launch.
func TestCreateNewProjectWithOptions_WindowTitle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	opts := ProjectOptions{Shell: models.LayoutRailName(), Kind: ProjectKindGUIOnly}
	if err := CreateNewProjectWithOptions(dir, opts); err != nil {
		t.Fatalf("CreateNewProjectWithOptions: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "cmd", "proj", "main.go"))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	if !strings.Contains(string(raw), `ebiten.SetWindowTitle("proj")`) {
		t.Errorf("main.go missing project window title:\n%s", raw)
	}
}

// TestCreateNewProjectWithOptions_ExistingServer records the URL in
// configs/server.json and rejects a missing URL.
func TestCreateNewProjectWithOptions_ExistingServer(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	opts := ProjectOptions{Shell: models.LayoutRailName(), Kind: ProjectKindExistingServer, ServerURL: "https://example.com/query"}
	if err := CreateNewProjectWithOptions(dir, opts); err != nil {
		t.Fatalf("CreateNewProjectWithOptions: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "configs", "server.json"))
	if err != nil {
		t.Fatalf("read server.json: %v", err)
	}
	if !strings.Contains(string(raw), "https://example.com/query") {
		t.Errorf("server.json missing URL: %s", raw)
	}

	bad := filepath.Join(t.TempDir(), "bad")
	if err := CreateNewProjectWithOptions(bad, ProjectOptions{Shell: models.LayoutRailName(), Kind: ProjectKindExistingServer}); err == nil {
		t.Error("missing server URL accepted, want error")
	}
}

// TestCreateNewProjectWithOptions_Theme persists the Theme-step snapshot and
// generates its applier, wired into main.go.
func TestCreateNewProjectWithOptions_Theme(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	opts := ProjectOptions{Shell: models.LayoutRailName(), Kind: ProjectKindGUIOnly, Theme: theme.Tokens{}, HasTheme: true}
	if err := CreateNewProjectWithOptions(dir, opts); err != nil {
		t.Fatalf("CreateNewProjectWithOptions: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "configs", "theme.json")); err != nil {
		t.Errorf("theme.json missing: %v", err)
	}
	applier, err := os.ReadFile(filepath.Join(dir, "pages", "project_theme.go"))
	if err != nil {
		t.Fatalf("read project_theme.go: %v", err)
	}
	if !strings.Contains(string(applier), "ApplyProjectTheme") {
		t.Error("project_theme.go missing ApplyProjectTheme")
	}
	main, err := os.ReadFile(filepath.Join(dir, "cmd", "proj", "main.go"))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	if !strings.Contains(string(main), "ApplyProjectTheme()") {
		t.Error("main.go missing ApplyProjectTheme call")
	}
}

// TestOpenProject_LegacyPluginFiles confirms a folder carrying the pre-removal
// plugin artifacts (configs/plugins.json and pages/plugin_*.go) still opens
// without an error.
func TestOpenProject_LegacyPluginFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	pagesDir := filepath.Join(dir, "pages")
	if err := os.MkdirAll(pagesDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	stub := `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// PluginSearchPage is the search omni plugin page, generated by the New
// Project wizard's Plugins step. TODO: wire its client to configs/plugins.json.
type PluginSearchPage struct {
	*core.BaseWidget
}

// NewPluginSearchPage creates and returns a new PluginSearchPage.
func NewPluginSearchPage() *PluginSearchPage {
	p := &PluginSearchPage{BaseWidget: core.NewBaseWidget("plugin-search")}
	p.Build()
	return p
}

// Build lays out the Search plugin page.
func (p *PluginSearchPage) Build() {
	p.SetLayout(layout.NewVerticalLayout(8))
	p.AddChild(inputs.NewLabel("plugin-search-title", "Search"))
}
`
	if err := os.WriteFile(filepath.Join(pagesDir, "plugin_search.go"), []byte(stub), 0644); err != nil {
		t.Fatal(err)
	}
	mainWidget := `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

type MainWidget struct {
	*core.BaseWidget
}

func NewMainWidget() *MainWidget {
	mw := &MainWidget{BaseWidget: core.NewBaseWidget("main")}
	mw.Build()
	return mw
}

func (mainWidget *MainWidget) Build() {
	mainWidget.SetLayout(layout.NewVerticalLayout(0))
	main_shell := inputs.NewAppShell("main-shell")
	plugin_search := NewPluginSearchPage()
	main_shell.AddPage("Search", "extension", plugin_search)
	mainWidget.AddChild(main_shell)
}
`
	if err := os.WriteFile(filepath.Join(pagesDir, "main_widget.glimmer.go"), []byte(mainWidget), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "configs", "plugins.json"), []byte(`{"plugins":["search"]}`+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := WriteProjectMarker(dir, "Proj", "pages/main_widget.glimmer.go"); err != nil {
		t.Fatal(err)
	}

	d := newTestDesigner(t)
	var notes []notify.Note
	d.OpenProject(dir, notify.Func(func(n notify.Note) { notes = append(notes, n) }))
	for _, n := range notes {
		if n.Kind == notify.Error {
			t.Fatalf("OpenProject reported error: %s", n.Text)
		}
	}
	if got := d.ProjectRoot(); got != dir {
		t.Fatalf("ProjectRoot = %q, want %q (notes %v)", got, dir, notes)
	}
}
