package realomni

import (
	"path/filepath"
	"testing"
)

func TestChildrenCacheDir(t *testing.T) {
	const home, own = "/home/test", "/own/cache"
	cases := map[string]string{
		"linux":   filepath.Join(home, ".cache"),
		"darwin":  filepath.Join(home, "Library", "Caches"),
		"ios":     filepath.Join(home, "Library", "Caches"),
		"windows": own,
	}
	for goos, want := range cases {
		if got := childrenCacheDir(goos, home, own); got != want {
			t.Errorf("childrenCacheDir(%q, %q, %q) = %q, want %q", goos, home, own, got, want)
		}
	}
}
