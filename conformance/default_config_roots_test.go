package conformance

import (
	"os"
	"path/filepath"
	"testing"
)

// missingRootDirs returns the Dir of every root in cfg whose directory does
// not exist or is not a directory, in cfg.Roots order.
func missingRootDirs(cfg Config) []string {
	var missing []string
	for _, r := range cfg.Roots {
		info, err := os.Stat(r.Dir)
		if err != nil || !info.IsDir() {
			missing = append(missing, r.Dir)
		}
	}
	return missing
}

// TestDefaultConfigRootsExist pins that every DefaultConfig root names an
// existing directory: walkFiles turns a missing root into a Blocking `scan`
// "walk error" finding, so a stale root (a renamed or removed package left in
// config_default.go) must fail here, naming the root, instead of surfacing
// as a scan error. Glimmer roots are checked only when the sibling glimmer
// repo is present; without it the test logs and does not fail.
func TestDefaultConfigRootsExist(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	glimmerRoot := filepath.Join(garnishRoot, "..", "glimmer")
	cfg := DefaultConfig(glimmerRoot, garnishRoot)

	reportMissing := func(repo, repoRoot string) {
		var filtered Config
		for _, r := range cfg.Roots {
			if r.Repo == repo {
				filtered.Roots = append(filtered.Roots, r)
			}
		}
		for _, dir := range missingRootDirs(filtered) {
			rel, rerr := filepath.Rel(repoRoot, dir)
			if rerr != nil {
				rel = dir
			}
			t.Errorf("DefaultConfig root %s does not exist or is not a directory: remove or rename it in conformance/config_default.go", filepath.ToSlash(rel))
		}
	}

	reportMissing("garnish", garnishRoot)

	if _, err := os.Stat(glimmerRoot); err != nil {
		t.Logf("glimmer repo at %s not present (%v); glimmer roots not checked", glimmerRoot, err)
		return
	}
	reportMissing("glimmer", glimmerRoot)
}

// TestMissingRootDirs pins the helper behind TestDefaultConfigRootsExist: a
// Config with one existing temp directory and one missing path reports
// exactly the missing path.
func TestMissingRootDirs(t *testing.T) {
	t.Parallel()
	existing := t.TempDir()
	missing := filepath.Join(existing, "gone")
	cfg := Config{Roots: []Root{
		{Dir: existing, RepoRoot: existing, Repo: "garnish"},
		{Dir: missing, RepoRoot: existing, Repo: "garnish"},
	}}
	got := missingRootDirs(cfg)
	if len(got) != 1 || got[0] != missing {
		t.Errorf("missingRootDirs = %v, want exactly [%s]", got, missing)
	}
}
