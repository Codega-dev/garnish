package material

import (
	"testing"

	// Link the svg leaf in the test binary so the custom-SVG escape hatch
	// resolves here; `go list -deps ./pkg/icons/material` never sees
	// test-only imports, so the package stays free of encoding/xml.
	_ "github.com/ricochet2200/glimmer/icons/svg"
)

func TestNamesPopulated(t *testing.T) {
	names := Names()
	if len(names) < 50 {
		t.Fatalf("expected curated set to have at least 50 icons, got %d", len(names))
	}
	// Spot-check a handful of well-known names so a botched embed manifests
	// here rather than only at the inspector picker.
	want := []string{"home", "search", "settings", "menu", "close", "check"}
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	for _, n := range want {
		if !have[n] {
			t.Errorf("expected %q to be in the curated set", n)
		}
	}
}

func TestGetReturnsImageAndCaches(t *testing.T) {
	img := Get("home", 24)
	if img == nil {
		t.Fatal("Get(home, 24) returned nil — rasterisation failed")
	}
	if dx, dy := img.Bounds().Dx(), img.Bounds().Dy(); dx != 24 || dy != 24 {
		t.Errorf("expected 24x24 image, got %dx%d", dx, dy)
	}
	again := Get("home", 24)
	if again != img {
		t.Errorf("cache miss — second Get returned a different *ebiten.Image")
	}
	bigger := Get("home", 48)
	if bigger == nil {
		t.Fatal("Get(home, 48) returned nil")
	}
	if bigger == img {
		t.Errorf("48px result aliased the 24px cache entry")
	}
	if dx := bigger.Bounds().Dx(); dx != 48 {
		t.Errorf("expected 48x48 image, got width %d", dx)
	}
}

func TestGetUnknownReturnsNil(t *testing.T) {
	if Get("definitely_not_a_real_icon", 24) != nil {
		t.Error("expected nil for unknown name")
	}
}

func TestRegisterEscapeHatch(t *testing.T) {
	const customName = "icons_test_custom_square"
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="2" y="2" width="20" height="20" fill="white"/></svg>`
	if err := Register(customName, []byte(svg)); err != nil {
		t.Fatalf("Register: %v", err)
	}
	img := Get(customName, 24)
	if img == nil {
		t.Fatal("Get on registered name returned nil")
	}
	names := Names()
	for _, n := range names {
		if n == customName {
			return
		}
	}
	t.Errorf("registered name %q not present in Names()", customName)
}

func TestSizeDefaultsTo24(t *testing.T) {
	img := Get("home", 0)
	if img == nil {
		t.Fatal("Get(home, 0) returned nil")
	}
	if dx := img.Bounds().Dx(); dx != 24 {
		t.Errorf("size 0 should fall back to 24, got %d", dx)
	}
}
