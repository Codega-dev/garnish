package userconfig

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Path is the location of the per-user file name:
// <user-config-dir>/garnish/<name>. A platform with no resolvable config dir
// answers fallback, a file in the working dir.
//
// Under `go test` the path is a file in a per-process temp directory instead.
// The Settings page saves on every toggle and auth saves on sign-in, so a test
// that drives either would otherwise overwrite the developer's real settings
// with defaults (it did: the WSL copy lost its server URL and keys on
// 2026-10-16). The one exception: a config dir redirected away from the one
// the process started with is honoured, wherever it lies, so a test that seeds
// its own config dir reads and writes there.
func Path(name, fallback string) string { return PathFor("garnish", name, fallback) }

// PathFor is Path for another application on garnish's packages: its files lie in
// the folder app, and never beside garnish's.
func PathFor(app, name, fallback string) string {
	dir, err := os.UserConfigDir()
	if testing.Testing() && (err != nil || dir == startConfigDir) {
		// A test that redirected the config dir away from the one the
		// process started with (internal/testconfig) keeps its seeded file;
		// an unresolvable or unchanged config dir gets a per-process temp
		// file.
		return filepath.Join(testDir(), app, name)
	}
	if err != nil {
		return fallback
	}
	return filepath.Join(dir, app, name)
}

// testDir is this test process's own, new config directory. It is never
// named by the process id: ids are reused (they restart at a reboot and in
// every PID namespace) and the directory outlives the process, so a test then
// loaded the API key another package's test had saved days before.
//
// Every package's tests can come here and few have a TestMain, so no process
// removes its own. Each one removes those that are over a day old instead.
var testDir = sync.OnceValue(func() string {
	removeStaleTestDirs(os.TempDir(), time.Now().Add(-24*time.Hour))
	dir, err := os.MkdirTemp("", testDirPrefix)
	if err != nil {
		panic(err)
	}
	return dir
})

const testDirPrefix = "garnish-test-"

// removeStaleTestDirs deletes the config directories in tmp that earlier test
// processes left and that were last changed before the given time.
func removeStaleTestDirs(tmp string, before time.Time) {
	dirs, _ := filepath.Glob(filepath.Join(tmp, testDirPrefix+"*"))
	for _, d := range dirs {
		if fi, err := os.Lstat(d); err == nil && fi.IsDir() && fi.ModTime().Before(before) {
			_ = os.RemoveAll(d)
		}
	}
}

// startConfigDir is the config dir the process started with. A gate may run
// with HOME itself under the temp dir; that is no redirection by a test, and
// honouring it shared one settings file between every package's tests.
var startConfigDir, _ = os.UserConfigDir()
