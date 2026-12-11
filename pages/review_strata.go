package pages

import (
	"context"
	"fmt"
	"time"

	"example.com/garnish/app/adjudication"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// The Strata pane is the operator × lens grid with floor/ceiling banding:
// which cells are empty, under, in band, or over, plus the micro
// (row-weighted) and macro (stratum-weighted) agreement and the gap
// between them. Floor and ceiling are controls, not constants — every
// judgment here is "which side of a threshold is this cell on", and the
// rows/cols selectors transpose the axes without a refetch.

// buildStrataPane installs the scrollable pane: legend, controls, grid,
// balance figures. Hidden until its tab shows. Idempotent.
func (r *Models) buildStrataPane() {
	if core.FindByID(r, "review-strata") != nil {
		return
	}
	sp := theme.Active().Tokens.Space(2)
	pane := inputs.NewContainer("review-strata")
	pane.SetLayout(layout.NewVerticalLayout(sp))
	pane.OverflowY = inputs.OverflowAuto
	pane.SetStretch(1, 1)
	pane.SetVisible(false)
	// Near-white ground: the grid is frameless, so the page shows straight
	// through it — this keeps the matrix on white instead of the app
	// ground. SurfaceHighest is the ramp's near-white top (not a hardcoded
	// #FFF), so dark themes still resolve sanely.
	pane.Fill = theme.TokenColor(theme.ColorSurfaceHighest)

	// The legend is a one-row Strata table, not a text label: it renders
	// each band state as a live chip through the same variant + chrome as
	// the grid below, so the key can never drift from the encoding. No
	// header, no selection, no label gutter — one chip per band.
	legend := inputs.NewTree("review-strata-legend")
	if err := catalog.ApplyVariant(legend, "Tree", "Strata"); err != nil {
		legend.SetVariant(inputs.TreeTable)
		legend.FlatHeader = true
		legend.SuppressHeaderRule = true
		legend.Frameless = true
		legend.RowSeparator = inputs.RowNone
		legend.CellBorder = inputs.CellBorderDashed
	}
	legend.SuppressHeader = true
	legend.Selection = inputs.SelectionNone
	legend.SetStretch(1, 0)
	legend.CellStyleFor = func(n *inputs.TreeNode, col int) inputs.TreeCellStyle {
		switch col {
		case 1:
			return strataBandStyle("under")
		case 3:
			return strataBandStyle("over")
		default:
			return inputs.TreeCellStyle{}
		}
	}
	pane.AddChild(legend)

	controls := inputs.NewContainer("review-strata-controls")
	controls.SetLayout(layout.NewHorizontalLayout(sp))
	// Same near-white ground as the pane (keeps the Filled padding; Plain
	// would drop it and pin the controls to the pane edges).
	controls.Fill = theme.TokenColor(theme.ColorSurfaceHighest)
	controls.AddChild(inputs.NewLabel("review-strata-rows-label", "Rows:"))
	rows := inputs.NewComboBox("review-strata-rows", []string{"operator", "lens"})
	rows.SetSelected(0, true)
	rows.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		r.strataRowsAxis = ev.Value
		r.renderLastStrata()
	})
	controls.AddChild(rows)
	controls.AddChild(inputs.NewLabel("review-strata-cols-label", "Cols:"))
	cols := inputs.NewComboBox("review-strata-cols", []string{"lens", "operator"})
	cols.SetSelected(0, true)
	cols.SubscribeChanged(func(ev inputs.ComboChangeEvent) {
		r.strataColsAxis = ev.Value
		r.renderLastStrata()
	})
	controls.AddChild(cols)
	controls.AddChild(inputs.NewLabel("review-strata-floor-label", "Floor:"))
	floor := inputs.NewNumberInput("review-strata-floor")
	floor.SetValue(30)
	floor.SubscribeChanged(func(float64) { r.loadStrata() })
	controls.AddChild(floor)
	controls.AddChild(inputs.NewLabel("review-strata-ceiling-label", "Ceiling:"))
	ceiling := inputs.NewNumberInput("review-strata-ceiling")
	ceiling.SetValue(300)
	ceiling.SubscribeChanged(func(float64) { r.loadStrata() })
	controls.AddChild(ceiling)
	pane.AddChild(controls)

	balance := inputs.NewLabel("review-strata-balance", "")
	balance.Wrap = true
	pane.AddChild(balance)
	grid := inputs.NewTree("review-strata-grid")
	grid.OverflowY = inputs.OverflowAuto
	// The strata-matrix chrome lives in the garnish-owned Tree "Strata"
	// variant (dashed chips, no frame, no header rule); the per-cell band
	// fills ride CellStyleFor below. A variant apply failure falls back to
	// the explicit setters so the pane never renders half-dressed.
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
	pane.AddChild(grid)
	summary := inputs.NewLabel("review-strata-summary", "")
	summary.Wrap = true
	pane.AddChild(summary)
	r.AddChild(pane)
	if r.strataRowsAxis == "" {
		r.strataRowsAxis = "operator"
	}
	if r.strataColsAxis == "" {
		r.strataColsAxis = "lens"
	}
}

