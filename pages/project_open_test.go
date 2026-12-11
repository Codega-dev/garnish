package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestProjectExplorerRoots pins the roots policy: any project but the
// launch checkout opens with exactly itself, while the launch checkout
// keeps its full workspace (project first, then shared views).
func TestProjectExplorerRoots(t *testing.T) {
	home := t.TempDir()
	other := t.TempDir()

	mine := projectExplorerRoots(other, home, nil)
	if len(mine) != 1 || mine[0].Path != other {
		t.Fatalf("foreign project roots: got %v want exactly [%s]", mine, other)
	}

	ours := projectExplorerRoots(home, home, nil)
	if len(ours) == 0 || ours[0].Path != home {
		t.Fatalf("home project must lead its workspace, got %v", ours)
	}
}

// TestResolveProjectEntry_MarkerWins confirms the garnish.json entry is
// preferred when it names an existing file — the open-project contract.
func TestResolveProjectEntry_MarkerWins(t *testing.T) {
	dir := t.TempDir()
	pagesDir := filepath.Join(dir, "pages")
	if err := os.Mkdir(pagesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(pagesDir, "custom.glimmer.go")
	other := filepath.Join(pagesDir, "main_widget.glimmer.go")
	for _, p := range []string{entry, other} {
		if err := os.WriteFile(p, []byte("package pages"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	marker := `{"version":1,"name":"codega","entry":"pages/custom.glimmer.go"}`
	if err := os.WriteFile(filepath.Join(dir, projectMarkerName), []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveProjectEntry(dir); got != entry {
		t.Fatalf("resolveProjectEntry = %q, want %q", got, entry)
	}
	if !isProjectDir(dir) {
		t.Fatal("isProjectDir = false, want true")
	}
}

// TestResolveProjectEntry_LegacyFallback confirms folders without a marker
// still resolve via pages/main_widget.glimmer.go, so pre-marker projects
// (like the garnish checkout itself) open.
func TestResolveProjectEntry_LegacyFallback(t *testing.T) {
	dir := t.TempDir()
	pagesDir := filepath.Join(dir, "pages")
	if err := os.Mkdir(pagesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(pagesDir, "main_widget.glimmer.go")
	if err := os.WriteFile(want, []byte("package pages"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveProjectEntry(dir); got != want {
		t.Fatalf("resolveProjectEntry = %q, want %q", got, want)
	}
	if !isProjectDir(dir) {
		t.Fatal("isProjectDir = false, want true")
	}
}

// TestIsProjectDir_Empty confirms an empty folder is not a project.
func TestIsProjectDir_Empty(t *testing.T) {
	if isProjectDir(t.TempDir()) {
		t.Fatal("isProjectDir = true for empty dir, want false")
	}
}

// TestWriteProjectMarker_RoundTrip writes a marker the opener reads back.
func TestWriteProjectMarker_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	pagesDir := filepath.Join(dir, "pages")
	if err := os.Mkdir(pagesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(pagesDir, "main_widget.glimmer.go")
	if err := os.WriteFile(entry, []byte("package pages"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteProjectMarker(dir, "codega", "pages/main_widget.glimmer.go"); err != nil {
		t.Fatal(err)
	}
	if !isProjectDir(dir) {
		t.Fatal("marked dir is not a project")
	}
	if got := resolveProjectEntry(dir); got != entry {
		t.Fatalf("marker entry: got %q want %q", got, entry)
	}
}

// TestDisplayNameForBase pins source capitalization: creation paths
// store the name display-ready (first rune upper, idempotent), so
// display surfaces read it verbatim and never title-case.
func TestDisplayNameForBase(t *testing.T) {
	for in, want := range map[string]string{
		"codega": "Codega", "Codega": "Codega", "": "",
	} {
		if got := displayNameForBase(in); got != want {
			t.Errorf("displayNameForBase(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestEnsureProjectMarker_AdoptsLegacy writes once and never clobbers.
func TestEnsureProjectMarker_AdoptsLegacy(t *testing.T) {
	dir := t.TempDir()
	pagesDir := filepath.Join(dir, "pages")
	if err := os.Mkdir(pagesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(pagesDir, "home.glimmer.go")
	if err := os.WriteFile(entry, []byte("package pages"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !ensureProjectMarker(dir, entry) {
		t.Fatal("legacy project not adopted")
	}
	if ensureProjectMarker(dir, entry) {
		t.Fatal("existing marker clobbered")
	}
	if got := resolveProjectEntry(dir); got != entry {
		t.Fatalf("adopted entry: got %q want %q", got, entry)
	}
	raw, err := os.ReadFile(filepath.Join(dir, projectMarkerName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"name": "`+displayNameForBase(filepath.Base(dir))+`"`) {
		t.Errorf("adopted marker name not display-ready: %s", raw)
	}
}

// TestEnsureProjectMarker_RefusesEscape never writes entries outside dir.
func TestEnsureProjectMarker_RefusesEscape(t *testing.T) {
	dir := t.TempDir()
	if ensureProjectMarker(dir, filepath.Join(t.TempDir(), "evil.glimmer.go")) {
		t.Fatal("outside entry adopted")
	}
	if isFile(filepath.Join(dir, projectMarkerName)) {
		t.Fatal("marker written for outside entry")
	}
}
