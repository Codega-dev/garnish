package sourcetrip_test

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"
)

// TestModelledShapesFixtureRoundTrips reads the modelled-shapes fixture — one
// widget per newly-modelled shape (a Tree CellTemplate column, a Chip, a FAB
// with icon and extended label, a ToolTip, a Button EndIconName, a ProgressBar
// value, a Badge variant and count, a Checkbox selection, Space(5) padding,
// and a Button Menu literal with a func-valued OnClick) — and asserts the
// designer save is byte-identical and lossless apart from the one carried
// Menu literal the lossless-or-opaque rule keeps verbatim.
func TestModelledShapesFixtureRoundTrips(t *testing.T) {
	path := filepath.Join("testdata", "modelled_shapes.glimmer.go")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, drops, err := goread.ParseSourceWithDrops(path, src, reg)
	if err != nil {
		t.Fatalf("ParseSourceWithDrops: %v", err)
	}
	if len(drops) != 1 {
		t.Fatalf("drops = %+v, want only the carried Menu literal", drops)
	}
	if drops[0].Reason != sourcetrip.DropBadValue {
		t.Errorf("drop reason = %q, want %q", drops[0].Reason, sourcetrip.DropBadValue)
	}
	if drops[0].Stmt != "Menu = …" {
		t.Errorf("drop stmt = %q, want the carried Menu assignment", drops[0].Stmt)
	}
	out, err := gowrite.Build(path, doc, reg, gowrite.PackageNameFor(path))
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	if string(out) != string(src) {
		t.Errorf("a no-op save changed the fixture.\ngot:\n%s\nwant:\n%s", out, src)
	}
}
