package conformance

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoLegacyNameInSource pins glimmer's 2026-11 rename of the ground token
// (SurfaceContainer → SurfaceDim, theme.LegacyColorToken) on the garnish
// side: no non-test .go file, nothing under docs/ and nothing under
// cards/refscreens/ names the retired token. Only the two migration sites may:
// app/themestate/themestate.go (a saved theme.json's old key) and
// conformance/unknowntoken.go (the rule's rename hint). The retired name is
// never reused, so a mention anywhere else is an unmigrated reference.
func TestNoLegacyNameInSource(t *testing.T) {
	// A test runs in its package directory; the repository root is its parent
	// (runtime.Caller is no use under -trimpath).
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(wd)
	legacy := []byte("SurfaceContainer")
	allowed := map[string]bool{
		"app/themestate/themestate.go": true,
		"conformance/unknowntoken.go":  true,
	}

	var hits []string
	scan := func(rel string, path string) {
		if allowed[rel] {
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			return
		}
		if bytes.Contains(data, legacy) {
			hits = append(hits, rel)
		}
	}
	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if info.IsDir() {
			switch info.Name() {
			case ".git", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		inDocs := strings.HasPrefix(rel, "docs/") || strings.HasPrefix(rel, "cards/refscreens/")
		switch {
		case inDocs:
			scan(rel, path)
		case strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go"):
			scan(rel, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hits {
		t.Errorf("%s names the retired token %s; it was renamed to SurfaceDim in 2026-11", h, legacy)
	}
}