// strataBand reads floor/ceiling from the controls (server defaults on
// garbage): every judgment on this pane is which side of a threshold a
// cell falls on, so the thresholds are controls.
func (r *Models) strataBand() (floor, ceiling int) {
	floor, ceiling = 30, 300
	if n, ok := core.FindByID(r, "review-strata-floor").(*inputs.NumberInput); ok && n.Value() >= 0 {
		floor = int(n.Value())
	}
	if n, ok := core.FindByID(r, "review-strata-ceiling").(*inputs.NumberInput); ok && n.Value() >= 1 {
		ceiling = int(n.Value())
	}
	return floor, ceiling
}

// loadStrata fetches the grid for the current set and band.
func (r *Models) loadStrata() {
	floor, ceiling := r.strataBand()
	r.setStatus("loading strata…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		rep, err := adjudication.FetchStrata(ctx, r.cfg, r.set, floor, ceiling)
		r.post(func() {
			if err != nil {
				r.setStatus(reviewOpStatus("load strata", "reopen this tab", err))
				return
			}
			r.lastStrata = rep
			r.renderLastStrata()
			r.setStatus("")
		})
	}()
}

// renderLastStrata repaints both strata grids from the last fetch with
// the current band and axes: axis and threshold moves never refetch.
func (r *Models) renderLastStrata() {
	floor, ceiling := r.strataBand()
	if r.lastStrata.Ops == nil {
		return
	}
	r.renderStrata(r.lastStrata, floor, ceiling)
	r.renderLabelsStrata(r.lastStrata, floor, ceiling)
}

// strataFrame builds the shared grid frame both strata tables render:
// columns, row labels, and per-cell texts. Axes transpose client-side:
// the cells map stays op × lens, only the display swaps. text formats
// one cell from its display coordinates, full cell, and band, so the
// Holdout grid (counts + accuracy) and the Labels grid (counts +
// misfits) share everything but the cell reading. Recording the
// per-cell bands here keeps the conditional formatting identical on
// both grids.
func (r *Models) strataFrame(rep adjudication.Strata, floor, ceiling int, text func(rowVal, colVal string, c adjudication.StrataCell, band string) string) ([]inputs.TreeColumn, *inputs.TreeNode) {
	transposed := r.strataRowsAxis == "lens"
	rowVals, colVals := rep.Ops, rep.Lenses
	if transposed {
		rowVals, colVals = rep.Lenses, rep.Ops
	}
	// No title over the row-label gutter (it reads as bare labels, like the
	// reference); data pairs left-align so each glyph hugs the chip's left
	// edge, while the plain totals stay right-aligned.
	cols := make([]inputs.TreeColumn, 0, len(colVals)+2)
	cols = append(cols, inputs.TreeColumn{Title: ""})
	for _, c := range colVals {
		cols = append(cols, inputs.TreeColumn{Title: c})
	}
	cols = append(cols, inputs.TreeColumn{Title: "All", Align: inputs.ColumnAlignRight})
	at := func(rowVal, colVal string) adjudication.StrataCell {
		op, lens := rowVal, colVal
		if transposed {
			op, lens = colVal, rowVal
		}
		return rep.Cells[op][lens]
	}
	r.lastStrataBands = map[string]string{}
	r.lastStrataColLens = append([]string{}, colVals...)
	rowTotal := map[string]int{}
	root := &inputs.TreeNode{Label: "strata", Expanded: true}
	for _, rowVal := range rowVals {
		texts := make([]string, 0, len(colVals)+2)
		texts = append(texts, "")
		for _, colVal := range colVals {
			c := at(rowVal, colVal)
			band := strataStatus(c.N, floor, ceiling)
			texts = append(texts, text(rowVal, colVal, c, band))
			r.lastStrataBands[rowVal+"\x00"+colVal] = band
			rowTotal[rowVal] += c.N
		}
		texts = append(texts, fmt.Sprintf("%d", rowTotal[rowVal]))
		root.Children = append(root.Children, &inputs.TreeNode{Label: rowVal, Texts: texts})
	}
	return cols, root
}

