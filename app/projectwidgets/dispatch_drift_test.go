package projectwidgets_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestDispatchGeneratorDrift runs cmd/genprojectwidgets into tmp files
// and compares against the committed dispatch outputs (both the widgets
// table in app/projectwidgets/ and the pages init() in pages/).
// Failure means widgets/ or pages/ gained or lost a `Build()` method
// without a regen — run `go generate ./app/projectwidgets/...` and
// commit the result.
//
// Skipped under -short so a developer can iterate without the slower
// AST-loading step on every package test.
func TestDispatchGeneratorDrift(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in -short")
	}
	repoRoot := findRepoRoot(t)
	tmpDir := t.TempDir()
	tmpOut := filepath.Join(tmpDir, "dispatch_generated.go")
	tmpPagesOut := filepath.Join(tmpDir, "page_builders_generated.go")

	cmd := exec.Command("go", "run", "./cmd/genprojectwidgets",
		"-out", tmpOut, "-pages-out", tmpPagesOut)
	cmd.Dir = repoRoot
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("generator failed: %v\n%s", err, stderr.String())
	}

	cases := []struct {
		label, want, got string
	}{
		{
			label: "dispatch_generated.go",
			want:  filepath.Join(repoRoot, "app", "projectwidgets", "dispatch_generated.go"),
			got:   tmpOut,
		},
		{
			label: "page_builders_generated.go",
			want:  filepath.Join(repoRoot, "pages", "page_builders_generated.go"),
			got:   tmpPagesOut,
		},
	}
	for _, c := range cases {
		want, err := os.ReadFile(c.want)
		if err != nil {
			t.Fatalf("read committed %s: %v", c.label, err)
		}
		got, err := os.ReadFile(c.got)
		if err != nil {
			t.Fatalf("read generated %s: %v", c.label, err)
		}
		if !bytes.Equal(want, got) {
			t.Fatalf("%s is stale; run `go generate ./app/projectwidgets/...` and commit.\n"+
				"committed differs from freshly-generated output.", c.label)
		}
	}
}

// findRepoRoot walks up from the current working directory until it
// finds go.mod, returning that directory. Used so the test can find
// the generator regardless of where `go test` was invoked from.
func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate go.mod above %s", dir)
		}
		dir = parent
	}
}
