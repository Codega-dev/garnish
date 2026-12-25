package userconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/garnish/internal/testconfig"
)

// TestPath_UnderGoTestAnswersATempFile pins the guard that keeps every test in
// every package away from the developer's real files.
func TestPath_UnderGoTestAnswersATempFile(t *testing.T) {
	got := Path("x.json", "garnish-x.json")
	if !strings.HasPrefix(got, os.TempDir()) || filepath.Base(got) != "x.json" {
		t.Fatalf("Path() under go test = %q, want x.json under %q", got, os.TempDir())
	}
	if strings.HasPrefix(got, startConfigDir+string(filepath.Separator)) && !strings.HasPrefix(startConfigDir, os.TempDir()) {
		t.Fatalf("Path() = %q lies in the config dir the process started with", got)
	}
}

// TestPath_HonoursARedirectedConfigDir: a test that points the config dir at
// its own directory reads and writes there.
func TestPath_HonoursARedirectedConfigDir(t *testing.T) {
	dir := testconfig.Redirect(t)
	want := filepath.Join(dir, "garnish", "x.json")
	if got := Path("x.json", "garnish-x.json"); got != want {
		t.Fatalf("Path() = %q, want the redirected %q", got, want)
	}
}

// TestPath_IgnoresAnEarlierProcessesFile: a file left by a test process that
// had the same id is never loaded.
func TestPath_IgnoresAnEarlierProcessesFile(t *testing.T) {
	stale := filepath.Join(os.TempDir(), fmt.Sprintf("garnish-test-%d", os.Getpid()), "x.json")
	got := Path("x.json", "")
	if got == stale {
		t.Fatalf("Path() = %q, a name a later process with the same id would reuse", stale)
	}
	if got != Path("x.json", "") {
		t.Fatal("Path() changes within one process")
	}
}

// TestPath_StartingConfigDirIsNoRedirection: a HOME under the temp dir that
// the process started with (a sandboxed gate) is not shared between packages.
func TestPath_StartingConfigDirIsNoRedirection(t *testing.T) {
	dir := testconfig.Redirect(t)
	old := startConfigDir
	startConfigDir = dir
	defer func() { startConfigDir = old }()
	if got := Path("x.json", ""); strings.HasPrefix(got, dir) {
		t.Fatalf("Path() = %q, the directory the process started with", got)
	}
}

// TestRemoveStaleTestDirs: a test process clears what earlier ones left, and
// nothing that is recent or not theirs.
func TestRemoveStaleTestDirs(t *testing.T) {
	tmp := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	for name, stale := range map[string]bool{"garnish-test-1": true, "garnish-test-2": false, "other-1": true} {
		dir := filepath.Join(tmp, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if stale {
			if err := os.Chtimes(dir, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	removeStaleTestDirs(tmp, time.Now().Add(-24*time.Hour))
	for name, want := range map[string]bool{"garnish-test-1": false, "garnish-test-2": true, "other-1": true} {
		if _, err := os.Stat(filepath.Join(tmp, name)); (err == nil) != want {
			t.Errorf("%s: there = %v, want %v", name, err == nil, want)
		}
	}
}
