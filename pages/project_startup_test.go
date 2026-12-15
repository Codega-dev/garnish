package pages

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"example.com/garnish/app/session"
	"example.com/garnish/app/supervise"
)

// seedStartupProject creates a minimal project dir with a garnish.json
// marker and one page so isProjectDir accepts it.
func seedStartupProject(t *testing.T, parent, name, markerName string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	pagesDir := filepath.Join(dir, "pages")
	if err := os.MkdirAll(pagesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(pagesDir, "main_widget.glimmer.go")
	if err := os.WriteFile(entry, []byte("package pages"), 0o644); err != nil {
		t.Fatal(err)
	}
	marker := `{"version":1,"name":` + strconv.Quote(markerName) + `,"entry":"pages/main_widget.glimmer.go"}`
	if err := os.WriteFile(filepath.Join(dir, "garnish.json"), []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestParseStartupProject pins the argv forms: flag, = form, and the
// positional shorthand, with the flag winning.
func TestParseStartupProject(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"empty", nil, ""},
		{"long flag", []string{"--project", "codega"}, "codega"},
		{"short flag", []string{"-project", "codega"}, "codega"},
		{"long equals", []string{"--project=codega"}, "codega"},
		{"short equals", []string{"-project=codega"}, "codega"},
		{"positional", []string{"codega"}, "codega"},
		{"flag wins", []string{"other", "--project", "codega"}, "codega"},
		{"ignores unknown flags", []string{"--wat", "codega"}, "codega"},
		{"dash dash", []string{"--", "codega"}, "codega"},
	}
	for _, c := range cases {
		if got := ParseStartupProject(c.args); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

// TestResolveStartupProject_Path confirms a full directory path opens
// directly without consulting the session.
func TestResolveStartupProject_Path(t *testing.T) {
	base := t.TempDir()
	dir := seedStartupProject(t, base, "codega", "codega")
	if got, err := ResolveStartupProject(dir, session.State{}); err != nil || got == "" {
		t.Fatalf("dir spec: got %q, err %v", got, err)
	}
}

// TestResolveStartupProject_FileInside confirms a file path (the "full
// file path" the feature replaces) resolves to its project.
func TestResolveStartupProject_FileInside(t *testing.T) {
	base := t.TempDir()
	dir := seedStartupProject(t, base, "codega", "codega")
	file := filepath.Join(dir, "pages", "main_widget.glimmer.go")
	got, err := ResolveStartupProject(file, session.State{})
	if err != nil {
		t.Fatalf("file spec: %v", err)
	}
	if got != dir && filepath.Clean(got) != filepath.Clean(dir) {
		t.Fatalf("file spec: got %q want %q", got, dir)
	}
}

// TestResolveStartupProject_Name confirms a remembered project opens by
// folder name and by its garnish.json name, case-insensitively.
func TestResolveStartupProject_Name(t *testing.T) {
	base := t.TempDir()
	garnishDir := seedStartupProject(t, base, "garnish", "garnish")
	codegaDir := seedStartupProject(t, base, "codega-proj", "codega")
	saved := session.State{
		Project: garnishDir,
		Projects: map[string]session.ProjectState{
			garnishDir: {Tab: 1},
			codegaDir:  {Tab: 2},
		},
	}
	for _, spec := range []string{"codega", "CODEGA", "codega-proj"} {
		got, err := ResolveStartupProject(spec, saved)
		if err != nil {
			t.Fatalf("spec %q: %v", spec, err)
		}
		if filepath.Clean(got) != filepath.Clean(codegaDir) {
			t.Fatalf("spec %q: got %q want %q", spec, got, codegaDir)
		}
	}
}

// TestResolveStartupProject_Unknown confirms an unknown name fails with
// the known list rather than opening the wrong project.
func TestResolveStartupProject_Unknown(t *testing.T) {
	base := t.TempDir()
	dir := seedStartupProject(t, base, "garnish", "garnish")
	saved := session.State{Project: dir}
	if _, err := ResolveStartupProject("nope", saved); err == nil {
		t.Fatal("unknown name should fail")
	}
}

// TestParseStartupProject_IgnoresBuildReport confirms the supervisor's
// build report argument never reads as the startup project.
func TestParseStartupProject_IgnoresBuildReport(t *testing.T) {
	args := []string{supervise.ReportFlag + "{\"from\":\"graft\"}", "myproj"}
	if got := ParseStartupProject(args); got != "myproj" {
		t.Errorf("got %q want %q", got, "myproj")
	}
}