// renderStrata paints the Holdout grid, legend, balance figures, and band
// summary.
func (r *Models) renderStrata(rep adjudication.Strata, floor, ceiling int) {
	grid, ok := core.FindByID(r, "review-strata-grid").(*inputs.Tree)
	if !ok {
		return
	}
	cols, root := r.strataFrame(rep, floor, ceiling, holdoutCellText)
	grid.SetColumns(cols)
	grid.SetRoot(root)

	rowVals, colVals := rep.Ops, rep.Lenses
	if r.strataRowsAxis == "lens" {
		rowVals, colVals = rep.Lenses, rep.Ops
	}
	cells := len(rowVals) * len(colVals)
	total := 0
	for _, rows := range rep.Cells {
		for _, c := range rows {
			total += c.N
		}
	}
	// The legend keys each band as a live chip: glyph + count + state word
	// in the same dashed chrome the grid wears.
	if legend, ok := core.FindByID(r, "review-strata-legend").(*inputs.Tree); ok {
		legend.SetColumns([]inputs.TreeColumn{{Title: ""}, {Title: ""}, {Title: ""}, {Title: ""}})
		// Column 0 reads the node Label (the default cell falls back to
		// it, exactly like the grid's row-label gutter); the rest read
		// Texts by column index.
		legend.SetRoot(&inputs.TreeNode{Label: "legend", Expanded: true, Children: []*inputs.TreeNode{
			{Label: fmt.Sprintf("○ %d empty", rep.Empty), Texts: []string{
				"",
				fmt.Sprintf("▼ %d under floor", rep.Under),
				fmt.Sprintf("%d in band", rep.InBand),
				fmt.Sprintf("▲ %d over ceiling", rep.Over),
			}},
		}})
	}
	if lbl, ok := core.FindByID(r, "review-strata-balance").(*inputs.Label); ok {
		gap := fmt.Sprintf("%+.1fpt", 100*rep.Gap)
		lbl.SetText(fmt.Sprintf("Micro (row-weighted) %.1f%% · macro (stratum-weighted) %.1f%% · gap %s — a wide gap means the headline is mostly a statement about the biggest cells.",
			100*rep.Micro, 100*rep.Macro, gap))
	}
	if lbl, ok := core.FindByID(r, "review-strata-summary").(*inputs.Label); ok {
		s := fmt.Sprintf("%d empty · %d under %d · %d in band · %d over %d, of %d cells (%d rows). Filling every thin cell to %d needs %d new rows; trimming every fat one to %d frees %d.",
			rep.Empty, rep.Under, floor, rep.InBand, rep.Over, ceiling, cells, total, floor, rep.Shortfall, ceiling, rep.Cullable)
		if weak := weakestStrata(rep); weak != "" {
			s += " Weakest in holdout: " + weak + "."
		}
		lbl.SetText(s)
	}
}

// holdoutCellText renders one Holdout cell: the band count plus the
// measured accuracy once the holdout endpoint serves it. Zero accuracy
// reads as the count alone — unmeasured, never 0%.
func holdoutCellText(rowVal, colVal string, c adjudication.StrataCell, band string) string {
	s := strataCellText(c.N, band)
	if c.Acc > 0 {
		s += fmt.Sprintf(" · %.0f%%", 100*c.Acc)
	}
	return s
}

