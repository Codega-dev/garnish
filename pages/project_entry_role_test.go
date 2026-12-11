package pages

import (
	"os"
	"path/filepath"
	"testing"
)

// seedRoleProject writes a project dir with a marker carrying a role map
// plus the entry files it names.
func seedRoleProject(t *testing.T, marker string, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, projectMarkerName), []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("package pages\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestResolveProjectEntryForRole pins role-subdivided open: a mapped role
// opens its entry, while unknown roles, roles naming missing files, and
// markers without a map all fall back to the default entry — a bad map
// can never brick project open.
func TestResolveProjectEntryForRole(t *testing.T) {
	dir := seedRoleProject(t,
		`{"version": 1, "name": "clinic", "entry": "pages/main_widget.glimmer.go", `+
			`"entriesByRole": {"nurse": "pages/nurse_widget.glimmer.go", "ghost": "pages/missing.glimmer.go"}}`,
		"pages/main_widget.glimmer.go", "pages/nurse_widget.glimmer.go")

	if got := resolveProjectEntryForRole(dir, "nurse"); filepath.Base(got) != "nurse_widget.glimmer.go" {
		t.Errorf("nurse entry = %q, want nurse_widget.glimmer.go", got)
	}
	def := resolveProjectEntry(dir)
	for _, role := range []string{"", "doctor", "ghost"} {
		if got := resolveProjectEntryForRole(dir, role); got != def {
			t.Errorf("role %q entry = %q, want default %q", role, got, def)
		}
	}

	plain := seedRoleProject(t,
		`{"version": 1, "name": "plain", "entry": "pages/main_widget.glimmer.go"}`,
		"pages/main_widget.glimmer.go")
	if got := resolveProjectEntryForRole(plain, "nurse"); got != resolveProjectEntry(plain) {
		t.Errorf("mapless marker role entry = %q, want default", got)
	}
}
