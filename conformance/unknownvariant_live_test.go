package conformance

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// Bug 7eaa4c97-72b5-4823-a00a-3d061194953f: under mci's gate (-trimpath),
// runtime.Caller returns a path that is not on disk, so these live tests
// scanned a missing directory and passed without checking anything. Roots
// come from os.Getwd() and GLIMMER_SRC instead, and each scanned directory
// must exist and hold .go files.

// garnishRootFromCwd returns the garnish root: the parent of the package
// directory a test runs in.
func garnishRootFromCwd(t *testing.T) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(cwd)
}

// glimmerRootFromEnv returns GLIMMER_SRC when set, else the sibling
// ../glimmer of the garnish root.
func glimmerRootFromEnv(t *testing.T, garnishRoot string) string {
	t.Helper()
	if src := os.Getenv("GLIMMER_SRC"); src != "" {
		return src
	}
	return filepath.Join(garnishRoot, "..", "glimmer")
}

// requireGoFiles fails the test when dir does not exist or holds no .go
// files, so a live scan can never pass without checking anything.
func requireGoFiles(t *testing.T, dir string) {
	t.Helper()
	count := 0
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && filepath.Ext(path) == ".go" {
			count++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scanned directory %q is not readable: %v", dir, err)
	}
	if count == 0 {
		t.Fatalf("scanned directory %q holds no .go files", dir)
	}
}

// TestUnknownVariant_FilterClauseRowLive pins that the FilterEditor "Inline"
// in pages/filter_clause_row.glimmer.go resolves under the unknown-variant
// rule. Bug 59f0d92d-c1a1-4a71-823a-f9214ee5306f reported `unknown variant
// "Inline" on base "FilterEditor"` with "(none registered)" against an older
// glimmer: the FilterEditor variants are registered by glimmer
// inputs/filter_editor_catalog.go, so at head the rule must stay silent on
// the real page file, and the finding cannot come back unnoticed. Bug
// 7eaa4c97-72b5-4823-a00a-3d061194953f: never resolve the root with
// runtime.Caller — under -trimpath its path is not on disk.
func TestUnknownVariant_FilterClauseRowLive(t *testing.T) {
	t.Parallel()
	garnishRoot := garnishRootFromCwd(t)
	pagesDir := filepath.Join(garnishRoot, "pages")
	requireGoFiles(t, pagesDir)

	v, ok := glimcat.LookupVariant("FilterEditor", "Inline")
	if !ok {
		t.Fatalf("FilterEditor \"Inline\" is not registered; FilterEditor variants: %v", glimcat.Variants("FilterEditor"))
	}
	if v.Name != "Inline" {
		t.Errorf("LookupVariant(\"FilterEditor\", \"Inline\") returned %q, want \"Inline\"", v.Name)
	}

	cfg := Config{Roots: []Root{{Dir: pagesDir, RepoRoot: garnishRoot, Repo: "garnish", Tier: Consumer}}}

	got := findingsIn(byRule(CheckUnknownVariant(cfg), ruleUnknownVariant), "filter_clause_row.glimmer.go")
	if len(got) != 0 {
		t.Errorf("unknown-variant rule reported %d finding(s) in filter_clause_row.glimmer.go, want 0", len(got))
		for _, f := range got {
			t.Errorf("line %d: %s", f.Line, f.Message)
		}
	}
}

// TestUnknownVariant_GanttFigureLive pins that the Tree "GanttFigure"
// variant used by glimmer inputs/gantt_figure.go resolves under the
// unknown-variant rule. Bug 02ef9f7c-1156-47e9-8504-8788e20f476e reported
// `unknown variant "GanttFigure" on base "Tree"` against an older glimmer
// registry: the GanttFigure variant is registered by glimmer
// inputs/variants_builtin.go, so at head the rule must stay silent on the
// real file, and the finding cannot come back unnoticed. Bug
// 7eaa4c97-72b5-4823-a00a-3d061194953f: never resolve the root with
// runtime.Caller — under -trimpath its path is not on disk.
func TestUnknownVariant_GanttFigureLive(t *testing.T) {
	t.Parallel()
	garnishRoot := garnishRootFromCwd(t)
	glimmerRoot := glimmerRootFromEnv(t, garnishRoot)
	inputsDir := filepath.Join(glimmerRoot, "inputs")
	requireGoFiles(t, inputsDir)

	v, ok := glimcat.LookupVariant("Tree", "GanttFigure")
	if !ok {
		t.Fatalf("Tree \"GanttFigure\" is not registered; Tree variants: %v", glimcat.Variants("Tree"))
	}
	if v.Name != "GanttFigure" {
		t.Errorf("LookupVariant(\"Tree\", \"GanttFigure\") returned %q, want \"GanttFigure\"", v.Name)
	}

	cfg := Config{Roots: []Root{{Dir: inputsDir, RepoRoot: glimmerRoot, Repo: "glimmer", Tier: Framework}}}

	got := findingsIn(byRule(CheckUnknownVariant(cfg), ruleUnknownVariant), "gantt_figure.go")
	if len(got) != 0 {
		t.Errorf("unknown-variant rule reported %d finding(s) in gantt_figure.go, want 0", len(got))
		for _, f := range got {
			t.Errorf("line %d: %s", f.Line, f.Message)
		}
	}
}
