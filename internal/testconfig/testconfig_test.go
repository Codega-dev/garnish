package testconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRedirectTo_UserConfigDirLiesInTheGivenHome pins the redirect on the
// platform the test runs on.
func TestRedirectTo_UserConfigDirLiesInTheGivenHome(t *testing.T) {
	home := t.TempDir()
	got := RedirectTo(t, home)
	cur, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != cur {
		t.Fatalf("RedirectTo = %q, os.UserConfigDir = %q", got, cur)
	}
	if got != home && !strings.HasPrefix(got, home+string(filepath.Separator)) {
		t.Fatalf("RedirectTo = %q, want a directory in %q", got, home)
	}
	if fi, err := os.Stat(got); err != nil || !fi.IsDir() {
		t.Fatalf("%q is not a directory: %v", got, err)
	}
}
