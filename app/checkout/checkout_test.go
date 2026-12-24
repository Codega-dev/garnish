package checkout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Roots are matched by the module path a go.mod DECLARES, never by "the nearest
// go.mod". A stray go.mod in a home directory would otherwise be accepted as a
// checkout — and then patched.
func TestModuleRoot_MatchesTheDeclaredModuleNotTheNearestGoMod(t *testing.T) {
	base := t.TempDir()
	stray := filepath.Join(base, "stray")
	real := filepath.Join(base, "stray", "somethingelse", "garnish")
	for _, d := range []string{stray, real} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeMod(t, stray, "example.com/not-garnish")
	writeMod(t, real, garnishModule)

	got, err := moduleRoot(real, garnishModule)
	if err != nil {
		t.Fatalf("moduleRoot from the checkout: %v", err)
	}
	if got != real {
		t.Errorf("moduleRoot = %q, want %q", got, real)
	}

	if got, err := moduleRoot(stray, garnishModule); err == nil {
		t.Errorf("a go.mod declaring another module was accepted as a garnish checkout: %q", got)
	}
}

func TestModuleDecl_ReadsTheModuleLine(t *testing.T) {
	dir := t.TempDir()
	writeMod(t, dir, "example.com/thing")
	if got := moduleDecl(dir); got != "example.com/thing" {
		t.Errorf("moduleDecl = %q", got)
	}
	if got := moduleDecl(filepath.Join(dir, "nope")); got != "" {
		t.Errorf("a directory with no go.mod declared %q", got)
	}
}

func writeMod(t *testing.T, dir, module string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+module+"\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// resolveRoots admits exactly the two known checkouts, verified by module
// path — a sibling repo (mci today, anything tomorrow) can never slip into
// sources, so review builds cannot compile, reset, or prune a repo the loop
// does not own.
func TestResolveRoots_VerifiesBothModules(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"garnish", "glimmer", "mci"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeMod(t, filepath.Join(dir, "garnish"), "example.com/garnish")
	writeMod(t, filepath.Join(dir, "glimmer"), "github.com/ricochet2200/glimmer")
	writeMod(t, filepath.Join(dir, "mci"), "example.com/mci")

	roots, err := resolveRoots(filepath.Join(dir, "garnish"), "")
	if err != nil {
		t.Fatalf("resolveRoots: %v", err)
	}
	if len(roots) != 2 || roots["garnish"] != filepath.Join(dir, "garnish") || roots["glimmer"] != filepath.Join(dir, "glimmer") {
		t.Errorf("roots = %v, want exactly garnish+glimmer", roots)
	}

	writeMod(t, filepath.Join(dir, "glimmer"), "example.com/something-else")
	if _, err := resolveRoots(filepath.Join(dir, "garnish"), ""); err == nil {
		t.Error("a glimmer sibling declaring another module must be rejected")
	} else if !strings.Contains(err.Error(), "not a glimmer checkout") {
		t.Errorf("rejection should name the repo, got: %v", err)
	}
}
