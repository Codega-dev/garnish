package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/adjudication"
	"example.com/garnish/app/claimfeed"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// Exactly one view shows: Labels (coverage tables plus dataset blurb),
// Runs (architecture catalog plus training staging), Holdout (the strata
// grid), or Review (the adjudication queue). A switch that left two panes
// up would judge rows against the wrong figures. The views live in a
// TabView — setView selects the tab, and the stack shows its page.
func TestSetViewShowsOnePane(t *testing.T) {
	r := NewModels()
	r.wireTabs()
	tv, ok := core.FindByID(r, "review-tabs").(*inputs.TabView)
	if !ok || tv == nil {
		t.Fatal("review-tabs is not a TabView")
	}
	panes := []struct {
		view, pane string
	}{
		{"labels", "models-labels"},
		{"runs", "models-runs"},
		{"holdout", "models-holdout"},
		{"review", "Container1"},
	}
	if tv.RailLen() != len(panes) {
		t.Errorf("tab count = %d, want %d", tv.RailLen(), len(panes))
	}
	for i, p := range panes {
		r.setView(p.view)
		if got := tv.Active(); got != i {
			t.Errorf("view %q: active tab = %d, want %d", p.view, got, i)
		}
		active := tv.Stack().ActivePage()
		want := core.FindByID(r, p.pane)
		if active != want {
			t.Errorf("view %q: active page mismatch", p.view)
		}
	}
	// Labels nests the coverage tables, dataset blurb, and per-strata
	// misfit grid under one page; Runs nests the catalog and the staging
	// row. The GPU queue is its own rail page now, so the Review page
	// builds no pane for it. The adjudication queue lives in the Review
	// tab, not Labels.
	for _, id := range []string{"review-coverage", "models-dataset-desc", "models-labels-strata"} {
		if core.FindByID(core.FindByID(r, "models-labels"), id) == nil {
			t.Errorf("labels page is missing %q", id)
		}
	}
	if core.FindByID(core.FindByID(r, "Container1"), "review-split") == nil {
		t.Errorf("review page is missing %q", "review-split")
	}
	for _, id := range []string{"models-arch-tree", "models-dataset-picker", "models-composition"} {
		if core.FindByID(core.FindByID(r, "models-runs"), id) == nil {
			t.Errorf("runs page is missing %q", id)
		}
	}
	// Holdout is a slot: the tab page holds the strata pane.
	if core.FindByID(core.FindByID(r, "models-holdout"), "review-strata") == nil {
		t.Error("holdout page is missing the strata pane")
	}
}

