package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestGlimmerFromBuildInfo pins that the test binary's build info names the
// glimmer dependency and that the directory it names is the glimmer module.
// It logs "glimmer dir=<dir> absolute=<bool>" for
// TestGlimmerModuleDirFollowsTheModfile to read from a child run.
func TestGlimmerFromBuildInfo(t *testing.T) {
	dir, absolute, ok := glimmerFromBuildInfo()
	if !ok {
		t.Fatalf("no usable glimmer replace in the build info (dir=%q absolute=%v)", dir, absolute)
	}
	t.Logf("glimmer dir=%s absolute=%v", dir, absolute)
	resolved := dir
	if !absolute {
		root, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		resolved = filepath.Join(root, dir)
	}
	if got := moduleLine(t, filepath.Join(resolved, "go.mod")); got != glimmerModulePath {
		t.Fatalf("%s/go.mod declares module %q, want %q", resolved, got, glimmerModulePath)
	}
}

func moduleLine(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if m, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "module "); ok {
			return strings.Trim(strings.TrimSpace(m), `"`)
		}
	}
	return ""
}

// relativeReplace matches the target of a replace directive that is a
// relative directory (`=> ../glimmer`), the only kind a gate modfile rewrites.
var relativeReplace = regexp.MustCompile(`=>\s*(\.\.?/\S*)`)

// TestGlimmerModuleDirFollowsTheModfile pins the reason glimmerModuleDir asks
// the build info first: under `go test -modfile=<gate copy>`, the way mci's
// consumer gate runs this package, the binary's glimmer is the modfile's
// absolute replace, and the helper reports exactly that directory.
func TestGlimmerModuleDirFollowsTheModfile(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a child go test under a temp -modfile; full tier only")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	var wantGlimmer string
	lines := strings.Split(string(mod), "\n")
	for i, ln := range lines {
		m := relativeReplace.FindStringSubmatchIndex(ln)
		if m == nil {
			continue
		}
		abs := filepath.Join(root, ln[m[2]:m[3]])
		lines[i] = ln[:m[2]] + abs + ln[m[3]:]
		if strings.Contains(ln, glimmerModulePath+" ") {
			wantGlimmer = abs
		}
	}
	if wantGlimmer == "" {
		t.Fatalf("garnish's go.mod has no relative replace for %s", glimmerModulePath)
	}
	tmp := t.TempDir()
	gateMod := filepath.Join(tmp, "gate.mod")
	if err := os.WriteFile(gateMod, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "gate.sum"), sum, 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "test", "-modfile="+gateMod, "-count=1", "-run", "^TestGlimmerFromBuildInfo$", "-v", ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child go test under %s: %v\n%s", gateMod, err, out)
	}
	if !strings.Contains(string(out), "absolute=true") {
		t.Fatalf("under a gate modfile the build info must carry an absolute glimmer replace:\n%s", out)
	}
	if !strings.Contains(string(out), "glimmer dir="+wantGlimmer+" ") {
		t.Fatalf("the child must name %s as the glimmer dir:\n%s", wantGlimmer, out)
	}
}
