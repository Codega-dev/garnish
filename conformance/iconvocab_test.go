package conformance

import (
	"os"
	"path/filepath"
	"testing"
)

// vocabGlimmerSrc resolves glimmer the way conformance_ci_test.go does:
// GLIMMER_SRC, else the sibling ../glimmer of the garnish root.
func vocabGlimmerSrc(t *testing.T) string {
	t.Helper()
	if src := os.Getenv("GLIMMER_SRC"); src != "" {
		return src
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(filepath.Dir(cwd), "..", "glimmer")
}

// TestIconVocabularyShips: every icon the vocabulary or KnownGlyphs names is
// a glyph glimmer ships.
func TestIconVocabularyShips(t *testing.T) {
	t.Parallel()
	assets := filepath.Join(vocabGlimmerSrc(t), "icons", "material", "assets")
	if _, err := os.Stat(assets); err != nil {
		t.Fatalf("glimmer icon assets not found at %s: %v", assets, err)
	}
	names := append([]string(nil), KnownGlyphs...)
	for _, v := range IconVocabulary {
		names = append(names, v.Icon)
	}
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(assets, n+".svg")); err != nil {
			t.Errorf("icon %q does not ship in glimmer (%s)", n, assets)
		}
		if !KnownIcon(n) {
			t.Errorf("KnownIcon(%q) = false, want true", n)
		}
	}
}

// TestIconForLabelNormalises: case, surrounding space and a trailing ellipsis
// do not change the lookup; an unknown label answers false.
func TestIconForLabelNormalises(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in    string
		icon  string
		where IconContext
	}{
		{"Reload", "refresh", Anywhere},
		{" refresh ", "refresh", Anywhere},
		{"Remove…", "close", Dense},
		{"Remove...", "close", Dense},
		{"Move Up", "arrow_upward", Dense},
		{"×", "close", Anywhere},
	}
	for _, c := range cases {
		icon, where, ok := IconForLabel(c.in)
		if !ok || icon != c.icon || where != c.where {
			t.Errorf("IconForLabel(%q) = %q, %v, %v; want %q, %v, true", c.in, icon, where, ok, c.icon, c.where)
		}
	}
	for _, in := range []string{"Approve", "Open in canvas", "", "   "} {
		if _, _, ok := IconForLabel(in); ok {
			t.Errorf("IconForLabel(%q) ok = true, want false", in)
		}
	}
	if KnownIcon("rocket_launch") || KnownIcon("") {
		t.Error("KnownIcon must answer false for a glyph outside the vocabulary")
	}
}

// TestKnownGlyphsIncludeDestinations: home, notifications, person and star
// are recognised without a label; mail, apps, widgets and dashboard still
// need one; no verb row was added for them.
func TestKnownGlyphsIncludeDestinations(t *testing.T) {
	t.Parallel()
	for _, n := range []string{"home", "notifications", "person", "star"} {
		if !KnownIcon(n) {
			t.Errorf("KnownIcon(%q) = false, want true", n)
		}
	}
	for _, n := range []string{"mail", "apps", "widgets", "dashboard"} {
		if KnownIcon(n) {
			t.Errorf("KnownIcon(%q) = true, want false", n)
		}
	}
	for _, label := range []string{"Home", "Star", "Favourite"} {
		if _, _, ok := IconForLabel(label); ok {
			t.Errorf("IconForLabel(%q) ok = true, want false (no verb row)", label)
		}
	}
}

// TestLabelOnlyVerbsAreNotVocabulary: a consequential verb never becomes an
// icon, so none may appear as a vocabulary label.
func TestLabelOnlyVerbsAreNotVocabulary(t *testing.T) {
	t.Parallel()
	for _, v := range LabelOnlyVerbs {
		if _, _, ok := IconForLabel(v); ok {
			t.Errorf("label-only verb %q is also an icon vocabulary label", v)
		}
	}
}
