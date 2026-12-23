package conformance

import (
	"bytes"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckGofmtIncludesTestsAndOutsideRoots pins that the rule covers test
// files and every Go file in the repository root, not only the files under a
// config root and not only non-test source.
func TestCheckGofmtIncludesTestsAndOutsideRoots(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("root/inside.go", "package w\n\nvar x = 1\n")
	write("root/inside_test.go", "package w\nvar y=2\n")
	write("root/outside/deep.go", "package w\nvar z=3\n")
	cfg := Config{
		Roots: []Root{{Dir: filepath.Join(dir, "root"), RepoRoot: dir, Repo: "fixture", Tier: Consumer}},
	}
	got := byRule(CheckGofmt(cfg), ruleGofmt)
	if len(got) != 2 {
		t.Fatalf("want 2 findings (test file + file outside the scan root), got %d: %+v", len(got), got)
	}
	if n := len(findingsIn(got, "inside_test.go")); n != 1 {
		t.Errorf("inside_test.go: want 1 finding, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "deep.go")); n != 1 {
		t.Errorf("deep.go (outside scan root): want 1 finding, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "inside.go")); n != 0 {
		t.Errorf("inside.go: want 0 findings, got %d: %+v", n, got)
	}
	for _, f := range got {
		if f.Severity != Blocking {
			t.Errorf("gofmt finding must be Blocking, got %v", f.Severity)
		}
	}
}

// TestCheckGofmtBacklogSuppressesListed pins the exact backlog mechanism:
// only a listed repo-relative key is excused; an unlisted unformatted file
// still flags blocking.
func TestCheckGofmtBacklogSuppressesListed(t *testing.T) {
	saved := gofmtBacklog
	t.Cleanup(func() { gofmtBacklog = saved })
	gofmtBacklog = map[string]bool{"legacy.go": true}

	cfg := fixtureRoot(t, Consumer, map[string]string{
		"legacy.go": "package w\nvar a=1\n",
		"new.go":    "package w\nvar b=2\n",
	})
	got := byRule(CheckGofmt(cfg), ruleGofmt)
	if n := len(findingsIn(got, "legacy.go")); n != 0 {
		t.Errorf("legacy.go is listed in gofmtBacklog and must be excused, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "new.go")); n != 1 {
		t.Errorf("new.go is unlisted and must flag, got %d: %+v", n, got)
	}
}

// TestGofmtBacklogExact keeps gofmtBacklog exact against the real tracked
// tree: every unformatted tracked Go file under a path this task may not
// change must be listed there, any unformatted file elsewhere must be fixed,
// and a listed entry that is clean or gone is stale and fails.
func TestGofmtBacklogExact(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(cwd)
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--", "*.go").Output()
	if err != nil {
		t.Skipf("git is not available (%v) — skipping the tracked-tree gofmt backlog check", err)
	}
	unformatted := map[string]bool{}
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel == "" {
			continue
		}
		rel = filepath.ToSlash(rel)
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		formatted, err := format.Source(src)
		if err != nil {
			continue
		}
		if !bytes.Equal(formatted, src) {
			unformatted[rel] = true
		}
	}
	for rel := range unformatted {
		if underGofmtOffLimits(rel) {
			if !gofmtBacklog[rel] {
				t.Errorf("%s is unformatted and under a path this task may not change: add it to gofmtBacklog", rel)
			}
			continue
		}
		t.Errorf("%s is unformatted outside the off-limits paths — run gofmt -w", rel)
	}
	for rel := range gofmtBacklog {
		if !underGofmtOffLimits(rel) {
			t.Errorf("gofmtBacklog lists %q, which is not under an off-limits path — remove it", rel)
			continue
		}
		if !unformatted[rel] {
			t.Errorf("gofmtBacklog lists %q, which is gofmt-clean or gone — remove it (stale entry)", rel)
		}
	}
}
