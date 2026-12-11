package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/models/goread"
)

// changedGlimmerFiles returns the .glimmer.go files git reports as modified
// or untracked under root, that still exist. Renames report the new path.
// It skips with a reason when git is missing or root is not a work tree, so
// the gate stays quiet outside a checkout (CI always runs inside one).
func changedGlimmerFiles(t *testing.T, root string) []string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not available: %v", err)
	}
	status, err := exec.Command("git", "-C", root, "status", "--porcelain=v1", "-uall").Output()
	if err != nil {
		t.Skipf("git status under %s failed (not a work tree?): %v", root, err)
	}
	diff, err := exec.Command("git", "-C", root, "diff", "--name-only", "HEAD").Output()
	if err != nil {
		t.Skipf("git diff under %s failed: %v", root, err)
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(status), "\n") {
		if len(line) < 4 {
			continue
		}
		name := strings.TrimSpace(line[3:])
		// Renames report "old -> new": judge the new path.
		if i := strings.LastIndex(name, " -> "); i >= 0 {
			name = strings.TrimSpace(name[i+len(" -> "):])
		}
		// Quoted paths (spaces, non-UTF-8) come wrapped in quotes.
		name = strings.Trim(name, `"`)
		if name != "" {
			seen[name] = true
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(string(diff)), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			seen[name] = true
		}
	}
	var out []string
	for name := range seen {
		if !strings.HasSuffix(name, glimmerSuffix) {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(name))
		if fi, err := os.Stat(full); err != nil || fi.IsDir() {
			continue
		}
		out = append(out, full)
	}
	sort.Strings(out)
	return out
}

// TestChangedGlimmerFilesPassTheFullGate runs the full tier over every
// .glimmer.go git reports as modified or untracked, in garnish and in the
// glimmer module — and it runs under -short too. The -short fixed set never
// sees a new or edited designed page; this test is what catches its drift.
// For each changed file it applies the same three checks the full tier
// applies: check is byte-identical (not errDrift), gateCheck reports no
// problems (a refused file is an error here, not a skip), and the file has
// no drops unless it is a fixture (isFixture). On a clean checkout the set
// is empty and the test passes.
func TestChangedGlimmerFilesPassTheFullGate(t *testing.T) {
	garnishRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	glimmerRoot := glimmerModuleDir(t)
	glimmerDir = glimmerRoot
	reg := newRegistry()

	type root struct{ dir, prefix string }
	for _, r := range []root{{garnishRoot, ""}, {glimmerRoot, "glimmer/"}} {
		for _, path := range changedGlimmerFiles(t, r.dir) {
			rel, _ := filepath.Rel(r.dir, path)
			key := r.prefix + filepath.ToSlash(rel)
			if err := check(path, reg, false, true); err != nil {
				if errors.Is(err, errDrift) {
					t.Errorf("%s is not byte-identical to its re-emit (run glimmer-roundtrip on it for the diff)", key)
				} else {
					t.Errorf("%s: %v", key, err)
				}
				continue
			}
			problems, skipped := gateCheck(path, reg)
			if skipped != "" {
				t.Errorf("%s: goread refuses the file: %s", key, skipped)
				continue
			}
			for _, p := range problems {
				t.Errorf("%s: a designer save loses content: %s", key, p)
			}
			src, err := os.ReadFile(path)
			if err != nil {
				t.Errorf("%s: read: %v", key, err)
				continue
			}
			_, drops, err := goread.ParseSourceWithDrops(path, src, reg)
			if err != nil {
				t.Errorf("%s: goread refuses the file: %s", key, err)
				continue
			}
			if isFixture(key) {
				continue
			}
			for _, d := range drops {
				t.Errorf("%s", dropLine(key, d))
			}
		}
	}
}
