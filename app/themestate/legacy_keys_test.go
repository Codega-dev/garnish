package themestate

import (
	"encoding/json"
	"image/color"
	"os"
	"testing"

	"github.com/ricochet2200/glimmer/theme"
)

// legacyFile is a saved theme.json from before the 2026-11 rename: the built
// light default with the ground under its old key "SurfaceContainer" and,
// when dim is non-nil, a "SurfaceDim" key as well.
func legacyFile(t *testing.T, ground color.RGBA, dim *color.RGBA) map[string]any {
	t.Helper()
	data, err := json.Marshal(persisted{Tokens: builtLight(t), TypeScale: currentTypeScale, ColorRecipe: currentColorRecipe})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "SurfaceDim")
	m["SurfaceContainer"] = ground
	if dim != nil {
		m["SurfaceDim"] = *dim
	}
	return m
}

func TestSavedSurfaceContainerMigrates(t *testing.T) {
	custom := color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xff}
	path := writeStore(t, legacyFile(t, custom, nil))
	if got := Logical().SurfaceDim; got != custom {
		t.Fatalf("SurfaceDim = %v, want the saved SurfaceContainer %v", got, custom)
	}

	EditTokens(func(tk *theme.Tokens) { tk.Primary = color.RGBA{R: 1, G: 2, B: 3, A: 0xff} })
	d, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(d, &keys); err != nil {
		t.Fatal(err)
	}
	if _, ok := keys["SurfaceContainer"]; ok {
		t.Error("the saved file still has the retired SurfaceContainer key")
	}
	var p persisted
	if err := json.Unmarshal(d, &p); err != nil {
		t.Fatal(err)
	}
	if p.SurfaceDim != custom {
		t.Errorf("saved SurfaceDim = %v, want %v", p.SurfaceDim, custom)
	}
}

func TestSurfaceDimWins(t *testing.T) {
	old := color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xff}
	dim := color.RGBA{R: 0x65, G: 0x43, B: 0x21, A: 0xff}
	writeStore(t, legacyFile(t, old, &dim))
	if got := Logical().SurfaceDim; got != dim {
		t.Errorf("SurfaceDim = %v, want the file's own SurfaceDim %v (not the old key's %v)", got, dim, old)
	}
}
