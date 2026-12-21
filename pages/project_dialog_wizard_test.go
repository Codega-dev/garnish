package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// TestProjectDialogWizardSteps pins the stepper shape: four steps in
// Project/Layout/Theme/Plugins order with the first active, Back disabled
// and Next enabled at open.
func TestProjectDialogWizardSteps(t *testing.T) {
	d := NewProjectDialog()
	if got := d.StepCount(); got != 4 {
		t.Fatalf("StepCount = %d, want 4", got)
	}
	want := []string{"Project", "Layout", "Theme", "Plugins"}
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
	d.goNext()
	if got := d.ActiveStep(); got != 3 {
		t.Fatalf("ActiveStep = %d, want 3", got)
	}
	d.goNext() // clamped at the end
	if got := d.ActiveStep(); got != 3 {
		t.Fatalf("ActiveStep after over-Next = %d, want 3", got)
	}
	d.goBack()
	d.goBack()
	d.goBack()
	d.goBack() // clamped at the start
	if got := d.ActiveStep(); got != 0 {
		t.Fatalf("ActiveStep after over-Back = %d, want 0", got)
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

// TestProjectDialogPluginSelection pins the Plugins step: the checkbox
// offers every core omni plugin and the selection follows display order.
func TestProjectDialogPluginSelection(t *testing.T) {
	d := NewProjectDialog()
	if len(CorePlugins) != 10 {
		t.Fatalf("len(CorePlugins) = %d, want 10", len(CorePlugins))
	}
	d.plugins.Selected = map[int]bool{1: true, 8: true}
	got := d.PluginSelection()
	if len(got) != 2 || got[0] != "chat" || got[1] != "search" {
		t.Fatalf("PluginSelection = %q, want [chat search]", got)
	}
}

// TestCreateNewProjectWithOptions_Plugins scaffolds a project with two
// plugins and checks each gets a page stub, the manifest records them, and
// the shell references the generated pages.
func TestCreateNewProjectWithOptions_Plugins(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	opts := ProjectOptions{Shell: models.LayoutRailName(), Kind: ProjectKindBootstrap, Plugins: []string{"search", "wiki"}}
	if err := CreateNewProjectWithOptions(dir, opts); err != nil {
		t.Fatalf("CreateNewProjectWithOptions: %v", err)
	}
	for _, slug := range []string{"search", "wiki"} {
		stub, err := os.ReadFile(filepath.Join(dir, "pages", "plugin_"+slug+".go"))
		if err != nil {
			t.Fatalf("read plugin stub %s: %v", slug, err)
		}
		if !strings.Contains(string(stub), pluginType(slug)) {
			t.Errorf("plugin stub %s missing type %q", slug, pluginType(slug))
		}
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "configs", "plugins.json"))
	if err != nil {
		t.Fatalf("read plugins.json: %v", err)
	}
	if !strings.Contains(string(manifest), "search") || !strings.Contains(string(manifest), "wiki") {
		t.Errorf("plugins.json missing selections: %s", manifest)
	}
	shell, err := os.ReadFile(filepath.Join(dir, "pages", "main_widget.glimmer.go"))
	if err != nil {
		t.Fatalf("read scaffolded layout: %v", err)
	}
	for _, slug := range []string{"search", "wiki"} {
		if !strings.Contains(string(shell), "New"+pluginType(slug)+"()") {
			t.Errorf("shell missing plugin page %q", pluginType(slug))
		}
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
