package themeconfig

import (
	"image/color"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

func TestParse_ValidMinimal(t *testing.T) {
	tokens, overrides, err := Parse(filepath.Join("testdata", "valid_minimal.go"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := color.RGBA{0xd0, 0xbc, 0xff, 0xff}
	if tokens.Primary != want {
		t.Errorf("Primary: got %+v want %+v", tokens.Primary, want)
	}
	if tokens.SpacingBase != 4 {
		t.Errorf("SpacingBase: got %d want 4", tokens.SpacingBase)
	}
	if len(overrides) != 0 {
		t.Errorf("expected no overrides, got %d", len(overrides))
	}
}

func TestParse_WithOverrides(t *testing.T) {
	tokens, overrides, err := Parse(filepath.Join("testdata", "valid_with_overrides.go"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if tokens.SpacingBase != 5 {
		t.Errorf("SpacingBase: got %d want 5", tokens.SpacingBase)
	}
	if len(overrides) != 2 {
		t.Fatalf("expected 2 overrides, got %d", len(overrides))
	}
	got := map[string]*render.Style{}
	for _, ov := range overrides {
		got[ov.Path] = ov.Style
	}
	hov := got["ScrollArea.Track"]
	if hov == nil {
		t.Fatal("ScrollArea.Track missing")
	}
	wantBG := color.RGBA{0x10, 0x20, 0x30, 0xff}
	if hov.BackgroundColor == nil || *hov.BackgroundColor != wantBG {
		t.Errorf("ScrollArea.Track.BackgroundColor: got %+v want %+v", hov.BackgroundColor, wantBG)
	}
	if hov.BorderRadius != 24 {
		t.Errorf("Menu.Item.BorderRadius: got %d want 24", hov.BorderRadius)
	}
	if hov.Padding != (render.Box{Left: 8, Top: 4, Right: 8, Bottom: 4}) {
		t.Errorf("ScrollArea.Track.Padding: got %+v", hov.Padding)
	}
	if gutter := got["Editor.Gutter"]; gutter == nil || gutter.BorderWidth != 3 {
		t.Errorf("Editor.Gutter.BorderWidth missing or wrong: %+v", gutter)
	}
}

func TestParse_UnknownField(t *testing.T) {
	_, _, err := Parse(filepath.Join("testdata", "invalid_unknown_field.go"))
	if err == nil {
		t.Fatal("expected error for unknown field, got nil")
	}
	if !strings.Contains(err.Error(), "NotARealField") {
		t.Errorf("error should mention the unknown field name; got %v", err)
	}
}

func TestParse_BadColor(t *testing.T) {
	_, _, err := Parse(filepath.Join("testdata", "invalid_bad_color.go"))
	if err == nil {
		t.Fatal("expected error for 3-element color.RGBA, got nil")
	}
	if !strings.Contains(err.Error(), "color.RGBA") {
		t.Errorf("error should mention color.RGBA; got %v", err)
	}
}

func TestParse_MissingTokens(t *testing.T) {
	_, _, err := Parse(filepath.Join("testdata", "missing_tokens.go"))
	if err == nil {
		t.Fatal("expected error for missing Tokens declaration, got nil")
	}
}

func TestLoad_BuildsCompleteTheme(t *testing.T) {
	th, err := Load(filepath.Join("testdata", "valid_minimal.go"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if th == nil {
		t.Fatal("Load returned nil theme")
	}
	if th.Tokens.Primary != (color.RGBA{0xd0, 0xbc, 0xff, 0xff}) {
		t.Errorf("Primary not preserved through Build: got %+v", th.Tokens.Primary)
	}
	// themes.Build populates default geometry tokens even when only colors
	// were specified — proves Build was called rather than the raw recipe
	// being returned.
	if th.Tokens.Space(3) == 0 {
		t.Errorf("themes.Build did not populate SpacingMd default; tokens=%+v", th.Tokens)
	}
}

func TestLoad_OverrideStampsOntoTheme(t *testing.T) {
	th, err := Load(filepath.Join("testdata", "valid_with_overrides.go"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if th.ScrollArea.Track == nil {
		t.Fatal("ScrollArea.Track override not applied")
	}
	if th.ScrollArea.Track.BorderRadius != 24 {
		t.Errorf("ScrollArea.Track.BorderRadius after override: got %d want 24", th.ScrollArea.Track.BorderRadius)
	}
	wantBG := color.RGBA{0x10, 0x20, 0x30, 0xff}
	if th.ScrollArea.Track.BackgroundColor == nil || *th.ScrollArea.Track.BackgroundColor != wantBG {
		t.Errorf("ScrollArea.Track.BackgroundColor: got %+v want %+v", th.ScrollArea.Track.BackgroundColor, wantBG)
	}
}

func TestResolveStylePtr_KnownPaths(t *testing.T) {
	th := theme.Active()
	cases := []string{"ScrollArea.Track", "ScrollArea.Thumb", "Editor.Gutter", "Editor.LineNumber"}
	for _, p := range cases {
		if _, ok := resolveStylePtr(th, p); !ok {
			t.Errorf("resolveStylePtr(%q) = false; theme paths drifted", p)
		}
	}
}
