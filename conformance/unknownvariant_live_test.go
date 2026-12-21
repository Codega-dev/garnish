package conformance

import (
	"path/filepath"
	"runtime"
	"testing"

	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// TestUnknownVariant_FilterClauseRowLive pins that the FilterEditor "Inline"
// in pages/filter_clause_row.glimmer.go resolves under the unknown-variant
// rule. Bug 59f0d92d-c1a1-4a71-823a-f9214ee5306f reported `unknown variant
// "Inline" on base "FilterEditor"` with "(none registered)" against an older
// glimmer: the FilterEditor variants are registered by glimmer
// inputs/filter_editor_catalog.go, so at head the rule must stay silent on
// the real page file, and the finding cannot come back unnoticed.
func TestUnknownVariant_FilterClauseRowLive(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	garnishRoot := filepath.Dir(filepath.Dir(thisFile))
	pagesDir := filepath.Join(garnishRoot, "pages")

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
// real file, and the finding cannot come back unnoticed.
func TestUnknownVariant_GanttFigureLive(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	garnishRoot := filepath.Dir(filepath.Dir(thisFile))
	glimmerRoot := filepath.Join(garnishRoot, "..", "glimmer")
	inputsDir := filepath.Join(glimmerRoot, "inputs")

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
