package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goBuiltCellsFlagged is the flagged shape trio: a non-nil Cells element, a
// Cells assignment, and a widget-valued field fed a glimmer constructor.
const goBuiltCellsFlagged = "package p\n\n" +
	"import (\n" +
	"\t\"github.com/ricochet2200/glimmer/core\"\n" +
	"\t\"github.com/ricochet2200/glimmer/inputs\"\n" +
	")\n\n" +
	"func build(k string, w core.Widget, row inputs.Row, tb *inputs.TextBox) {\n" +
	"\t_ = inputs.Row{Key: k, Cells: []core.Widget{inputs.NewChip(\"\", \"x\")}}\n" +
	"\trow.Cells = []core.Widget{w}\n" +
	"\ttb.StartAdornment = inputs.NewLabel(\"\", \"a\")\n" +
	"}\n"

// TestCheckGoBuiltCells_flagsBoundWidgets pins the rule's contract: a
// non-nil Cells element, a Cells assignment, and a widget-valued field fed a
// glimmer constructor are flagged in a plain .go file whose directory holds
// a .glimmer.go; the nil forms, the ignore directive, a constructor kept in
// a local, and every out-of-scope path stay silent.
func TestCheckGoBuiltCells_flagsBoundWidgets(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		// The designer-owned file: marker of scope and itself out of scope,
		// even carrying a Cells element.
		"cards/p/p.glimmer.go": "package p\n\n" +
			"import (\n" +
			"\t\"github.com/ricochet2200/glimmer/core\"\n" +
			"\t\"github.com/ricochet2200/glimmer/inputs\"\n" +
			")\n\n" +
			"func (x *X) Build() {\n" +
			"\t_ = inputs.Row{Cells: []core.Widget{inputs.NewChip(\"\", \"x\")}}\n" +
			"}\n\n" +
			"type X struct{}\n",
		// The flagged trio.
		"cards/p/p.go": goBuiltCellsFlagged,
		// The nil forms build nothing and are never flagged.
		"cards/p/nil.go": "package p\n\n" +
			"import \"github.com/ricochet2200/glimmer/core\"\n\n" +
			"func buildNil(row Row, w core.Widget) {\n" +
			"\t_ = Row{Cells: nil}\n" +
			"\trow.Cells = nil\n" +
			"\t_ = w\n" +
			"}\n",
		// The ignore directive silences the finding on its own line and on
		// the line below a standalone comment.
		"cards/p/ignored.go": "package p\n\n" +
			"func buildIgnored(row Row) {\n" +
			"\t// conformance:ignore go-built-cells -- stamped template by design\n" +
			"\trow.Cells = stamped()\n" +
			"\t_ = Row{Cells: mk()} // conformance:ignore go-built-cells -- custom cell\n" +
			"}\n",
		// A constructor kept in a local never lands in a binding.
		"cards/p/local.go": "package p\n\n" +
			"import \"github.com/ricochet2200/glimmer/inputs\"\n\n" +
			"func buildLocal() {\n" +
			"\tlbl := inputs.NewLabel(\"\", \"a\")\n" +
			"\t_ = lbl\n" +
			"}\n",
		// The same flagged shapes in a directory with no .glimmer.go stage
		// programmatic UI by design and stay out of scope.
		"cards/q/q.go": goBuiltCellsFlagged,
		// Shot scaffolding stages whichever scene the finding needs.
		"cards/p/p_shot.go": goBuiltCellsFlagged,
		// Tests never ship.
		"cards/p/p_test.go": "package p\n\n" +
			"import \"testing\"\n\n" +
			"func TestX(t *testing.T) {\n" +
			"\trow.Cells = mk()\n" +
			"}\n",
	})

	got := byRule(CheckGoBuiltCells(cfg), ruleGoBuiltCells)

	if n := len(findingsIn(got, "p.go")); n != 3 {
		t.Errorf("p.go: want 3 findings, got %d: %+v", n, findingsIn(got, "p.go"))
	}
	for _, name := range []string{"p.glimmer.go", "nil.go", "ignored.go", "local.go", "q.go", "p_shot.go", "p_test.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
	// An unlisted file blocks: new code declares its cells up front. The
	// finding must point at the fix: CellTemplate or the ignore directive.
	for _, f := range findingsIn(got, "p.go") {
		if f.Severity != Blocking {
			t.Errorf("p.go (unlisted): severity = %v, want blocking", f.Severity)
		}
		if !strings.Contains(f.Message, "CellTemplate") {
			t.Errorf("finding message must name CellTemplate, got %q", f.Message)
		}
		if !strings.Contains(f.Message, "conformance:ignore go-built-cells") {
			t.Errorf("finding message must name the ignore directive, got %q", f.Message)
		}
	}
}

