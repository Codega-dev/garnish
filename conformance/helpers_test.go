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
	return Config{
		Roots:            []Root{{Dir: dir, RepoRoot: dir, Repo: "fixture", Tier: tier}},
		CompositionCalls: testCompositionCalls(t),
	}
}

// testCompositionCalls derives the hand-compose method set from glimmer's
// source — GLIMMER_SRC when set, else the sibling ../glimmer of the garnish
// root — so every fixture test reads the same set the real-tree run does.
func testCompositionCalls(t *testing.T) map[string]bool {
	t.Helper()
	glimmerSrc := os.Getenv("GLIMMER_SRC")
	if glimmerSrc == "" {
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		glimmerSrc = filepath.Join(filepath.Dir(filepath.Dir(cwd)), "glimmer")
	}
	calls := handComposeCallsFromSource(glimmerSrc)
	if len(calls) == 0 {
		t.Fatalf("handComposeCallsFromSource(%q) returned no methods", glimmerSrc)
	}
	return calls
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
