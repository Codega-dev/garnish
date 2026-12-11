package pages

import (
	"fmt"

	"example.com/garnish/app/adjudication"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// The Labels tab pairs the adjudication queue with the coverage tables:
// which dataset is under training, what it is, how many labels sit in
// each stratum, and the row-by-row queue that judges them.

// datasetDescriptions is the client-side fallback for dataset blurbs.
// Descriptions belong server-side (a review.datasets handler alongside
// review.sets); until that lands every set reads the fallback below, so
// an undescribed dataset is visibly undescribed rather than blank.
var datasetDescriptions = map[string]string{}

// datasetDescription returns the blurb for one dataset, or the fallback
// that names the missing owner.
func datasetDescription(set string) string {
	if d, ok := datasetDescriptions[set]; ok && d != "" {
		return d
	}
	return fmt.Sprintf("No description served for %q yet — dataset blurbs belong in review.datasets.", set)
}

// assembleLabelsPage is gone: the Labels page layout lives in
// models.glimmer.go (edit it there) and wireTabs slots the coverage
// pane into it. This file keeps the dataset blurb, the per-strata misfit
// grid's chrome, and both render paths.

// renderDatasetDesc repaints the dataset blurb for the current set.
// No-op before wireTabs assembles the Labels page.
func (r *Models) renderDatasetDesc() {
	lbl, ok := core.FindByID(r, "models-dataset-desc").(*inputs.Label)
	if !ok {
		return
	}
	lbl.SetText(datasetDescription(r.set))
}

// styleLabelsStrataGrid applies the Strata chrome and the band
// conditional-format to the glimmer-declared Labels grid. Layout (order,
// size) is the designer's in models.glimmer.go; this is paint.
func (r *Models) styleLabelsStrataGrid() {
	grid, ok := core.FindByID(r, "models-labels-strata").(*inputs.Tree)
	if !ok {
		return
	}
	if err := catalog.ApplyVariant(grid, "Tree", "Strata"); err != nil {
		grid.SetVariant(inputs.TreeTable)
		grid.StickyHeader = true
		grid.FlatHeader = true
		grid.SuppressHeaderRule = true
		grid.Frameless = true
		grid.RowSeparator = inputs.RowNone
		grid.CellBorder = inputs.CellBorderDashed
	}
	grid.CellStyleFor = r.strataCellStyle
}

// renderLabelsStrata paints the Labels per-strata grid from the last
// fetch. No-op before wireTabs assembles the Labels page.
func (r *Models) renderLabelsStrata(rep adjudication.Strata, floor, ceiling int) {
	grid, ok := core.FindByID(r, "models-labels-strata").(*inputs.Tree)
	if !ok {
		return
	}
	cols, root := r.strataFrame(rep, floor, ceiling, misfitCellText)
	grid.SetColumns(cols)
	grid.SetRoot(root)
}

// misfitCellText renders one Labels cell: the band count plus the share
// of rows the oracle disagrees with — the misfit queue, per stratum. A
// clean cell reads as the bare count; an empty one as the empty glyph.
func misfitCellText(rowVal, colVal string, c adjudication.StrataCell, band string) string {
	s := strataCellText(c.N, band)
	if c.N == 0 {
		return s
	}
	mis := c.N - c.Agree
	if mis < 0 {
		mis = 0
	}
	if mis > 0 {
		s += fmt.Sprintf(" · %d%% misfit", 100*mis/c.N)
	}
	return s
}