// goBuiltCellHooks is the hook shape trio: a CellFor assignment, a
// Designer.CellFromType assignment, and a SetCellFor call.
const goBuiltCellHooks = "package p\n\n" +
	"func hooks(tree any, f func()) {\n" +
	"\ttree.CellFor = f\n" +
	"\ttree.Designer.CellFromType = f\n" +
	"\ttree.SetCellFor(f)\n" +
	"}\n"

// TestCheckGoBuiltCells_flagsCellBuilderHooks pins the widened shapes:
// the three hook forms flag in a plain .go file whose directory holds a
// .glimmer.go, while nil forms, Build()/bindData, _shot.go, _test.go, a
// directory with no .glimmer.go, and the ignore directive stay silent.
func TestCheckGoBuiltCells_flagsCellBuilderHooks(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/p/p.glimmer.go": "package p\n\n" +
			"type X struct{}\n\n" +
			"func (x *X) Build() {\n" +
			"\tx.tree.CellFor = f\n" +
			"}\n\n" +
			"func (x *X) bindData() {\n" +
			"\tx.tree.Designer.CellFromType = f\n" +
			"\tx.tree.SetCellFor(f)\n" +
			"}\n",
		"cards/p/hooks.go": goBuiltCellHooks,
		"cards/p/nil.go": "package p\n\n" +
			"func hooksNil(tree any) {\n" +
			"\ttree.CellFor = nil\n" +
			"\ttree.Designer.CellFromType = nil\n" +
			"\ttree.SetCellFor(nil)\n" +
			"}\n",
		"cards/p/ignored.go": "package p\n\n" +
			"func hooksIgnored(tree any, f func()) {\n" +
			"\t// conformance:ignore go-built-cells -- stamped template by design\n" +
			"\ttree.CellFor = f\n" +
			"\ttree.Designer.CellFromType = f // conformance:ignore go-built-cells -- custom cell\n" +
			"\ttree.SetCellFor(f) // conformance:ignore go-built-cells -- custom cell\n" +
			"}\n",
		"cards/q/hooks.go":  goBuiltCellHooks,
		"cards/p/p_shot.go": goBuiltCellHooks,
		"cards/p/p_test.go": goBuiltCellHooks,
	})
	got := byRule(CheckGoBuiltCells(cfg), ruleGoBuiltCells)

	if n := len(findingsIn(got, "hooks.go")); n != 3 {
		t.Errorf("hooks.go: want 3 findings, got %d: %+v", n, findingsIn(got, "hooks.go"))
	}
	for _, name := range []string{"p.glimmer.go", "nil.go", "ignored.go", "p_shot.go", "p_test.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
	for _, f := range findingsIn(got, "hooks.go") {
		if !strings.Contains(f.Message, "CellTemplate") {
			t.Errorf("hook finding message must name CellTemplate, got %q", f.Message)
		}
		if f.Severity != Blocking {
			t.Errorf("hook finding in unlisted file: severity = %v, want blocking", f.Severity)
		}
	}
}

// TestCheckGoBuiltCells_scansRefscreens pins that cards/refscreens/ reference
// screens are scanned like any other tracked tree: a file there carrying the
// flagged trio yields 3 findings, as does the same file outside that tree.
func TestCheckGoBuiltCells_scansRefscreens(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/refscreens/tasklist/tasklist.glimmer.go": "package p\n",
		"cards/refscreens/tasklist/tasklist.go":         goBuiltCellsFlagged,
		"cards/p/p.glimmer.go":                          "package p\n",
		"cards/p/p.go":                                  goBuiltCellsFlagged,
	})

	got := byRule(CheckGoBuiltCells(cfg), ruleGoBuiltCells)

	if n := len(findingsIn(got, "tasklist.go")); n != 3 {
		t.Errorf("tasklist.go (refscreens): want 3 findings, got %d: %+v", n, findingsIn(got, "tasklist.go"))
	}
	if n := len(findingsIn(got, "p.go")); n != 3 {
		t.Errorf("p.go (control): want 3 findings, got %d: %+v", n, findingsIn(got, "p.go"))
	}
}

