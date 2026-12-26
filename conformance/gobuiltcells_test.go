package conformance

import (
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
