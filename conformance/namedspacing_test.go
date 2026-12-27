package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// namedSpacingGlimmer is the designer-owned half of the gap fixture: a
// layout gap in generated output is still a role the generator should have
// named, so .glimmer.go files stay in scope for this rule.
const namedSpacingGlimmer = `package p

import "github.com/ricochet2200/glimmer/layout"

func (p *P) Build() {
	_ = layout.NewVerticalLayout(theme.Active().Tokens.Space(2))
}

type P struct{}
`

// TestNamedSpacingFlagsRoleValues pins the rule's contract: a bare unit
// count in a layout gap (units 1-3) or a Gap field, or in a render.Box side
// or Padding (units 2, 3, 4, 6), flags with the role the count means. A
// 1-unit inset has no role, a role constant already names its job, other
// integers are not role values, and refscreens reference screens stays out of
// scope.
func TestNamedSpacingFlagsRoleValues(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"gap.go": "package w\n" +
			"import \"github.com/ricochet2200/glimmer/layout\"\n" +
			"func b() {\n" +
			"\t_ = layout.NewVerticalLayout(tk.Space(1))\n" + // GapUnitTight
			"\t_ = layout.NewHorizontalLayout(tk.Space(2))\n" + // GapUnitDefault
			"\t_ = layout.NewGridLayout(3, tk.Space(3), tk.Space(3))\n" + // GapUnitLoose x2
			"\t_ = layout.NewVerticalLayout(tk.Space(0))\n" + // sentinel, not a role
			"\t_ = layout.NewVerticalLayout(tk.Space(48))\n" + // a size, not a role
			"}\n",
		"box.go": "package w\n" +
			"import \"github.com/ricochet2200/glimmer/render\"\n" +
			"var _ = render.Box{Left: tk.Space(2), Top: tk.Space(3)}\n" + // InsetUnitSm, InsetUnitMd
			"var _ = render.Box{Left: tk.Space(4), Top: tk.Space(6)}\n" + // InsetUnitLg, InsetUnitXL
			"var _ = render.Box{Left: tk.Space(1)}\n" + // no 1-unit inset role
			"var _ = render.Box{Left: tk.Space(0)}\n", // sentinel
		"fields.go": "package w\n" +
			"func b() {\n" +
			"\tgrp.Gap = tk.Space(2)\n" + // GapUnitDefault
			"\t_ = T{RowGap: tk.Space(1)}\n" + // GapUnitTight, keyed form
			"\tst.Padding = tk.Space(4)\n" + // InsetUnitLg
			"\t_ = T{Padding: tk.Space(3)}\n" + // InsetUnitMd, keyed form
			"\tgrp.Gap = tk.Space(8)\n" + // 8 units is no gap role
			"\tgrp.Gap = theme.GapUnitTight\n" + // already named
			"\t_ = layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault))\n" + // already named
			"\tbox := render.Box{Left: tk.Space(2)} // conformance:ignore named-spacing -- deliberate\n" + // directive
			"\t_, _, _ = grp, st, box\n" +
			"}\n",
		"gen.glimmer.go": namedSpacingGlimmer, // generated output is still in scope
		"cards/refscreens/scratch.go": "package w\n" +
			"import \"github.com/ricochet2200/glimmer/layout\"\n" +
			"func b() { _ = layout.NewVerticalLayout(tk.Space(2)) }\n",
	})

	got := byRule(CheckNamedSpacing(cfg), ruleNamedSpacing)

	if n := len(findingsIn(got, "gap.go")); n != 4 {
		t.Errorf("gap.go: want 4 findings (1/2/3/3-unit gaps; 0 and 48 exempt), got %d: %+v", n, findingsIn(got, "gap.go"))
	}
	if n := len(findingsIn(got, "box.go")); n != 4 {
		t.Errorf("box.go: want 4 findings (2/3/4/6-unit sides; 0 and 1 exempt), got %d: %+v", n, findingsIn(got, "box.go"))
	}
	if n := len(findingsIn(got, "fields.go")); n != 4 {
		t.Errorf("fields.go: want 4 findings (Gap, RowGap, Padding x2; 8-unit, named and ignored exempt), got %d: %+v", n, findingsIn(got, "fields.go"))
	}
	if n := len(findingsIn(got, "gen.glimmer.go")); n != 1 {
		t.Errorf("gen.glimmer.go: generated output is in scope, want 1 finding, got %d: %+v", n, findingsIn(got, "gen.glimmer.go"))
	}
	if n := len(findingsIn(got, "scratch.go")); n != 1 {
		t.Errorf("scratch.go (cards/refscreens reference screen): want 1 blocking finding, got %d: %+v", n, findingsIn(got, "scratch.go"))
	}
	// An unlisted file blocks: new code names its roles from the start.
	// Every finding must name the role the count means.
	for _, f := range got {
		if f.Severity != Blocking {
			t.Errorf("%s:%d: severity = %v, want blocking (unlisted file)", f.File, f.Line, f.Severity)
		}
		if !strings.Contains(f.Message, "above the named-spacing backlog") {
			t.Errorf("%s:%d: blocking finding must carry the backlog prefix, got %q", f.File, f.Line, f.Message)
		}
	}
	joined := ""
	for _, f := range got {
		joined += f.Message + "\n"
	}
	for _, want := range []string{
		"GapUnitTight", "GapUnitDefault", "GapUnitLoose",
		"InsetUnitSm", "InsetUnitMd", "InsetUnitLg", "InsetUnitXL",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("messages miss the %s role:\n%s", want, joined)
		}
	}
}

