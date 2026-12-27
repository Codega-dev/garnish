package conformance

import (
	"strings"
	"testing"
)

func TestCheckCustomSpacing_flagsAndPasses(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		// Two non-zero literal fields → two findings; the 0 is the allowed sentinel.
		"bad.go": "package w\n" +
			"import \"github.com/ricochet2200/glimmer/render\"\n" +
			"var pad = render.Box{Left: 8, Right: 0, Top: 4}\n",
		// Token-sourced fields are selectors, not literals → no findings.
		"good.go": "package w\n" +
			"import (\n" +
			"\t\"github.com/ricochet2200/glimmer/render\"\n" +
			"\t\"github.com/ricochet2200/glimmer/theme\"\n" +
			")\n" +
			"func f() render.Box {\n" +
			"\ttk := theme.Active().Tokens\n" +
			"\treturn render.Box{Left: tk.SpacingSm, Right: tk.SpacingSm}\n" +
			"}\n",
		// A file that never imports render can't paint a Box → skipped entirely.
		"unrelated.go": "package w\nvar n = 8\n",
	})

	got := CheckCustomSpacing(cfg)

	if n := len(findingsIn(got, "bad.go")); n != 2 {
		t.Errorf("bad.go: want 2 findings (Left, Top; Right:0 exempt), got %d: %+v", n, findingsIn(got, "bad.go"))
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: token-sourced padding must not flag, got %d: %+v", n, findingsIn(got, "good.go"))
	}
	if n := len(findingsIn(got, "unrelated.go")); n != 0 {
		t.Errorf("unrelated.go: want 0 findings, got %d: %+v", n, findingsIn(got, "unrelated.go"))
	}
}

func TestCheckCustomSpacing_exemptionSuppresses(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"chrome.go": "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nvar p = render.Box{Left: 6, Right: 6}\n",
	})
	cfg.Exemptions = map[string][]string{ruleCustomSpacing: {"chrome.go"}}

	if got := CheckCustomSpacing(cfg); len(got) != 0 {
		t.Errorf("exempted file should produce no findings, got %+v", got)
	}
}

func TestCheckCustomSpacing_ignoreCommentSuppresses(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go": "package w\n" +
			"import \"github.com/ricochet2200/glimmer/render\"\n" +
			"var a = render.Box{Left: 8}\n" + // line 3: flagged
			"var b = render.Box{Left: 8} // conformance:ignore custom-spacing -- optical alignment\n" + // line 4: trailing override
			"// conformance:ignore custom-spacing -- intentional\n" +
			"var c = render.Box{Left: 8}\n" + // line 6: standalone override above
			"var d = render.Box{Left: 8} // conformance:ignore magic-geometry -- wrong rule\n", // line 7: flagged
	})

	got := CheckCustomSpacing(cfg)
	lines := map[int]bool{}
	for _, f := range findingsIn(got, "bad.go") {
		lines[f.Line] = true
	}
	if !lines[3] {
		t.Errorf("line 3 should flag, got lines %v (%+v)", lines, got)
	}
	if lines[4] {
		t.Errorf("line 4 has a trailing override and must not flag (%+v)", got)
	}
	if lines[6] {
		t.Errorf("line 6 has a standalone override above and must not flag (%+v)", got)
	}
	if !lines[7] {
		t.Errorf("line 7 names another rule and should still flag (%+v)", got)
	}
}

func TestCheckCustomSpacing_goOnly(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"note.txt": "render.Box{Left: 8}\n",
		"bad.go":   "package w\nimport \"github.com/ricochet2200/glimmer/render\"\nvar p = render.Box{Left: 8}\n",
	})
	got := CheckCustomSpacing(cfg)
	if n := len(findingsIn(got, "note.txt")); n != 0 {
		t.Errorf("non-Go file must never flag, got %+v", findingsIn(got, "note.txt"))
	}
	if n := len(findingsIn(got, "bad.go")); n != 1 {
		t.Errorf("bad.go: want 1 finding, got %d: %+v", n, got)
	}
}