// TestCheckGoBuiltCells_hookSeverity pins the backlog severity for the
// hook shapes: a new-form finding within its file's entry is Advisory, one
// in a file with no entry, or past its entry, is Blocking with a prefix
// saying the backlog may not grow.
func TestCheckGoBuiltCells_hookSeverity(t *testing.T) {
	// Not parallel: it swaps the package-level backlog for its fixtures.
	old := goBuiltCellHookBacklog
	goBuiltCellHookBacklog = map[string]int{"cards/p/listed.go": 1}
	t.Cleanup(func() { goBuiltCellHookBacklog = old })

	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/p/p.glimmer.go": "package p\n",
		"cards/p/listed.go": "package p\n\n" +
			"func listed(tree any, f func()) {\n" +
			"\ttree.CellFor = f\n" +
			"\ttree.SetCellFor(f)\n" +
			"}\n",
		"cards/p/unlisted.go": "package p\n\n" +
			"func unlisted(tree any, f func()) {\n" +
			"\ttree.CellFor = f\n" +
			"}\n",
	})
	got := byRule(CheckGoBuiltCells(cfg), ruleGoBuiltCells)
	if n := len(got); n != 3 {
		t.Fatalf("want 3 hook findings, got %d: %+v", n, got)
	}
	sev := map[string][]Finding{}
	for _, f := range got {
		sev[filepath.Base(f.File)] = append(sev[filepath.Base(f.File)], f)
	}
	if len(sev["listed.go"]) != 2 || sev["listed.go"][0].Severity != Advisory {
		t.Errorf("listed.go: first finding must be Advisory, got %+v", sev["listed.go"])
	}
	if len(sev["listed.go"]) != 2 || sev["listed.go"][1].Severity != Blocking {
		t.Errorf("listed.go: second finding past its entry must be Blocking, got %+v", sev["listed.go"])
	}
	if !strings.Contains(sev["listed.go"][1].Message, "backlog may not grow") {
		t.Errorf("over-entry finding must say the backlog may not grow, got %q", sev["listed.go"][1].Message)
	}
	if len(sev["unlisted.go"]) != 1 || sev["unlisted.go"][0].Severity != Blocking {
		t.Errorf("unlisted.go: finding must be Blocking, got %+v", sev["unlisted.go"])
	}
}

// TestCheckGoBuiltCells_cellsShapesStayBlocking pins that every Cells-shape
// finding stays Blocking, even in a file with a hook backlog entry.
func TestCheckGoBuiltCells_cellsShapesStayBlocking(t *testing.T) {
	// Not parallel: it swaps the package-level backlog for its fixtures.
	old := goBuiltCellHookBacklog
	goBuiltCellHookBacklog = map[string]int{"cards/p/p.go": 5}
	t.Cleanup(func() { goBuiltCellHookBacklog = old })

	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/p/p.glimmer.go": "package p\n",
		"cards/p/p.go":         goBuiltCellsFlagged,
	})
	got := CheckGoBuiltCells(cfg)
	if n := len(got); n != 3 {
		t.Fatalf("want 3 findings, got %d: %+v", n, got)
	}
	for _, f := range got {
		if f.Severity != Blocking {
			t.Errorf("%s:%d: Cells-shape severity = %v, want blocking", filepath.Base(f.File), f.Line, f.Severity)
		}
	}
}

// goBuiltCellHookCounts counts, per repo-relative file, the hook findings
// (Advisory or Blocking) in findings, so TestGoBuiltCellHookBacklogExact
// can compare them against goBuiltCellHookBacklog. A finding counts as a
// hook finding when its message names a CellTemplate fix for a callback;
// Cells-shape findings stay Blocking and are not backlogged, so they are
// excluded by their distinct message prefix.
func goBuiltCellHookCounts(findings []Finding) map[string]int {
	counts := map[string]int{}
	for _, f := range findings {
		if f.Rule != ruleGoBuiltCells || !strings.Contains(f.Message, "cell-builder callback") {
			continue
		}
		counts[filepath.ToSlash(f.File)]++
	}
	return counts
}

