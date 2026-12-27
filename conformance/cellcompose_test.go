package conformance

import "testing"

// TestCheckComposedCell_flagsPaintedCell pins the rule's contract: an
// unexported Draw+Measure type beside a SetCellFor is a hand-painted cell;
// composed cells, exported painters, and Draw without Measure are silent.
func TestCheckComposedCell_flagsPaintedCell(t *testing.T) {
	t.Parallel()
	cfg := fixtureRoot(t, Framework, map[string]string{
		"cell.go": "package widgets\n" +
			"type fileRow struct{}\n" +
			"func (r *fileRow) Measure() {}\n" +
			"func (r *fileRow) Draw() {}\n" +
			"func mount(t T) { t.SetCellFor(func(n N) W { return newFileRow() }) }\n",
		"composed.go": "package widgets\n" +
			"func mount(t T) { t.SetCellFor(func(n N) W { return newLabel() }) }\n",
		"exported.go": "package widgets\n" +
			"type Row struct{}\n" +
			"func (r *Row) Measure() {}\n" +
			"func (r *Row) Draw() {}\n" +
			"func mount(t T) { t.SetCellFor(func(n N) W { return nil }) }\n",
		"drawonly.go": "package widgets\n" +
			"type badge struct{}\n" +
			"func (r *badge) Draw() {}\n" +
			"func mount(t T) { t.SetCellFor(func(n N) W { return nil }) }\n",
	})

	got := CheckComposedCell(cfg)
	if n := len(findingsIn(got, "cell.go")); n != 1 {
		t.Errorf("painted cell: want 1 finding, got %d: %+v", n, findingsIn(got, "cell.go"))
	}
	if got := findingsIn(got, "cell.go"); len(got) == 1 && got[0].Severity != Blocking {
		t.Errorf("composed-cell must be Blocking, got %v", got[0].Severity)
	}
	for _, name := range []string{"composed.go", "exported.go", "drawonly.go"} {
		if n := len(findingsIn(got, name)); n != 0 {
			t.Errorf("%s: want 0 findings, got %d: %+v", name, n, findingsIn(got, name))
		}
	}
}
