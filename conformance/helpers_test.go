package conformance

import (
	"os"
	"path/filepath"
	"testing"
)

// fixtureRoot writes files (name -> source) into a temp dir and returns a
// Config whose single Root scans it. RepoRoot == dir, so each file's exemption
// Key is just its name (e.g. "bad.go") — convenient for exemption tests.
func fixtureRoot(t *testing.T, tier Tier, files map[string]string) Config {
	t.Helper()
	dir := t.TempDir()
	for name, src := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Config{Roots: []Root{{Dir: dir, RepoRoot: dir, Repo: "fixture", Tier: tier}}}
}

// findingsIn returns the findings whose file basename matches name.
func findingsIn(fs []Finding, name string) []Finding {
	var out []Finding
	for _, f := range fs {
		if filepath.Base(f.File) == name {
			out = append(out, f)
		}
	}
	return out
}

// rule filters findings to a single rule name.
func byRule(fs []Finding, rule string) []Finding {
	var out []Finding
	for _, f := range fs {
		if f.Rule == rule {
			out = append(out, f)
		}
	}
	return out
}
