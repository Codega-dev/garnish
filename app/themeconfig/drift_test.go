package themeconfig

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestGeneratorDrift runs cmd/genthemefields into temp files and compares
// the themeconfig output to the committed app/themeconfig/fields_gen.go.
// Failure means glimmer's theme.Tokens, render.Style or theme.Theme changed
// without a regeneration — run
// `go generate ./app/themeconfig ./app/themefields` and commit the result.
func TestGeneratorDrift(t *testing.T) {
	repoRoot := findRepoRoot(t)
	tmpDir := t.TempDir()
	tmpThemeConfig := filepath.Join(tmpDir, "themeconfig_fields_gen.go")
	tmpThemeFields := filepath.Join(tmpDir, "themefields_fields_gen.go")

	cmd := exec.Command("go", "run", "./cmd/genthemefields",
		"-themeconfig-out", tmpThemeConfig,
		"-themefields-out", tmpThemeFields)
	cmd.Dir = repoRoot
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("generator failed: %v\n%s", err, stderr.String())
	}

	want, err := os.ReadFile(filepath.Join(repoRoot, "app", "themeconfig", "fields_gen.go"))
	if err != nil {
		t.Fatalf("read committed file: %v", err)
	}
	got, err := os.ReadFile(tmpThemeConfig)
	if err != nil {
		t.Fatalf("read generated file: %v", err)
	}
	if !bytes.Equal(want, got) {
		t.Fatalf("app/themeconfig/fields_gen.go is stale; run `go generate ./app/themeconfig ./app/themefields` and commit.\n" +
			"committed differs from freshly-generated output.")
	}
}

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