// Shares divide by the set total and zero reads as dashes, never NaN.
func TestCoverageRowTexts(t *testing.T) {
	got := coverageRowTexts(adjudication.Bucket{Name: "x", N: 40, Real: 30, FP: 10, Agree: 20}, 200)
	want := []string{"40", "20.0%", "30", "10", "50%"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	got = coverageRowTexts(adjudication.Bucket{}, 0)
	for i, cell := range got {
		if i == 0 || i == 2 || i == 3 {
			if cell != "0" {
				t.Errorf("zero row[%d] = %q, want 0", i, cell)
			}
			continue
		}
		if cell != "—" {
			t.Errorf("zero row[%d] = %q, want dash", i, cell)
		}
	}
}

// The band interaction is one question per cell: which side of the
// thresholds it falls on.
func TestStrataStatus(t *testing.T) {
	for n, want := range map[int]string{0: "empty", 1: "under", 29: "under", 30: "in", 300: "in", 301: "over"} {
		if got := strataStatus(n, 30, 300); got != want {
			t.Errorf("strataStatus(%d) = %q, want %q", n, got, want)
		}
	}
}

func strataFixture() adjudication.Strata {
	return adjudication.Strata{
		Ops: []string{"b", "a"}, Lenses: []string{"y", "x"},
		Cells: map[string]map[string]adjudication.StrataCell{
			"a": {"x": {N: 5}, "y": {N: 0}},
			"b": {"x": {N: 400}, "y": {N: 30}},
		},
		// One cell per band across the four cells (floor 30, ceiling 300).
		Empty: 1, Under: 1, InBand: 1, Over: 1,
	}
}

// Axes transpose client-side: the cells map stays op × lens, only the
// display swaps — no refetch, and no cell lost in the turn.
func TestRenderStrataTransposes(t *testing.T) {
	r := NewModels()
	r.buildStrataPane()
	rep := strataFixture()
	r.renderStrata(rep, 30, 300)
	grid, ok := core.FindByID(r, "review-strata-grid").(*inputs.Tree)
	if !ok {
		t.Fatal("strata grid missing")
	}
	labels := func() []string {
		var out []string
		for _, ch := range grid.Root().Children {
			out = append(out, ch.Label)
		}
		return out
	}
	if got := labels(); len(got) != 2 || got[0] != "b" || got[1] != "a" {
		t.Errorf("rows = %v, want ops [b a]", got)
	}
	// Cell a×x reads ▼ 5 through the op-major lookup.
	if texts := grid.Root().Children[1].Texts; texts[2] != "▼ 5" {
		t.Errorf("a×x = %v", texts)
	}
	r.strataRowsAxis, r.strataColsAxis = "lens", "operator"
	r.renderStrata(rep, 30, 300)
	if got := labels(); len(got) != 2 || got[0] != "y" || got[1] != "x" {
		t.Errorf("transposed rows = %v, want lenses [y x]", got)
	}
	// x-row, b-column still finds Cells[b][x] = ▲ 400.
	if texts := grid.Root().Children[1].Texts; texts[1] != "▲ 400" {
		t.Errorf("transposed x-row = %v", texts)
	}
}

// Cell content is defined once, in Texts: the glyph+count strings the
// grid's default label cells render as-is (no custom CellFor). Default ink
// throughout — the band rides the glyph and the fill behind it.
func TestStrataCellText(t *testing.T) {
	for _, tc := range []struct {
		n    int
		band string
		want string
	}{
		{0, "empty", "○ —"},
		{4, "under", "▼ 4"},
		{400, "over", "▲ 400"},
		{75, "in", "75"},
	} {
		if got := strataCellText(tc.n, tc.band); got != tc.want {
			t.Errorf("strataCellText(%d, %q) = %q, want %q", tc.n, tc.band, got, tc.want)
		}
	}
	// Column 0 carries no text: the row Label is the cell (the default
	// cell falls back to Label when Texts has no entry for the column).
	r := NewModels()
	r.buildStrataPane()
	r.renderStrata(strataFixture(), 30, 300)
	grid, ok := core.FindByID(r, "review-strata-grid").(*inputs.Tree)
	if !ok {
		t.Fatal("strata grid missing")
	}
	first := grid.Root().Children[0]
	if first.Label != "b" || len(first.Texts) == 0 || first.Texts[0] != "" {
		t.Errorf("column 0 = label %q texts %v, want label-driven cell", first.Label, first.Texts)
	}
}

// The legend is a one-row Strata table keying each band as a live chip —
// the same chrome as the grid, so the key cannot drift from the encoding.
func TestRenderStrataLegendKeysBands(t *testing.T) {
	r := NewModels()
	r.buildStrataPane()
	r.renderStrata(strataFixture(), 30, 300)
	legend, ok := core.FindByID(r, "review-strata-legend").(*inputs.Tree)
	if !ok {
		t.Fatal("strata legend missing")
	}
	if legend.Variant() != inputs.TreeTable {
		t.Errorf("legend Variant() = %v, want the flat Strata shape", legend.Variant())
	}
	if legend.CellBorder != inputs.CellBorderDashed {
		t.Errorf("legend CellBorder = %v, want dashed chips like the grid", legend.CellBorder)
	}
	rows := legend.Root().Children
	if len(rows) != 1 {
		t.Fatalf("legend rows = %d, want 1", len(rows))
	}
	// Column 0 reads the node Label; the rest read Texts by column index.
	if rows[0].Label != "○ 1 empty" {
		t.Errorf("legend label = %q, want the empty-state chip", rows[0].Label)
	}
	want := []string{"", "▼ 1 under floor", "1 in band", "▲ 1 over ceiling"}
	if got := rows[0].Texts; len(got) != len(want) {
		t.Errorf("legend cells = %v, want %v", got, want)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("legend cell %d = %q, want %q", i, got[i], want[i])
			}
		}
	}
}
func TestStrataCellStyle(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	r := NewModels()
	r.lastStrataColLens = []string{"x"}
	r.lastStrataBands = map[string]string{"a\x00x": "under", "b\x00x": "in", "c\x00x": "over", "d\x00x": "empty"}
	filled := func(n *inputs.TreeNode, col int) bool {
		return r.strataCellStyle(n, col).Fill.A != 0
	}
	// Data assertions need a real totals slot: Texts reads [gutter, cell,
	// total], so a two-entry row would mistake the data column for totals.
	if !filled(&inputs.TreeNode{Label: "a", Texts: []string{"", "▼ 5", "5"}}, 1) {
		t.Error("under-band cell should fill")
	}
	if !filled(&inputs.TreeNode{Label: "c", Texts: []string{"", "▲ 400", "400"}}, 1) {
		t.Error("over-band cell should fill")
	}
	if filled(&inputs.TreeNode{Label: "b", Texts: []string{"", "30", "30"}}, 1) {
		t.Error("in-band cell should stay clear")
	}
	if filled(&inputs.TreeNode{Label: "d", Texts: []string{"", "○ —", "0"}}, 1) {
		t.Error("empty cell should stay clear")
	}
	if st := r.strataCellStyle(&inputs.TreeNode{Label: "a"}, 0); !st.NoBorder {
		t.Error("column 0 should opt out of the chip ring")
	}
	if !filled(&inputs.TreeNode{Label: "a", Texts: []string{"", "▼ 5", "5"}}, 2) {
		t.Error("nonzero totals cell should fill like a populated cell")
	}
	if filled(&inputs.TreeNode{Label: "a", Texts: []string{"", "○ —", "0"}}, 2) {
		t.Error("zero totals cell should stay clear")
	}
}

