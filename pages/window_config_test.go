package pages

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWindowConfig_RoundTrip lives with the encoding it pins:
// app/models/windowconfig's round-trip test. What remains here is the
// scaffold/patch surface: the loader file, the main.go wiring, and the
// existing-project upgrade.

const oldShapeMainGo = `package main

import (
	"pages"
)

func main() {
	mainWidget := pages.NewMainWidget()
	mw := mainwindow.NewMainWindow(mainWidget)
	const restoredW, restoredH = 1024, 768
	mw.MeasureAndLayout(restoredW, restoredH)
	ebiten.SetWindowSize(restoredW, restoredH)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
}
`

// TestPatchProjectMainGo pins the existing-project upgrade: a
// scaffold-shaped main.go is rewired to the window.json loader, the loader
// file is written (and parses), a second run reports no-op, and a diverged
// main.go is left alone.
func TestPatchProjectMainGo(t *testing.T) {
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "cmd", "proj", "main.go")
	if err := os.MkdirAll(filepath.Dir(mainPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mainPath, []byte(oldShapeMainGo), 0o644); err != nil {
		t.Fatal(err)
	}

	patched, err := PatchProjectMainGo(dir)
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	if !patched {
		t.Fatal("scaffold-shaped main.go was not patched")
	}
	src, err := os.ReadFile(mainPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"pages.ProjectWindow()",
		"ebiten.SetFullscreen(true)",
		"ebiten.SetWindowSize(restoredW, restoredH)",
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("patched main.go missing %q", want)
		}
	}
	if strings.Contains(string(src), "const restoredW, restoredH") {
		t.Error("patched main.go still carries fixed window constants")
	}
	loader, err := os.ReadFile(filepath.Join(dir, "pages", "project_window.go"))
	if err != nil {
		t.Fatalf("project_window.go not written: %v", err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "project_window.go", loader, 0); err != nil {
		t.Errorf("project_window.go does not parse: %v", err)
	}

	again, err := PatchProjectMainGo(dir)
	if err != nil {
		t.Fatalf("second patch: %v", err)
	}
	if again {
		t.Error("second patch should report no-op once rewired")
	}

	if err := os.WriteFile(mainPath, []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	diverged, err := PatchProjectMainGo(dir)
	if err != nil {
		t.Fatalf("diverged patch: %v", err)
	}
	if diverged {
		t.Error("diverged main.go must be left alone")
	}
}

// TestScaffold_WritesWindowLoader pins the new-project shape: the loader
// file ships, parses, and main.go reads the window through it.
func TestScaffold_WritesWindowLoader(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	if err := CreateNewProjectWithShell(dir, ShellSidebar); err != nil {
		t.Fatalf("scaffold: %v", err)
	}
	loader, err := os.ReadFile(filepath.Join(dir, "pages", "project_window.go"))
	if err != nil {
		t.Fatalf("scaffolded project_window.go missing: %v", err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "project_window.go", loader, 0); err != nil {
		t.Errorf("scaffolded project_window.go does not parse: %v", err)
	}
	var mainGo string
	mains, _ := filepath.Glob(filepath.Join(dir, "cmd", "*", "main.go"))
	for _, p := range mains {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		mainGo = string(raw)
	}
	for _, want := range []string{"pages.ProjectWindow()", "windowFullscreen", "func ProjectWindow"} {
		if !strings.Contains(mainGo+string(loader), want) {
			t.Errorf("scaffolded project missing %q", want)
		}
	}
}

// TestProjectRootForDoc pins the save-hook addressing: a page file under
// pages/ resolves to the project root; anything else resolves nowhere so
// the window-main patch never touches stray files.
func TestProjectRootForDoc(t *testing.T) {
	if got := projectRootForDoc(filepath.Join("proj", "pages", "main_widget.glimmer.go")); got != "proj" {
		t.Errorf("pages doc root = %q, want proj", got)
	}
	if got := projectRootForDoc(filepath.Join("proj", "widgets", "card.glimmer.go")); got != "" {
		t.Errorf("non-pages doc root = %q, want empty", got)
	}
}

// TestScaffoldMainGo_Parses guards the main.go template itself: it must
// stay syntactically valid Go as the window block evolves.
func TestScaffoldMainGo_Parses(t *testing.T) {
	if _, err := parser.ParseFile(token.NewFileSet(), "main.go", []byte(newProjectMainGo), 0); err != nil {
		t.Errorf("newProjectMainGo does not parse: %v", err)
	}
}
