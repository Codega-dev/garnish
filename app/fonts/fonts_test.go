package fonts

import (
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
