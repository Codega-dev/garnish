package pages

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/glimmervariantsrc"
	"example.com/garnish/cards"
)

// TestExplorerRoots_AddsGlimmerInDevMode: in dev mode the designer explorer's
// root list includes the local glimmer checkout as a root beside the
// project. Skips when glimmer can't be located (no toolchain / not a dev
// checkout) so it doesn't fail such environments.
func TestExplorerRoots_AddsGlimmerInDevMode(t *testing.T) {
	gr, err := glimmervariantsrc.GlimmerRoot()
	if err != nil {
		t.Skipf("glimmer not locatable (%v); skipping", err)
	}
	old := cards.DevEditGlimmerVariants
	cards.DevEditGlimmerVariants = true
	t.Cleanup(func() { cards.DevEditGlimmerVariants = old })
	prevDiscover := discoverPluginViewDirs
	discoverPluginViewDirs = func(string) map[string]string { return nil }
	t.Cleanup(func() { discoverPluginViewDirs = prevDiscover })

	// A temp dir stands in for the project root (unrelated to glimmer, so the
	// "already inside root" guard doesn't fire).
	roots := explorerRoots(t.TempDir(), nil)
	if len(roots) != 2 {
		t.Fatalf("expected project + glimmer roots, got %d: %+v", len(roots), roots)
	}
	if roots[1].Label != "glimmer" {
		t.Errorf("second root should be labelled glimmer, got %q", roots[1].Label)
	}
	// The glimmer root is the checkout's module root: widget packages
	// live at the repository root, so the tree opens directly onto
	// files/, inputs/, ….
	want := filepath.Clean(filepath.FromSlash(gr))
	if roots[1].Path != want {
		t.Errorf("second root path = %q, want the glimmer module root %q", roots[1].Path, want)
	}
}

// TestExplorerRoots_SkipsGlimmerWhenProjectIsGlimmer: opening the glimmer
// checkout itself as the project adds no extra glimmer root, since the
// subtree is already visible.
func TestExplorerRoots_SkipsGlimmerWhenProjectIsGlimmer(t *testing.T) {
	gr, err := glimmervariantsrc.GlimmerRoot()
	if err != nil {
		t.Skipf("glimmer not locatable (%v); skipping", err)
	}
	old := cards.DevEditGlimmerVariants
	cards.DevEditGlimmerVariants = true
	t.Cleanup(func() { cards.DevEditGlimmerVariants = old })
	prevDiscover := discoverPluginViewDirs
	discoverPluginViewDirs = func(string) map[string]string { return nil }
	t.Cleanup(func() { discoverPluginViewDirs = prevDiscover })

	moduleDir := filepath.Clean(filepath.FromSlash(gr))
	for _, project := range []string{moduleDir} {
		roots := explorerRoots(project, nil)
		if len(roots) != 1 {
			t.Errorf("project %q: expected only the project root, got %+v", project, roots)
		}
	}
}

// TestExplorerRoots_ViewFoldersAreRoots: configured plugin view folders
// that exist on disk appear as roots labelled by plugin name; missing
// ones are skipped.
func TestExplorerRoots_ViewFoldersAreRoots(t *testing.T) {
	old := cards.DevEditGlimmerVariants
	cards.DevEditGlimmerVariants = false
	t.Cleanup(func() { cards.DevEditGlimmerVariants = old })
	prevDiscover := discoverPluginViewDirs
	discoverPluginViewDirs = func(string) map[string]string { return nil }
	t.Cleanup(func() { discoverPluginViewDirs = prevDiscover })

	present := t.TempDir()
	if err := os.WriteFile(filepath.Join(present, "bugs.glimmer.go"), []byte(`package views`), 0o644); err != nil {
		t.Fatal(err)
	}
	roots := explorerRoots(t.TempDir(), map[string]string{
		"mci":   present,
		"empty": filepath.Join(t.TempDir(), "absent"),
	})
	if len(roots) != 2 {
		t.Fatalf("expected project + mci roots, got %d: %+v", len(roots), roots)
	}
	if roots[1].Label != "mci" || roots[1].Path != present {
		t.Errorf("second root = %+v, want the mci view folder", roots[1])
	}
}

