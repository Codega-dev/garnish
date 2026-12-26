package conformance_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/testutil"
)

// garnishGlyphSkipDirs is the directory set the glyph gate never scans, fixed
// here so the gate test and the planted-literal test scan exactly the same
// tree. It mirrors the glimmer gate's own skip list: generated or vendored
// trees (docs, testdata, design-bundle, research_notes, reports, web),
// tool output (cmd), the conformance sources themselves (their vocabulary
// keys name glyphs rather than rendering them), version control (.git), and
// the Windows-drive placeholder ("C:").
func garnishGlyphSkipDirs() []string {
	return []string{
		"docs",
		"testdata",
		"cmd",
		"conformance",
		"design-bundle",
		"research_notes",
		"reports",
		"web",
		".git",
		"C:",
	}
}

// garnishGlyphHits runs glimmer's exported glyph scan over root with the
// garnish skip list. It is the thin wrapper the gate test and the
// planted-literal test share, so both exercise the same scan.
func garnishGlyphHits(root string) ([]testutil.GlyphHit, error) {
	return testutil.UnsupportedGlyphLiterals(root, garnishGlyphSkipDirs())
}

// garnishGlyphBacklog excuses single path:rune hits from the gate.
// Shrink-only: TestGarnishGlyphBacklogEntriesAreLive fails on an entry whose
// file is gone or whose rune the scan no longer flags, so the list cannot
// quietly outlive the work. Never add to it — fix the literal instead.
var garnishGlyphBacklog = map[string]string{}

// glyphHitRel renders a hit path repo-relative with forward slashes. The
// glimmer scan may return either an absolute path (joined to the root it was
// given) or a root-relative path; an absolute path is made relative to
// garnishRoot, while an already-relative path is used as-is.
func glyphHitRel(garnishRoot string, p string) string {
	if !filepath.IsAbs(p) {
		return filepath.ToSlash(p)
	}
	rel, err := filepath.Rel(garnishRoot, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}

// glyphHitKey is the backlog key for a hit: repo-relative forward-slash path
// plus the rune, e.g. "pages/plugins.go:U+2296".
func glyphHitKey(garnishRoot string, h testutil.GlyphHit) string {
	rel := glyphHitRel(garnishRoot, h.Path)
	return fmt.Sprintf("%s:U+%04X", rel, h.Rune)
}

// glyphHitUnderColonDir reports whether a hit sits under a directory whose
// name contains a colon (a Windows-drive root or similar that the scan should
// never descend into). The skip list carries "C:" for the common case; this
// generalizes it to any colon-named directory.
func glyphHitUnderColonDir(garnishRoot string, h testutil.GlyphHit) bool {
	rel := glyphHitRel(garnishRoot, h.Path)
	for _, part := range strings.Split(rel, "/") {
		if strings.Contains(part, ":") {
			return true
		}
	}
	return false
}

// TestGarnishGlyphConformance is the garnish half of the glyph-coverage gate:
// every non-test Go string literal in the garnish tree must only use runes
// the bundled UI font draws. Glimmer draws UI text with Geist and never falls
// back to another font within a run, so a rune Geist lacks renders as a
// missing-glyph box. A hit fails with the fix direction; the only exemption
// is garnishGlyphBacklog, which is itself checked live by
// TestGarnishGlyphBacklogEntriesAreLive.
func TestGarnishGlyphConformance(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("TestGarnishGlyphConformance scans every non-test Go string literal in garnish and is " +
			"full-tier only")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish

	hits, err := garnishGlyphHits(garnishRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hits {
		if glyphHitUnderColonDir(garnishRoot, h) {
			continue
		}
		if _, ok := garnishGlyphBacklog[glyphHitKey(garnishRoot, h)]; ok {
			continue
		}
		t.Errorf("%s:%d: U+%04X %c in %q has no glyph in the bundled UI font; "+
			"use an icon (Button.SetIconName / Avatar.Icon) or words",
			filepath.ToSlash(h.Path), h.Line, h.Rune, h.Rune, h.Literal)
	}
}

// TestGarnishGlyphBacklogEntriesAreLive checks the shrink-only backlog in both
// directions: an entry whose file is gone, or whose rune the scan no longer
// flags at that path, fails so the list cannot outlive the work it excuses.
func TestGarnishGlyphBacklogEntriesAreLive(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("TestGarnishGlyphBacklogEntriesAreLive sweeps the real tree and is full-tier only")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish

	hits, err := garnishGlyphHits(garnishRoot)
	if err != nil {
		t.Fatal(err)
	}
	live := map[string]bool{}
	for _, h := range hits {
		if glyphHitUnderColonDir(garnishRoot, h) {
			continue
		}
		live[glyphHitKey(garnishRoot, h)] = true
	}
	for key, reason := range garnishGlyphBacklog {
		slash := strings.LastIndex(key, ":")
		if slash < 0 {
			t.Errorf("garnishGlyphBacklog[%q] is not a path:U+XXXX key — fix the key (%s)", key, reason)
			continue
		}
		if _, err := os.Stat(filepath.Join(garnishRoot, filepath.FromSlash(key[:slash]))); err != nil {
			t.Errorf("garnishGlyphBacklog[%q] (%s) names a file that no longer exists — remove the entry", key, reason)
			continue
		}
		if !live[key] {
			t.Errorf("garnishGlyphBacklog[%q] (%s) no longer flags — the literal was fixed, remove the entry "+
				"(an exemption that excuses nothing hides the next regression in that file)", key, reason)
		}
	}
}

// TestGarnishGlyphGateSeesAPlantedLiteral proves the gate scan flags tofu: a
// temp tree holding a file with an envelope rune is reported with its rune,
// while the same literal under a skipped directory is not.
func TestGarnishGlyphGateSeesAPlantedLiteral(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, src string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pages/x.go", "package pages\n\nvar x = \"✉ hi\"\n")
	write("docs/y.go", "package skipped\n\nvar y = \"✉ hi\"\n")

	hits, err := garnishGlyphHits(dir)
	if err != nil {
		t.Fatal(err)
	}
	var flagged []testutil.GlyphHit
	for _, h := range hits {
		rel := glyphHitRel(dir, h.Path)
		if strings.HasPrefix(rel, "docs/") {
			t.Errorf("a literal under the skipped docs/ directory was reported: %s:%d", rel, h.Line)
			continue
		}
		flagged = append(flagged, h)
	}
	if len(flagged) != 1 {
		t.Fatalf("want exactly the one planted hit in pages/x.go, got %d: %v", len(flagged), flagged)
	}
	if flagged[0].Rune != '✉' {
		t.Errorf("planted hit rune = U+%04X, want U+2709", flagged[0].Rune)
	}
}
