package widgetschema

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGeneratorDrift runs the schema generator into a tmp file and
// compares to the committed widgetschema_gen.go. Failure means glimmer's
// widget surface changed without a regen — run `go generate
// ./app/widgetschema/...` and commit the result.
//
// Skipped under -short so a developer can iterate without the slower
// AST-loading step on every package test.
func TestGeneratorDrift(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in -short")
	}
	repoRoot := findRepoRoot(t)
	tmpDir := t.TempDir()
	tmpOut := filepath.Join(tmpDir, "widgetschema_gen.go")

	cmd := exec.Command("go", "run", "./cmd/genwidgetschema", "-out", tmpOut)
	cmd.Dir = repoRoot
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("generator failed: %v\n%s", err, stderr.String())
	}

	want, err := os.ReadFile(filepath.Join(repoRoot, "app", "widgetschema", "widgetschema_gen.go"))
	if err != nil {
		t.Fatalf("read committed file: %v", err)
	}
	got, err := os.ReadFile(tmpOut)
	if err != nil {
		t.Fatalf("read generated file: %v", err)
	}
	if !bytes.Equal(want, got) {
		t.Fatalf("widgetschema_gen.go is stale; run `go generate ./app/widgetschema/...` and commit.\n" +
			"committed differs from freshly-generated output.")
	}
}

// findRepoRoot walks up from the current working directory until it finds
// the file go.mod, returning that directory. Used so the test can find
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

// _ = strings.Builder so a future logging change can pull in strings
// without having to re-add the import. (Removed if unused in cleanup.)
var _ = strings.Builder{}