// TestCustomSpacingNamedConstants pins the named-declaration check: an int
// const, var, := local or keyed composite-literal field whose name marks it
// as spacing and whose value is a non-zero integer literal is raw pixels
// behind a name. A Mult/Multiple/Units suffix already speaks in Space
// multiples, a zero is the no-spacing sentinel, the ignore directive and the
// generated-file skip silences the rule, reference screens are scanned like
// any other tracked code, and anything else
// (a call, a float, an unmarked name) is not a named spacing constant.
func TestCustomSpacingNamedConstants(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go": "package w\n" +
			"const padTop = 8\n" + // flagged: int const
			"var sideGap = 4\n" + // flagged: int var
			"const dash, gap = 6, 4\n" + // flagged once: gap (dash is not a spacing word)
			"func f() {\n" +
			"\tinset := 6\n" + // flagged: := local
			"\t_ = T{margin: 8}\n" + // flagged: keyed composite-literal field
			"\t_ = inset\n" +
			"}\n" +
			"type T struct{ margin int }\n",
		"good.go": "package w\n" +
			"const padMult = 2\n" + // Mult suffix: Space multiples, carved out
			"var gapUnits = 3\n" + // Units suffix: Space multiples, carved out
			"const insetMultiple = 4\n" + // Multiple suffix: Space multiples, carved out
			"const zeroPad = 0\n" + // zero is the no-spacing sentinel
			"func f() {\n" +
			"\tpad := tk.Space(2)\n" + // a call is already resolved, not a literal
			"\t_ = pad\n" +
			"}\n",
		"ignored.go": "package w\n" +
			"const gapFoo = 8 // conformance:ignore custom-spacing -- deliberate\n" +
			"// conformance:ignore custom-spacing -- deliberate\n" +
			"var gapBar = 8\n",
		"gen.glimmer.go":              "package w\nconst padGen = 8\n",
		"cards/refscreens/scratch.go": "package w\nconst padScratch = 8\n",
	})

	got := byRule(CheckCustomSpacing(cfg), ruleCustomSpacing)

	if n := len(findingsIn(got, "bad.go")); n != 5 {
		t.Fatalf("bad.go: want 5 findings (const, var, pair const, := local, keyed field), got %d: %+v", n, findingsIn(got, "bad.go"))
	}
	for _, f := range findingsIn(got, "bad.go") {
		if f.Severity != Blocking {
			t.Errorf("bad.go: severity = %v, want blocking", f.Severity)
		}
		if !strings.Contains(f.Message, "raw pixels") || !strings.Contains(f.Message, "conformance:ignore custom-spacing") {
			t.Errorf("finding message must say raw pixels and name the ignore directive, got %q", f.Message)
		}
	}
	joined := ""
	for _, f := range findingsIn(got, "bad.go") {
		joined += f.Message + "\n"
	}
	for _, want := range []string{"padTop = 8", "sideGap = 4", "gap = 4", "inset = 6", "margin = 8"} {
		if !strings.Contains(joined, want) {
			t.Errorf("messages %q miss %q", joined, want)
		}
	}
	for _, name := range []string{"good.go", "ignored.go", "gen.glimmer.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
	if n := len(findingsIn(got, "scratch.go")); n != 1 {
		t.Errorf("scratch.go (cards/refscreens reference screen): want 1 finding, got %d: %+v", n, findingsIn(got, "scratch.go"))
	}
}

// TestCheckCustomSpacing_autoGridLayout: all three NewAutoGridLayout arguments
// (minimum column, both gaps) are spacing, so bare literals each flag.
func TestCheckCustomSpacing_autoGridLayout(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"bad.go": "package w\n" +
			"import \"github.com/ricochet2200/glimmer/layout\"\n" +
			"var g = layout.NewAutoGridLayout(220, 16, 16)\n",
		"good.go": "package w\n" +
			"import (\n" +
			"\t\"github.com/ricochet2200/glimmer/layout\"\n" +
			"\t\"github.com/ricochet2200/glimmer/theme\"\n" +
			")\n" +
			"var g = layout.NewAutoGridLayout(theme.Active().Tokens.Space(55), theme.Active().Tokens.Space(4), theme.Active().Tokens.Space(4))\n",
	})
	got := CheckCustomSpacing(cfg)
	if n := len(findingsIn(got, "bad.go")); n != 3 {
		t.Errorf("bad.go: want 3 findings, got %d: %+v", n, findingsIn(got, "bad.go"))
	}
	if n := len(findingsIn(got, "good.go")); n != 0 {
		t.Errorf("good.go: want 0 findings, got %d: %+v", n, findingsIn(got, "good.go"))
	}
}