// An undescribed dataset reads as visibly undescribed, never blank —
// the blurb names its missing owner (review.datasets) so the gap is
// actionable from the Labels tab itself.
func TestDatasetDescriptionFallback(t *testing.T) {
	if got := datasetDescription("default"); got == "" {
		t.Error("datasetDescription(default) is blank")
	} else if !strings.Contains(got, `"default"`) {
		t.Errorf("datasetDescription(default) = %q, want it to name the set", got)
	}
	datasetDescriptions["x-test"] = "Test blurb."
	t.Cleanup(func() { delete(datasetDescriptions, "x-test") })
	if got := datasetDescription("x-test"); got != "Test blurb." {
		t.Errorf("datasetDescription(x-test) = %q, want the served blurb", got)
	}
}

// The Runs catalog groups claim sets by model in first-seen order: one
// row per architecture with its datasets beside it. Queued depth sums
// across the model's sets.
func TestGroupArchEntries(t *testing.T) {
	sets := []claimfeed.SetInfo{
		{Name: "a", Model: "m1", Queued: 3},
		{Name: "b", Model: "m2", Queued: 1},
		{Name: "c", Model: "m1", Queued: 2},
	}
	got := groupArchEntries(sets)
	if len(got) != 2 || got[0].Model != "m1" || got[1].Model != "m2" {
		t.Fatalf("groupArchEntries models = %+v, want [m1 m2]", got)
	}
	if len(got[0].Datasets) != 2 || got[0].Datasets[0] != "a" || got[0].Datasets[1] != "c" {
		t.Errorf("m1 datasets = %v, want [a c]", got[0].Datasets)
	}
	if got[0].Queued != 5 {
		t.Errorf("m1 queued = %d, want 5", got[0].Queued)
	}
	if got := groupArchEntries(nil); len(got) != 0 {
		t.Errorf("groupArchEntries(nil) = %+v, want empty", got)
	}
}

// A Labels cell reads the count with the misfit share: rows the oracle
// disagrees with, per stratum. Clean cells stay bare counts; empty cells
// keep the empty glyph.
func TestMisfitCellText(t *testing.T) {
	if got := misfitCellText("a", "x", adjudication.StrataCell{}, "empty"); got != "○ —" {
		t.Errorf("empty = %q, want the empty glyph", got)
	}
	if got := misfitCellText("a", "x", adjudication.StrataCell{N: 75, Agree: 75}, "in"); got != "75" {
		t.Errorf("clean = %q, want the bare count", got)
	}
	if got := misfitCellText("a", "x", adjudication.StrataCell{N: 5, Agree: 4}, "under"); got != "▼ 5 · 20% misfit" {
		t.Errorf("misfit = %q, want count with the share", got)
	}
}

// The Labels grid renders from the same fetch as the Holdout grid:
// counts with misfits where Holdout reads counts with accuracy.
func TestRenderLabelsStrata(t *testing.T) {
	r := NewModels()
	r.wireTabs()
	r.lastStrata = adjudication.Strata{
		Ops: []string{"a"}, Lenses: []string{"x", "y"},
		Cells: map[string]map[string]adjudication.StrataCell{
			"a": {"x": {N: 100, Agree: 90}, "y": {N: 0}},
		},
	}
	r.renderLastStrata()
	grid, ok := core.FindByID(r, "models-labels-strata").(*inputs.Tree)
	if !ok {
		t.Fatal("labels strata grid missing")
	}
	texts := grid.Root().Children[0].Texts
	if texts[1] != "100 · 10% misfit" {
		t.Errorf("a×x = %q, want the count with misfits", texts[1])
	}
	if texts[2] != "○ —" {
		t.Errorf("a×y = %q, want the empty glyph", texts[2])
	}
}

