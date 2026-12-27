package conformance

import "testing"

// Tests for the 2026-08-01 widening: layout constructor gaps and
// render.Style BorderWidth join custom-spacing; render.Style BorderRadius
// joins magic-geometry; both rules skip generated *.glimmer.go files.

func TestCheckCustomSpacingLayoutGaps(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go":         "package w\nimport \"github.com/ricochet2200/glimmer/layout\"\nfunc b() { _ = layout.NewVerticalLayout(8) }\n",
		"badgrid.go":     "package w\nimport \"github.com/ricochet2200/glimmer/layout\"\nfunc b() { _ = layout.NewGridLayout(3, 8, 12) }\n",
		"good.go":        "package w\nimport (\n\t\"github.com/ricochet2200/glimmer/layout\"\n\t\"github.com/ricochet2200/glimmer/theme\"\n)\nfunc b() { _ = layout.NewVerticalLayout(theme.Active().Tokens.Space(2)) }\n",
		"zeroone.go":     "package w\nimport \"github.com/ricochet2200/glimmer/layout\"\nfunc b() { _ = layout.NewHorizontalLayout(0); _ = layout.NewVerticalLayout(1) }\n",
		"gen.glimmer.go": "package w\nimport \"github.com/ricochet2200/glimmer/layout\"\nfunc (x *X) Build() { _ = layout.NewVerticalLayout(8) }\ntype X struct{}\n",
	})
	got := CheckCustomSpacing(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: literal gap must flag, got %d: %+v", n, got)
	}
	// GridLayout's first arg is a column count, not spacing — only the two
	// spacing args may flag.
	if n := len(findingsIn(got, "badgrid.go")); n != 2 {
		t.Errorf("badgrid.go: grid spacing args must flag twice (not cols), got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: Space(mult) gap must not flag, got %d", n)
	}
	if n := len(findingsIn(got, "zeroone.go")); n != 0 {
		t.Errorf("zeroone.go: 0 and 1 gaps are allowed, got %d", n)
	}
	if n := len(findingsIn(got, "gen.glimmer.go")); n != 0 {
		t.Errorf("gen.glimmer.go: generated files are skipped, got %d", n)
	}
}

func TestCheckCustomSpacingBorderWidth(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go":      "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nvar s = render.Style{BorderWidth: 2}\n",
		"hairline.go": "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nvar s = render.Style{BorderWidth: 1}\n",
	})
	got := CheckCustomSpacing(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: literal BorderWidth must flag, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "hairline.go")); n != 0 {
		t.Errorf("hairline.go: BorderWidth 1 is a hairline, allowed, got %d", n)
	}
}

func TestCheckCustomSpacingBoxStillFlags(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go": "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nvar b = render.Box{Left: 8, Top: 0}\n",
	})
	if n := len(findingsIn(CheckCustomSpacing(cfg), "bad.go")); n != 1 {
		t.Errorf("bad.go: Box literal must still flag exactly once, got %d", n)
	}
}

func TestCheckMagicGeometryBorderRadius(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go":    "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nvar s = render.Style{BorderRadius: 8}\n",
		"square.go": "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nvar s = render.Style{BorderRadius: 0}\n",
	})
	got := CheckMagicGeometry(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: literal BorderRadius must flag, got %d: %+v", n, got)
	}
	if n := len(findingsIn(got, "square.go")); n != 0 {
		t.Errorf("square.go: BorderRadius 0 (square) is allowed, got %d", n)
	}
}
