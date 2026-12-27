package conformance

import (
	"strings"
	"testing"
)

func TestCheckGoBuiltCells_glimmerFileHelpersAreFlagged(t *testing.T) {
	t.Parallel()
	src := "package r\n\n" +
		"import (\n" +
		"\t\"github.com/ricochet2200/glimmer/core\"\n" +
		"\t\"github.com/ricochet2200/glimmer/inputs\"\n" +
		")\n\n" +
		"type P struct{}\n\n" +
		"func (p *P) Build() {\n" +
		"\t_ = inputs.Row{Cells: []core.Widget{inputs.NewChip(\"\", \"x\")}}\n" +
		"\tf := func(row *inputs.Row) { row.Cells = []core.Widget{inputs.NewChip(\"\", \"y\")} }\n" +
		"\t_ = f\n" +
		"}\n\n" +
		"func (p *P) bindData() {\n" +
		"\t_ = inputs.Row{Cells: []core.Widget{inputs.NewChip(\"\", \"z\")}}\n" +
		"}\n\n" +
		"func rowTemplate(row *inputs.Row) {\n" +
		"\trow.Cells = []core.Widget{inputs.NewChip(\"\", \"w\")}\n" +
		"}\n\n" +
		"func Build(tb *inputs.TextBox) {\n" +
		"\ttb.StartAdornment = inputs.NewLabel(\"\", \"a\")\n" +
		"}\n"

	cfg := fixtureRoot(t, Consumer, map[string]string{
		"cards/r/rows.glimmer.go": src,
	})

	got := byRule(CheckGoBuiltCells(cfg), ruleGoBuiltCells)

	if n := len(got); n != 2 {
		t.Fatalf("want 2 findings, got %d: %+v", n, got)
	}
	for _, f := range got {
		if f.Severity != Blocking {
			t.Errorf("severity = %v, want blocking", f.Severity)
		}
	}

	lines := strings.Split(src, "\n")
	var wantRowCells, wantStartAdornment int
	for i, l := range lines {
		if strings.Contains(l, "row.Cells = []core.Widget{inputs.NewChip(\"\", \"w\")}") {
			wantRowCells = i + 1
		}
		if strings.Contains(l, "tb.StartAdornment = inputs.NewLabel(\"\", \"a\")") {
			wantStartAdornment = i + 1
		}
	}
	gotLines := map[int]bool{}
	for _, f := range got {
		gotLines[f.Line] = true
	}
	if !gotLines[wantRowCells] {
		t.Errorf("missing finding on rowTemplate row.Cells line %d: %+v", wantRowCells, got)
	}
	if !gotLines[wantStartAdornment] {
		t.Errorf("missing finding on tb.StartAdornment line %d: %+v", wantStartAdornment, got)
	}
}
