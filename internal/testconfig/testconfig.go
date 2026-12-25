package testconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Redirect points the per-user config folder at a new temp directory for the
// duration of the test.
//
// **Requires:** t is not parallel (it sets environment variables).
//
// **Ensures:** returns the directory os.UserConfigDir now answers, which
// exists; garnish's files live under its "garnish" subdirectory.
func Redirect(t testing.TB) string {
	t.Helper()
	return RedirectTo(t, t.TempDir())
}

// RedirectTo is Redirect with the caller's own directory as the new home.
//
// **Requires:** home is an absolute directory the test may write to; t is not
// parallel.
//
// **Ensures:** sets HOME (macOS), XDG_CONFIG_HOME (other Unix) and APPDATA
// (Windows) to home and returns the directory os.UserConfigDir then answers,
// which exists and is home or lies inside it.
//
// **On an answer outside home:** fails the test, so it never goes on to write
// a real folder.
func RedirectTo(t testing.TB, home string) string {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("APPDATA", home)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("testconfig: %v", err)
	}
	if rel, err := filepath.Rel(home, dir); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("testconfig: config dir %q is outside %q", dir, home)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("testconfig: %v", err)
	}
	return dir
}