// checkGoBuiltCellHookBacklogExact reports every mismatch between counts
// and backlog: a finding in an unlisted file, a count above its entry, a
// stale entry (no finding any more), and an entry higher than the actual
// count.
func checkGoBuiltCellHookBacklogExact(counts, backlog map[string]int) []string {
	var problems []string
	for file, n := range counts {
		want, ok := backlog[file]
		if !ok {
			problems = append(problems, file+": "+itoa(n)+" hook finding(s) but not in goBuiltCellHookBacklog — declare the cell as a CellTemplate instead of adding an entry")
			continue
		}
		if n > want {
			problems = append(problems, file+": hook findings rose "+itoa(want)+" -> "+itoa(n)+" — the backlog entry may only fall")
		} else if n < want {
			problems = append(problems, file+": backlog entry "+itoa(want)+" is too high — only "+itoa(n)+" finding(s) remain; lower or remove it")
		}
	}
	for file, want := range backlog {
		if _, ok := counts[file]; !ok {
			problems = append(problems, file+": backlog entry "+itoa(want)+" is stale — no hook findings remain; remove it")
		}
	}
	return problems
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

// TestGoBuiltCellHookBacklogExact enforces the exact per-file baseline for
// the cell-builder findings surfaced by the widening: a finding in an
// unlisted file fails, a file whose count is above its entry fails, a file
// whose count is below its entry (a stale or too-high entry) fails, and an
// entry whose file has no hook finding any more fails.
func TestGoBuiltCellHookBacklogExact(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	garnishRoot := filepath.Dir(cwd)
	glimmerSrc := os.Getenv("GLIMMER_SRC")
	if glimmerSrc == "" {
		glimmerSrc = filepath.Join(garnishRoot, "..", "glimmer")
	}
	counts := map[string]int{}
	for _, f := range CheckGoBuiltCells(DefaultConfig(glimmerSrc, garnishRoot)) {
		if f.Rule != ruleGoBuiltCells || !strings.Contains(f.Message, "cell-builder callback") {
			continue
		}
		rel, err := filepath.Rel(garnishRoot, f.File)
		if err != nil {
			t.Fatal(err)
		}
		counts[filepath.ToSlash(rel)]++
	}
	for _, problem := range checkGoBuiltCellHookBacklogExact(counts, goBuiltCellHookBacklog) {
		t.Error(problem)
	}
}

// TestCheckGoBuiltCellHookBacklogExactCases shows the exactness check fails
// for an unlisted finding, a count above its entry, a stale entry, and an
// entry higher than the actual count — and passes on an exact match.
func TestCheckGoBuiltCellHookBacklogExactCases(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		counts  map[string]int
		backlog map[string]int
		want    int
	}{
		{"exact", map[string]int{"a.go": 2}, map[string]int{"a.go": 2}, 0},
		{"unlisted", map[string]int{"a.go": 1}, map[string]int{}, 1},
		{"above entry", map[string]int{"a.go": 3}, map[string]int{"a.go": 2}, 1},
		{"entry too high", map[string]int{"a.go": 1}, map[string]int{"a.go": 2}, 1},
		{"stale", map[string]int{}, map[string]int{"a.go": 2}, 1},
	}
	for _, c := range cases {
		if got := len(checkGoBuiltCellHookBacklogExact(c.counts, c.backlog)); got != c.want {
			t.Errorf("%s: problems = %d, want %d", c.name, got, c.want)
		}
	}
}

// TestCheckGoBuiltCells_everyFindingBlocks pins that every go-built-cells
// finding is Blocking: cells are declared up front, and there is no backlog
// that could demit a file to advisory.
func TestCheckGoBuiltCells_everyFindingBlocks(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/p/p.glimmer.go": "package p\n",
		"cards/p/old.go": "package p\n\n" +
			"func buildOld(row Row) {\n" +
			"\trow.Cells = stamped()\n" +
			"}\n",
		"cards/p/new.go": "package p\n\n" +
			"func buildNew(row Row) {\n" +
			"\trow.Cells = stamped()\n" +
			"}\n",
		"cards/p/grew.go": "package p\n\n" +
			"func buildGrew(row Row) {\n" +
			"\trow.Cells = stamped()\n" +
			"\trow.Cells = stamped()\n" +
			"}\n",
	})

	got := CheckGoBuiltCells(cfg)

	if n := len(got); n != 4 {
		t.Fatalf("want 4 findings, got %d: %+v", n, got)
	}
	for _, f := range got {
		if f.Severity != Blocking {
			t.Errorf("%s:%d: severity = %v, want blocking", filepath.Base(f.File), f.Line, f.Severity)
		}
	}
}