// TestExplorerRoots_ProjectOnlyWhenFlagOff: with the dev flag off and no
// view folders, the explorer has just the project root.
func TestExplorerRoots_ProjectOnlyWhenFlagOff(t *testing.T) {
	old := cards.DevEditGlimmerVariants
	cards.DevEditGlimmerVariants = false
	t.Cleanup(func() { cards.DevEditGlimmerVariants = old })
	prevDiscover := discoverPluginViewDirs
	discoverPluginViewDirs = func(string) map[string]string { return nil }
	t.Cleanup(func() { discoverPluginViewDirs = prevDiscover })

	roots := explorerRoots(t.TempDir(), nil)
	if len(roots) != 1 {
		t.Fatalf("expected only the project root with the flag off, got %+v", roots)
	}
}

// TestExplorerRoots_DiscoversSiblingPluginViews: discovered sibling view
// folders appear as roots labelled by plugin name without any settings
// entry; a discovered plugin already configured keeps the configured path,
// and discovered folders inside the project or without glimmer files are
// skipped.
func TestExplorerRoots_DiscoversSiblingPluginViews(t *testing.T) {
	old := cards.DevEditGlimmerVariants
	cards.DevEditGlimmerVariants = false
	t.Cleanup(func() { cards.DevEditGlimmerVariants = old })

	project := t.TempDir()
	wiki := t.TempDir()
	if err := os.WriteFile(filepath.Join(wiki, "status.glimmer.go"), []byte("package views"), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	configured := t.TempDir()
	if err := os.WriteFile(filepath.Join(configured, "bugs.glimmer.go"), []byte(`package views`), 0o644); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(project, "pages")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inside, "local.glimmer.go"), []byte(`package views`), 0o644); err != nil {
		t.Fatal(err)
	}
	prevDiscover := discoverPluginViewDirs
	discoverPluginViewDirs = func(string) map[string]string {
		return map[string]string{
			"wiki":   wiki,
			"empty":  empty,
			"mci":    configured,
			"inside": inside,
		}
	}
	t.Cleanup(func() { discoverPluginViewDirs = prevDiscover })

	roots := explorerRoots(project, map[string]string{"mci": configured})
	labels := map[string]string{}
	for _, r := range roots {
		labels[r.Label] = r.Path
	}
	if labels["wiki"] != wiki {
		t.Errorf("discovered wiki views missing, roots=%+v", roots)
	}
	if labels["mci"] != configured {
		t.Errorf("configured mci path should win, roots=%+v", roots)
	}
	if _, ok := labels["empty"]; ok {
		t.Errorf("folder without glimmer files should be skipped, roots=%+v", roots)
	}
	if _, ok := labels["inside"]; ok {
		t.Errorf("folder inside the project should be skipped, roots=%+v", roots)
	}
}

// TestDefaultDiscoverPluginViewDirs_FindsSiblingCheckouts: a fixture base
// holding omni/plugins/<name>/pages and mci/cards is discovered from a
// project root beside them; a plugin with neither cards/ nor pages/ is
// skipped. Layouts resolve to the plugin root.
func TestDefaultDiscoverPluginViewDirs_FindsSiblingCheckouts(t *testing.T) {
	base := t.TempDir()
	wikiRoot := filepath.Join(base, "omni", "plugins", "wiki")
	if err := os.MkdirAll(filepath.Join(wikiRoot, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wikiRoot, "pages", "drafts.glimmer.go"), []byte("package views"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "omni", "plugins", "bare"), 0o755); err != nil {
		t.Fatal(err)
	}
	mciRoot := filepath.Join(base, "mci")
	if err := os.MkdirAll(filepath.Join(mciRoot, "cards"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mciRoot, "cards", "status.glimmer.go"), []byte(`package views`), 0o644); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(base, "proj")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	got := defaultDiscoverPluginViewDirs(project)
	if got["wiki"] != wikiRoot {
		t.Errorf("wiki = %q, want %q (all=%+v)", got["wiki"], wikiRoot, got)
	}
	if got["mci"] != mciRoot {
		t.Errorf("mci = %q, want %q (all=%+v)", got["mci"], mciRoot, got)
	}
	if _, ok := got["bare"]; ok {
		t.Errorf("plugin without a view dir should be skipped (all=%+v)", got)
	}
}