// A Holdout cell reads the count with the measured accuracy; unmeasured
// cells read as counts alone, never 0%.
func TestHoldoutCellText(t *testing.T) {
	c := adjudication.StrataCell{N: 75, Agree: 70}
	if got := holdoutCellText("a", "x", c, "in"); got != "75" {
		t.Errorf("unmeasured = %q, want the bare count", got)
	}
	c.Acc = 0.913
	if got := holdoutCellText("a", "x", c, "in"); got != "75 · 91%" {
		t.Errorf("measured = %q, want count with accuracy", got)
	}
}

// The Holdout summary names the scored cell the model gets most wrong;
// nothing scored means no ranking.
func TestWeakestStrata(t *testing.T) {
	rep := adjudication.Strata{Cells: map[string]map[string]adjudication.StrataCell{
		"a": {"x": {N: 100, Acc: 0.9}, "y": {N: 10, Acc: 0.4}},
	}}
	if got := weakestStrata(rep); got != "a × y (10 labels, 40%)" {
		t.Errorf("weakest = %q", got)
	}
	if got := weakestStrata(adjudication.Strata{Cells: map[string]map[string]adjudication.StrataCell{
		"a": {"x": {N: 100}},
	}}); got != "" {
		t.Errorf("unscored weakest = %q, want empty", got)
	}
}

// Staging needs an architecture and a dataset, and never double-stages:
// every refusal reports instead of staging silence.
func TestStageDatasetForArch(t *testing.T) {
	r := NewModels()
	r.stageDatasetForArch("sft-bulk")
	if len(r.trainStage) != 0 {
		t.Fatalf("staged without an architecture: %+v", r.trainStage)
	}
	if r.status == "" {
		t.Error("staging without an architecture reported nothing")
	}
	r.stagedArch = "m1"
	r.stageDatasetForArch("")
	if len(r.trainStage["m1"]) != 0 {
		t.Fatalf("staged an empty dataset: %+v", r.trainStage)
	}
	r.stageDatasetForArch("sft-bulk")
	r.stageDatasetForArch("sft-bulk")
	if got := r.trainStage["m1"]; len(got) != 1 || got[0] != "sft-bulk" {
		t.Fatalf("stage = %+v, want one sft-bulk", r.trainStage)
	}
	r.stagedArch = "m2"
	r.stageDatasetForArch("claims-a")
	if got := describeComposition(r.trainStage); got != "m1 ← sft-bulk · m2 ← claims-a" {
		t.Errorf("composition = %q", got)
	}
	r.trainStage = map[string][]string{}
	r.queueTraining()
	if r.status == "" {
		t.Error("queueing with nothing staged reported nothing")
	}
	r.trainStage["m1"] = []string{"sft-bulk"}
	r.queueTraining()
	if !strings.Contains(r.status, "not served yet") || !strings.Contains(r.status, "m1 ← sft-bulk") {
		t.Errorf("queue status = %q, want the stub with the composition", r.status)
	}
}

// The Runs picker merges both dataset namespaces in first-seen order
// without duplicates.
func TestDatasetOptions(t *testing.T) {
	r := NewModels()
	r.reviewSets = []string{"sft-bulk", "default"}
	r.claimSets = []claimfeed.SetInfo{{Name: "sft-bulk"}, {Name: "claims-a"}, {Set: "bare"}}
	want := []string{"sft-bulk", "default", "claims-a", "bare"}
	got := r.datasetOptions()
	if len(got) != len(want) {
		t.Fatalf("options = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("options = %v, want %v", got, want)
		}
	}
}

