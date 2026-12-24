//go:build !js

package fonts

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/canvas"
)

// TestBundledFontsParse: every embedded file is a usable font and every
// bundled family has one. fontstore.RegisterBundled relies on this: it stores
// the bytes without parsing them.
func TestBundledFontsParse(t *testing.T) {
	for family, b := range Files {
		if _, err := canvas.ParseFaceSource(b); err != nil {
			t.Errorf("%s: %v", family, err)
		}
	}
	for _, family := range Bundled {
		if len(Files[family]) == 0 {
			t.Errorf("%s is listed in Bundled but has no file", family)
		}
	}
}

// TestAssetPathHashes pins the committed hashes in fontAssets to the bytes of
// the embedded files: replacing a font without updating its hash (and the
// file name build-webapp.sh derives) fails here.
func TestAssetPathHashes(t *testing.T) {
	for family, b := range Files {
		sum := sha256.Sum256(b)
		want := hex.EncodeToString(sum[:])[:12]
		p, ok := AssetPath(family)
		if !ok {
			t.Errorf("%s: AssetPath returned ok=false", family)
			continue
		}
		if !strings.HasPrefix(p, "fonts/") || !strings.HasSuffix(p, ".ttf") {
			t.Errorf("%s: bad path %q", family, p)
			continue
		}
		name := strings.TrimPrefix(p, "fonts/")
		name = strings.TrimSuffix(name, ".ttf")
		parts := strings.Split(name, ".")
		if len(parts) != 2 {
			t.Errorf("%s: path %q not of form base.hash.ttf", family, p)
			continue
		}
		if parts[1] != want {
			t.Errorf("%s: hash = %s, want %s", family, parts[1], want)
		}
	}
	if _, ok := AssetPath("Not A Font"); ok {
		t.Error("AssetPath returned ok=true for an unknown family")
	}
}