// TestNamedSpacingBacklogShrinkOnly enforces the exact-match discipline of
// the shrink-only map: unlike the log-on-fall backlogs, this map must match
// the tree exactly, so a migration prunes its entry in the same change. It
// fails on a file with findings and no entry, on a count above its entry,
// on an entry above the count, and on an entry whose file is clean or
// missing — then runs the same comparison against the real tree.
func TestNamedSpacingBacklogShrinkOnly(t *testing.T) {
	t.Parallel()
	always := func(string) bool { return true }
	never := func(string) bool { return false }

	if got := namedSpacingBacklogProblems(
		map[string]int{"cards/old.go": 1, "cards/new.go": 2},
		map[string]int{"cards/old.go": 1},
		always,
	); len(got) != 1 || !strings.Contains(got[0], "cards/new.go") || !strings.Contains(got[0], "no entry") {
		t.Errorf("file with findings and no entry must fail naming the file, got %v", got)
	}

	if got := namedSpacingBacklogProblems(
		map[string]int{"cards/grew.go": 3},
		map[string]int{"cards/grew.go": 1},
		always,
	); len(got) != 1 || !strings.Contains(got[0], "cards/grew.go") || !strings.Contains(got[0], "rose") {
		t.Errorf("count above its entry must fail as a rise, got %v", got)
	}

	if got := namedSpacingBacklogProblems(
		map[string]int{"cards/fell.go": 1},
		map[string]int{"cards/fell.go": 2},
		always,
	); len(got) != 1 || !strings.Contains(got[0], "cards/fell.go") {
		t.Errorf("entry above the count must fail, got %v", got)
	}

	if got := namedSpacingBacklogProblems(
		map[string]int{},
		map[string]int{"cards/clean.go": 1},
		always,
	); len(got) != 1 || !strings.Contains(got[0], "cards/clean.go") {
		t.Errorf("entry whose file is clean must fail, got %v", got)
	}

	if got := namedSpacingBacklogProblems(
		map[string]int{},
		map[string]int{"cards/gone.go": 1},
		never,
	); len(got) != 1 || !strings.Contains(got[0], "cards/gone.go") {
		t.Errorf("entry whose file is missing must fail, got %v", got)
	}

	if got := namedSpacingBacklogProblems(
		map[string]int{"cards/even.go": 2},
		map[string]int{"cards/even.go": 2},
		always,
	); len(got) != 0 {
		t.Errorf("exact match must pass quietly, got %v", got)
	}

	// The live map against the real tree: reads both repos and writes
	// nothing; no theme, env or cwd.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd) // .../garnish/conformance -> .../garnish
	glimmerSrc := filepath.Join(garnishRoot, "..", "glimmer")
	cfg := DefaultConfig(glimmerSrc, garnishRoot)
	counts := map[string]int{}
	for _, f := range byRule(CheckNamedSpacing(cfg), ruleNamedSpacing) {
		// Group by the rule's backlog key: the file's path relative to
		// the repo root that holds it (the same key CheckNamedSpacing
		// looks up in namedSpacingBacklog).
		var key string
		if rel, err := filepath.Rel(garnishRoot, f.File); err == nil && !strings.HasPrefix(rel, "..") {
			key = filepath.ToSlash(rel)
		} else if rel, err := filepath.Rel(glimmerSrc, f.File); err == nil && !strings.HasPrefix(rel, "..") {
			key = filepath.ToSlash(rel)
		} else {
			t.Errorf("named-spacing finding outside both roots: %s", f.File)
			continue
		}
		counts[key]++
	}
	exists := func(key string) bool {
		if _, err := os.Stat(filepath.Join(garnishRoot, filepath.FromSlash(key))); err == nil {
			return true
		}
		_, err := os.Stat(filepath.Join(glimmerSrc, filepath.FromSlash(key)))
		return err == nil
	}
	for _, p := range namedSpacingBacklogProblems(counts, namedSpacingBacklog, exists) {
		t.Error(p)
	}
}