func TestCoveragePaneIsDeclared(t *testing.T) {
	r := NewModels()
	slot := core.FindByID(r, "models-coverage-slot")
	if slot == nil {
		t.Fatal("models-coverage-slot missing")
	}
	if core.FindByID(slot, "review-coverage") == nil {
		t.Fatal("review-coverage is not inside models-coverage-slot")
	}
	op, ok := core.FindByID(r, "review-coverage-op").(*inputs.Tree)
	if !ok {
		t.Fatal("review-coverage-op missing")
	}
	widget, ok := core.FindByID(r, "review-coverage-widget").(*inputs.Tree)
	if !ok {
		t.Fatal("review-coverage-widget missing")
	}
	if op.IsVisible() {
		t.Error("review-coverage-op starts visible before its rows are loaded")
	}
	if widget.IsVisible() {
		t.Error("review-coverage-widget starts visible before its rows are loaded")
	}

	r.renderCoverageTable("review-coverage-op", []adjudication.Bucket{
		{Name: "a", N: 3}, {Name: "b", N: 1}, {Name: "c", N: 0},
	}, 4)
	if !op.IsVisible() {
		t.Error("review-coverage-op stays hidden after its rows are loaded")
	}
	var labels []string
	for _, ch := range op.Root().Children {
		labels = append(labels, ch.Label)
	}
	if len(labels) != 3 || labels[0] != "a" || labels[1] != "b" || labels[2] != "c" {
		t.Errorf("rows = %v, want [a b c]", labels)
	}

	r.renderCoverageTable("review-coverage-op", []adjudication.Bucket{{Name: "a", N: 3}}, 3)
	if got := len(op.Root().Children); got != 1 {
		t.Errorf("one bucket rows = %d, want 1", got)
	}
	r.renderCoverageTable("review-coverage-op", nil, 0)
	if got := len(op.Root().Children); got != 0 {
		t.Errorf("no bucket rows = %d, want 0", got)
	}
	if !op.IsVisible() {
		t.Error("review-coverage-op hides its honest empty state")
	}
}

func TestStrataPaneIsDeclared(t *testing.T) {
	r := NewModels()
	holdout := core.FindByID(r, "models-holdout")
	if holdout == nil {
		t.Fatal("models-holdout missing")
	}
	if core.FindByID(holdout, "review-strata") == nil {
		t.Fatal("review-strata is not inside models-holdout")
	}
	legend, ok := core.FindByID(r, "review-strata-legend").(*inputs.Tree)
	if !ok {
		t.Fatal("review-strata-legend missing")
	}
	grid, ok := core.FindByID(r, "review-strata-grid").(*inputs.Tree)
	if !ok {
		t.Fatal("review-strata-grid missing")
	}
	if legend.IsVisible() {
		t.Error("review-strata-legend starts visible before its figures are loaded")
	}
	if grid.IsVisible() {
		t.Error("review-strata-grid starts visible before its figures are loaded")
	}
	floor, ok := core.FindByID(r, "review-strata-floor").(*inputs.NumberInput)
	if !ok {
		t.Fatal("review-strata-floor missing")
	}
	if got := floor.Value(); got != 30 {
		t.Errorf("floor = %v, want 30", got)
	}
	ceiling, ok := core.FindByID(r, "review-strata-ceiling").(*inputs.NumberInput)
	if !ok {
		t.Fatal("review-strata-ceiling missing")
	}
	if got := ceiling.Value(); got != 300 {
		t.Errorf("ceiling = %v, want 300", got)
	}

	r.buildStrataPane()
	r.buildStrataPane()
	rep := strataFixture()
	r.renderStrata(rep, 30, 300)
	if !legend.IsVisible() {
		t.Error("review-strata-legend stays hidden after its figures are loaded")
	}
	if !grid.IsVisible() {
		t.Error("review-strata-grid stays hidden after its figures are loaded")
	}
	var labels []string
	for _, ch := range grid.Root().Children {
		labels = append(labels, ch.Label)
	}
	if len(labels) != 2 || labels[0] != "b" || labels[1] != "a" {
		t.Errorf("rows = %v, want [b a]", labels)
	}

	oneOp := strataFixture()
	oneOp.Ops = oneOp.Ops[:1]
	r.renderStrata(oneOp, 30, 300)
	if got := len(grid.Root().Children); got != 1 {
		t.Errorf("one op rows = %d, want 1", got)
	}
	noOps := strataFixture()
	noOps.Ops = nil
	r.renderStrata(noOps, 30, 300)
	if got := len(grid.Root().Children); got != 0 {
		t.Errorf("no op rows = %d, want 0", got)
	}
}

func TestWireTabsKeepsPanesInTheirSlots(t *testing.T) {
	r := NewModels()
	r.wireTabs()
	r.wireTabs()
	coverageSlot := core.FindByID(r, "models-coverage-slot")
	if coverageSlot == nil || core.FindByID(coverageSlot, "review-coverage") == nil {
		t.Error("review-coverage is not under models-coverage-slot")
	}
	holdout := core.FindByID(r, "models-holdout")
	if holdout == nil || core.FindByID(holdout, "review-strata") == nil {
		t.Error("review-strata is not under models-holdout")
	}
	for _, ch := range r.Children() {
		if ch.ID() == "review-coverage" {
			t.Error("review-coverage is a direct child of r")
		}
		if ch.ID() == "review-strata" {
			t.Error("review-strata is a direct child of r")
		}
	}
}
