package fontstore

import (
	"testing"

	"example.com/garnish/app/fonts"
)

// TestCuratedAllBundled pins that every family in Curated is in
// fonts.Bundled, so the picker never offers a family the bundled set
// cannot supply offline.
func TestCuratedAllBundled(t *testing.T) {
	bundled := make(map[string]bool, len(fonts.Bundled))
	for _, f := range fonts.Bundled {
		bundled[f] = true
	}
	for _, f := range Curated {
		if !bundled[f] {
			t.Errorf("Curated family %q is not in fonts.Bundled", f)
		}
	}
	if len(Curated) != len(fonts.Bundled) {
		t.Errorf("len(Curated) = %d, len(fonts.Bundled) = %d", len(Curated), len(fonts.Bundled))
	}
}
