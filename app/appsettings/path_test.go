package appsettings

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPath_UnderGoTestNeverTouchesTheUserConfig pins the guard that keeps
// every test in every package away from the developer's real settings file.
func TestPath_UnderGoTestNeverTouchesTheUserConfig(t *testing.T) {
	p := Path()
	if !strings.HasPrefix(p, os.TempDir()) {
		t.Fatalf("Path() under go test = %q, want a file under %q", p, os.TempDir())
	}
	if err := Save(Defaults()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := Load(); got.ServerURL != Defaults().ServerURL {
		t.Fatalf("round trip through the test path lost ServerURL: %+v", got)
	}
}

// TestPath_HonoursATestRedirectedConfigDir keeps the fake-omni helper's
// seeding working: a test that points the config dir at its own temp dir
// reads and writes there.
func TestPath_HonoursATestRedirectedConfigDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	want := filepath.Join(dir, "garnish", "settings.json")
	if got := Path(); got != want {
		t.Fatalf("Path() = %q, want the redirected %q", got, want)
	}
}

// TestPath_HonoursARedirectOutsideTheTempDir: a config dir redirected away
// from the starting one is honoured even when it is not under os.TempDir().
func TestPath_HonoursARedirectOutsideTheTempDir(t *testing.T) {
	rel, err := os.MkdirTemp(".", "redirect-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(rel) })
	dir, err := filepath.Abs(rel)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := filepath.Rel(os.TempDir(), dir); err == nil && !strings.HasPrefix(r, "..") {
		t.Fatalf("%q lies under os.TempDir() %q; the test needs a dir outside it", dir, os.TempDir())
	}
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	want := filepath.Join(dir, "garnish", "settings.json")
	if got := Path(); got != want {
		t.Fatalf("Path() = %q, want the redirected %q", got, want)
	}
}

// TestDefaults_UnderGoTestNeverReachProduction pins the guard that keeps an
// unseeded test off the production server: one slow DNS failure per bound
// Designer pushed the pages package past go test's timeout in every gate.
func TestDefaults_UnderGoTestNeverReachProduction(t *testing.T) {
	got := Defaults().ServerURL
	if strings.Contains(got, "codega.io") {
		t.Fatalf("Defaults().ServerURL under go test = %q, want a local address", got)
	}
	// The request must fail before any network I/O: a closed port can hang
	// (WSL mirrored loopback drops the SYN), an invalid one never dials.
	start := time.Now()
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Post(got, "application/json", strings.NewReader("{}"))
	if err == nil {
		resp.Body.Close()
		t.Fatalf("POST %s succeeded; the test default must be unreachable", got)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("POST %s took %v to fail; want an immediate error, got %v", got, d, err)
	}
}

// TestPath_IgnoresAnEarlierProcessesFile: a settings file left by a test
// process that had the same id is never loaded.
func TestPath_IgnoresAnEarlierProcessesFile(t *testing.T) {
	stale := filepath.Join(os.TempDir(), fmt.Sprintf("garnish-test-%d", os.Getpid()), "settings.json")
	if Path() == stale {
		t.Fatalf("Path() = %q, a name a later process with the same id would reuse", stale)
	}
	if Path() != Path() {
		t.Fatal("Path() changes within one process")
	}
}

// TestPath_StartingConfigDirIsNoRedirection: a HOME under the temp dir that
// the process started with (a sandboxed gate) is not shared between packages.
func TestPath_StartingConfigDirIsNoRedirection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	cur, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	old := startConfigDir
	startConfigDir = cur
	defer func() { startConfigDir = old }()
	if got := Path(); strings.HasPrefix(got, dir) {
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
