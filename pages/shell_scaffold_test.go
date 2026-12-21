package pages

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// scaffoldProject scaffolds a project wearing variant into a fresh temp dir
// and returns its path and its main_widget.glimmer.go source.
func scaffoldProject(t *testing.T, variant string) (string, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "proj")
	if err := CreateNewProjectWithShell(dir, variant); err != nil {
		t.Fatalf("CreateNewProjectWithShell(%s): %v", variant, err)
	}
	src, err := os.ReadFile(filepath.Join(dir, "pages", "main_widget.glimmer.go"))
	if err != nil {
		t.Fatalf("read scaffolded layout (%s): %v", variant, err)
	}
	return dir, string(src)
}

// parseScaffoldDoc parses a scaffolded project's main_widget.glimmer.go.
func parseScaffoldDoc(t *testing.T, dir string) *models.Document {
	t.Helper()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse(filepath.Join(dir, "pages", "main_widget.glimmer.go"), reg)
	if err != nil {
		t.Fatalf("parse scaffolded layout: %v", err)
	}
	return doc
}

// TestScaffoldEachShellVariant scaffolds one project per AppShell variant:
// the layout file is an inputs.AppShell wearing that variant over the same
// pages, the root parses back as an AppShell node carrying that variant, and
// the scaffolded pages package builds.
func TestScaffoldEachShellVariant(t *testing.T) {
	variants := models.AppShellVariants()
	if len(variants) != 6 {
		t.Fatalf("AppShell variants = %d, want 6", len(variants))
	}
	for _, v := range variants {
		t.Run(v.Kind, func(t *testing.T) {
			dir, src := scaffoldProject(t, v.Kind)
			for _, want := range []string{
				`inputs.NewAppShell("main-shell")`,
				`catalog.ApplyVariant(main_shell, "AppShell", "` + v.Kind + `")`,
				`main_shell.AddPage("Home"`, `main_shell.AddPage("Settings"`,
				"mainWidget.SetLayout(layout.", "SetStretch(1, 1)",
				"home-page", "settings-page",
			} {
				if !strings.Contains(src, want) {
					t.Errorf("%s layout missing %q", v.Kind, want)
				}
			}
			doc := parseScaffoldDoc(t, dir)
			shell := findAppShell(&doc.Root)
			if shell == nil {
				t.Fatalf("%s: parsed root has no AppShell node", v.Kind)
			}
			if got, _ := shell.Props["VariantName"].(string); got != v.Kind {
				t.Errorf("%s: AppShell VariantName = %q", v.Kind, got)
			}
			if got := models.DetectMainWidgetLayout(&doc.Root); got != v.Kind {
				t.Errorf("%s: DetectMainWidgetLayout = %q", v.Kind, got)
			}
			if len(shell.Children) != 2 {
				t.Errorf("%s: AppShell pages = %d, want 2", v.Kind, len(shell.Children))
			}
			buildScaffoldPages(t, dir)
		})
	}
}

// buildScaffoldPages compiles the whole scaffolded project (its pages package and cmd main, go build ./pages/ ./cmd/...) in its
// temp dir. The root project.go is the emitted model — `package main` with no
// main function — so it is data for the designer, not a build target., against this module's dependency set (the scaffold carries no
// go.mod of its own until the project is opened).
func buildScaffoldPages(t *testing.T, dir string) {
	t.Helper()
	mod, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(mod), "\n") {
		switch {
		case strings.HasPrefix(line, "module "):
			line = "module scaffold"
		case strings.HasPrefix(line, "replace ") && strings.Contains(line, "=> ../"):
			i := strings.Index(line, "=> ../")
			abs, err := filepath.Abs(filepath.Join("..", line[i+len("=> "):]))
			if err != nil {
				t.Fatal(err)
			}
			line = line[:i] + "=> " + abs
		}
		out = append(out, line)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(strings.Join(out, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile("../go.sum")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.sum"), sum, 0o644); err != nil {
		t.Fatal(err)
	}
	// The scaffold's cmd main.go imports its pages package by the bare name
	// "pages" (the module path is settled when the project is opened); point
	// it at this temp module so the whole tree compiles.
	mains, err := filepath.Glob(filepath.Join(dir, "cmd", "*", "main.go"))
	if err != nil || len(mains) == 0 {
		t.Fatalf("scaffold has no cmd/*/main.go: %v", err)
	}
	for _, m := range mains {
		b, err := os.ReadFile(m)
		if err != nil {
			t.Fatal(err)
		}
		b = bytes.Replace(b, []byte("\t\"pages\"\n"), []byte("\t\"scaffold/pages\"\n"), 1)
		if err := os.WriteFile(m, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "build", "./pages/", "./cmd/...")
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./pages/ ./cmd/... in the scaffold: %v\n%s", err, b)
	}
}

// TestCreateNewProject_DefaultsToRail keeps the legacy entry point on the
// rail variant.
func TestCreateNewProject_DefaultsToRail(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	if err := CreateNewProject(dir); err != nil {
		t.Fatalf("CreateNewProject: %v", err)
	}
	src, err := os.ReadFile(filepath.Join(dir, "pages", "main_widget.glimmer.go"))
	if err != nil {
		t.Fatalf("read scaffolded layout: %v", err)
	}
	if !strings.Contains(string(src), `"AppShell", "`+models.LayoutRailName()+`")`) {
		t.Error("default project is not the rail variant")
	}
}

// TestProjectDialog_ShellPicker pins the layout choice: the options are
// glimmer's AppShell variants as listed, rail by default, each index yields
// its own variant, and rail when the radio is absent.
func TestProjectDialog_ShellPicker(t *testing.T) {
	d := NewProjectDialog()
	if got := d.Shell(); got != models.LayoutRailName() {
		t.Fatalf("default Shell = %q, want %q", got, models.LayoutRailName())
	}
	variants := glimcat.Variants("AppShell")
	if len(variants) != 6 || len(d.shell.Options) != len(variants) {
		t.Fatalf("picker lists %d options for %d variants", len(d.shell.Options), len(variants))
	}
	for i, want := range variants {
		d.shell.SelectedIndex = i
		if got := d.Shell(); got != want {
			t.Fatalf("Shell at %d = %q, want %q", i, got, want)
		}
		if d.shell.Options[i] != want {
			t.Errorf("option %d = %q, want %q", i, d.shell.Options[i], want)
		}
	}
	d.shell = nil
	if got := d.Shell(); got != models.LayoutRailName() {
		t.Fatalf("nil-radio Shell = %q, want rail", got)
	}
}

// TestScaffoldRoundTripByteIdentical is the designer round-trip over a
// scaffolded main_widget: reading the layout file and writing it back
// unchanged reproduces the bytes, for every variant (the AppShell, AddPage and area
// edges all survive).
func TestScaffoldRoundTripByteIdentical(t *testing.T) {
	for _, v := range models.AppShellVariants() {
		t.Run(v.Kind, func(t *testing.T) {
			_, src := scaffoldProject(t, v.Kind)
			doc, reg := parseGlimmerSource(t, src)
			path := filepath.Join(t.TempDir(), "main_widget.glimmer.go")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := gowrite.Build(path, doc, reg, "pages")
			if err != nil {
				t.Fatalf("gowrite.Build: %v", err)
			}
			if string(out) != src {
				t.Errorf("round trip changed the scaffolded layout.\n--- before ---\n%s\n--- after ---\n%s", src, out)
			}
		})
	}
}