// weakestStrata names the measured cell the holdout gets most wrong:
// the lowest accuracy among cells the endpoint scored, as
// "op × lens (n, acc%)". Empty when nothing is scored yet — the summary
// keeps its band reading instead of inventing a ranking.
func weakestStrata(rep adjudication.Strata) string {
	weak, wop, wlens := 2.0, "", ""
	for op, rows := range rep.Cells {
		for lens, c := range rows {
			if c.Acc <= 0 || c.Acc >= weak {
				continue
			}
			weak, wop, wlens = c.Acc, op, lens
		}
	}
	// The weakest cell needs its count beside the accuracy: re-read it
	// rather than trusting the loop's copy.
	if wop == "" {
		return ""
	}
	n := rep.Cells[wop][wlens].N
	return fmt.Sprintf("%s × %s (%d labels, %.0f%%)", wop, wlens, n, 100*weak)
}

// strataFillOpacity is the band-wash strength over a cell chip: the
// container tone at well under half keeps populated cells pink without
// swallowing the count. The palette path resolves it from the variant;
// this constant serves the absent-variant fallback below.
const strataFillOpacity = 0.65

// strataBandStyle reads one band wash from the Strata variant's palette,
// falling back to the legacy hardcoded wash when the variant (or tag) is
// absent — an mci unload degrades to today's look, never to unfilled cells.
// Unknown tags read as no style, so a typo surfaces as a visibly unfilled
// band instead of a wrongly filled one.
func strataBandStyle(tag string) inputs.TreeCellStyle {
	if v, ok := catalog.LookupVariant("Tree", "Strata"); ok {
		if st, ok := inputs.ChildRuleStyle(v.ChildRules, tag); ok {
			return st
		}
	}
	switch tag {
	case "under", "total":
		tok := theme.Active().Tokens
		return inputs.TreeCellStyle{Fill: render.WithOpacity(tok.ErrorContainer, strataFillOpacity)}
	case "over":
		tok := theme.Active().Tokens
		return inputs.TreeCellStyle{Fill: render.WithOpacity(tok.WarningContainer, strataFillOpacity)}
	default:
		return inputs.TreeCellStyle{}
	}
}

// strataCellStyle is the pane's conditional format: the band fill behind
// each cell. Under-band cells read the error wash, over-band the warning
// wash; empty and in-band cells stay clear. Column 0 (the row-label gutter)
// sits outside the chip grid, like the reference. The totals column carries
// plain sums, chipped and filled like populated cells.
func (r *Models) strataCellStyle(n *inputs.TreeNode, col int) inputs.TreeCellStyle {
	if col == 0 {
		return inputs.TreeCellStyle{NoBorder: true}
	}
	if col >= len(n.Texts) {
		return inputs.TreeCellStyle{}
	}
	if col == len(n.Texts)-1 {
		if n.Texts[col] == "" || n.Texts[col] == "0" {
			return inputs.TreeCellStyle{}
		}
		return strataBandStyle("total")
	}
	if col-1 >= len(r.lastStrataColLens) {
		return inputs.TreeCellStyle{}
	}
	lens := r.lastStrataColLens[col-1]
	if lens == "" {
		return inputs.TreeCellStyle{}
	}
	switch r.lastStrataBands[n.Label+"\x00"+lens] {
	case "under":
		return strataBandStyle("under")
	case "over":
		return strataBandStyle("over")
	default:
		return inputs.TreeCellStyle{}
	}
}

// strataCellText renders one cell count with its band glyph: ○ on empty, ▼
// under floor, ▲ over ceiling, bare count in band. The grid uses DEFAULT
// label cells (no custom CellFor): they render these Texts as-is, so there
// is exactly one place where cell content is defined. Glyphs stay inside
// the Geometric Shapes block the UI face covers (▼ U+25BC, ○ U+25CB,
// ▲ U+25B2).
func strataCellText(n int, band string) string {
	switch band {
	case "empty":
		return "○ —"
	case "under":
		return fmt.Sprintf("▼ %d", n)
	case "over":
		return fmt.Sprintf("▲ %d", n)
	default:
		return fmt.Sprintf("%d", n)
	}
}

// strataStatus is the whole interaction: which side of the thresholds this
// cell falls on.
func strataStatus(n, floor, ceiling int) string {
	switch {
	case n == 0:
		return "empty"
	case n < floor:
		return "under"
	case n > ceiling:
		return "over"
	default:
		return "in"
	}
}
